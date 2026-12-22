import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { SettingField } from './installedModules'
import type { FormFileRef } from '../pages/admin/settingsValues'

/**
 * Module pages (docs/superpowers/specs/2026-12-14-module-pages-design.md): pages and forms a module declares in its
 * manifest and fills with blocks from a fixed catalog. The server checks the person's module permission on every call.
 */

/** A record's card in the admin panel where a page can be a section: a premise, an owner, a person. */
export type RecordSurface = 'premise' | 'owner' | 'person'

/** A place in the admin panel where a page is drawn beside other things: a record's card, or the Overview. */
export type PanelSurface = RecordSurface | 'overview'

/** Where a page is opened: the admin panel, the cabinet, its card on the cabinet home, or a place in the panel. */
export type PageSurface = 'admin' | 'cabinet' | 'card' | PanelSurface

/** A page the signed-in person may open (GET /me/pages). */
export interface MyPage {
  module: string
  moduleName: Record<string, string>
  name: string
  title: Record<string, string>
  icon?: string
  /** The drawing of icon (SVG nodes of the Tabler outline set). */
  iconNodes?: unknown
  /** The page this one is a sub-page of: menus leave it out, its crumbs lead back to the parent. */
  parent?: string
  surfaces: ('admin' | 'cabinet' | 'bot' | PanelSurface)[]
  /** The admin menu group it joins: residents, buildings, communication or affairs. */
  adminGroup: string
  /** It also has a card on the cabinet home. */
  card: boolean
  /** The page's own bot command, while it is shown in the bot. */
  command?: string
  /** The number the module set on the page's menu item (pages.badge); absent: none. */
  badge?: number
  /** The module's version, sent to staff only. */
  moduleVersion?: string
}

export type Tone = '' | 'default' | 'muted' | 'info' | 'success' | 'warning' | 'danger'

/** A button: opens a page, calls the module, opens a form, or follows a link. */
export interface PageButton {
  label: string
  style?: 'default' | 'primary' | 'danger' | 'subtle'
  confirm?: string
  page?: string
  call?: string
  form?: string
  url?: string
  arg?: string
  values?: Record<string, unknown>
}

export interface PageItem {
  label?: string
  value?: string
  hint?: string
  tone?: Tone
  title?: string
  subtitle?: string
  text?: string
  badge?: { text: string; tone?: Tone }
  meta?: string
  at?: string
  arg?: string
  buttons?: PageButton[]
}

export interface PageColumn {
  key: string
  label: string
  align?: 'left' | 'right' | 'center'
}

export interface PageRow {
  cells: Record<string, string>
  buttons?: PageButton[]
  tone?: Tone
}

/** One block of a page; which fields it uses depends on its type. */
export interface PageBlock {
  type: 'heading' | 'text' | 'notice' | 'stats' | 'fields' | 'table' | 'cards' | 'progress' | 'timeline' | 'chart' | 'tabs' | 'buttons' | 'pager' | 'form' | 'divider'
  text?: string
  title?: string
  tone?: Tone
  items?: PageItem[]
  columns?: PageColumn[]
  rows?: PageRow[]
  empty?: string
  label?: string
  value?: number
  max?: number
  kind?: 'bar' | 'line'
  points?: { label: string; value: number }[]
  unit?: string
  active?: string
  prev?: string
  next?: string
  buttons?: PageButton[]
  form?: string
  arg?: string
  values?: Record<string, unknown>
}

/** A step of a page's crumbs: a label, and the page it opens (none for the page itself). */
export interface PageCrumb {
  label: string
  page?: string
  arg?: string
}

export interface PageContent {
  title?: string
  subtitle?: string
  badge?: { text: string; tone?: Tone }
  crumbs?: PageCrumb[]
  actions?: PageButton[]
  menu?: PageButton[]
  blocks: PageBlock[]
  /** Icon name as the page writes it → its drawing (SVG nodes). */
  icons?: Record<string, unknown>
}

/** What a call or a form came to. */
export interface PageReply {
  ok: boolean
  text?: string
  /** Field key → a reason code (the core's check) or the module's own words. */
  errors?: Record<string, string>
  goto?: { page?: string; arg: string }
  error?: 'limited' | 'failed' | 'timeout'
}

/** Someone a person field may name. */
export interface PersonRef {
  id: number
  name: string
}

/** A form as the person fills it in. */
export interface FormView {
  module: string
  name: string
  title: Record<string, string>
  submit?: Record<string, string>
  fields: SettingField[]
  /** Module permission key → the people a person field guarded by it may name. */
  people: Record<string, PersonRef[]>
  /** The files the prefilled values of files fields name, by id. */
  files?: Record<string, FormFileRef>
}

export interface FormOpen {
  form: FormView
  values: Record<string, unknown>
}

const enc = encodeURIComponent

export const qkp = {
  mine: ['me', 'pages'] as const,
  page: (module: string, page: string, arg: string, surface: PageSurface, lang: string, record = 0) =>
    ['me', 'pages', module, page, arg, surface, lang, record] as const,
}

export function useMyPages(enabled = true) {
  return useQuery({ queryKey: qkp.mine, queryFn: () => api<MyPage[]>('/me/pages'), enabled, staleTime: 60_000 })
}

/** The module pages drawn on this kind of record card, or on the Overview, for the signed-in staff member. */
export function useRecordPages(surface: PanelSurface): MyPage[] {
  return useMyPages().data?.filter((p) => p.surfaces.includes(surface)) ?? []
}

/** Opens a page: 403 page_forbidden, 404 page_unavailable, 429 page_limited, 502 page_failed come back as an ApiError. */
export function useModulePage(module: string, page: string, arg: string, surface: PageSurface, lang: string, record = 0) {
  return useQuery<PageContent, ApiError>({
    queryKey: qkp.page(module, page, arg, surface, lang, record),
    queryFn: () => api(`/me/pages/${enc(module)}/${enc(page)}?${new URLSearchParams({ arg, surface, lang, ...(record ? { record: String(record) } : {}) })}`),
    retry: false,
  })
}

export function useCallPage() {
  const qc = useQueryClient()
  return useMutation<PageReply, ApiError, { module: string; page: string; call: string; arg: string; surface: PageSurface; lang: string; record?: number }>({
    mutationFn: ({ module, page, ...body }) => api(`/me/pages/${enc(module)}/${enc(page)}/call`, { method: 'POST', body: JSON.stringify(body) }),
    onSettled: (_r, _e, v) => {
      void qc.invalidateQueries({ queryKey: ['me', 'pages', v.module] })
      // On a record's card the module may have changed what the card shows (a field it writes): read the card again.
      if (v.record) void qc.invalidateQueries({ queryKey: ['admin'] })
    },
  })
}

export function useOpenForm() {
  return useMutation<FormOpen, ApiError, { module: string; form: string; values?: Record<string, unknown> }>({
    mutationFn: ({ module, form, values }) => api(`/me/forms/${enc(module)}/${enc(form)}/open`, { method: 'POST', body: JSON.stringify({ values: values ?? null }) }),
  })
}

export function useSubmitForm() {
  const qc = useQueryClient()
  return useMutation<PageReply, ApiError, { module: string; form: string; values: Record<string, unknown>; arg: string; surface: PageSurface; lang: string; record?: number }>({
    mutationFn: ({ module, form, ...body }) => api(`/me/forms/${enc(module)}/${enc(form)}`, { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: (r, v) => {
      if (!r.ok) return
      void qc.invalidateQueries({ queryKey: ['me', 'pages', v.module] })
      if (v.record) void qc.invalidateQueries({ queryKey: ['admin'] })
    },
  })
}

/** A form opened from the bot as a Telegram Mini App: the launch data proves who fills it in. */
export function miniAppForm<T>(key: string, body: { initData: string; op: 'open' | 'submit'; values?: Record<string, unknown>; lang: string }) {
  return api<T>(`/miniapp/forms/${enc(key)}`, { method: 'POST', body: JSON.stringify(body) })
}

/** What the full-page Mini App asks within the module its key names (op open, call, form_open, form_submit). */
export interface MiniAppPageBody {
  initData: string
  op: 'open' | 'call' | 'form_open' | 'form_submit'
  page?: string
  arg?: string
  call?: string
  form?: string
  values?: Record<string, unknown>
  lang: string
}

/** A page opened in the full-page Mini App. */
export interface MiniAppPageOpen {
  module: string
  page: string
  arg: string
  content: PageContent
}

/** A bot page shown in full as a Telegram Mini App (/tg/page/<key>): the launch data proves who looks at it. */
export function miniAppPage<T>(key: string, body: MiniAppPageBody) {
  return api<T>(`/miniapp/pages/${enc(key)}`, { method: 'POST', body: JSON.stringify(body) })
}

/** Uploads a photo or PDF for a files field of a module's form (#499); its id then goes with the form. */
export function uploadFormFile(module: string, form: string, field: string, file: File): Promise<FormFileRef> {
  const body = new FormData()
  body.set('field', field)
  body.set('file', file)
  return api<FormFileRef>(`/me/forms/${enc(module)}/${enc(form)}/files`, { method: 'POST', body })
}

/** Uploads a file for a form in the bot's Mini App: kind forms (a form key) or pages (a page key, with the form). */
export function miniAppUpload(kind: 'forms' | 'pages', key: string, initData: string, field: string, file: File, form?: string): Promise<FormFileRef> {
  const body = new FormData()
  body.set('initData', initData)
  if (form) body.set('form', form)
  body.set('field', field)
  body.set('file', file)
  return api<FormFileRef>(`/miniapp/${kind}/${enc(key)}/files`, { method: 'POST', body })
}
