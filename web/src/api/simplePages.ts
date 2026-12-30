import { keepPreviousData, useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { qka } from './admin'
import { api, ApiError } from './client'
import type {
  LocalizedText, PagesSettings, PostDelivery, RenderedMarkdown, SimplePage, SimplePageItem, SimplePageRead, SimpleVersion, SimpleVersionFull,
  Visibility, VisibleSimplePage,
} from './types'

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** Query keys of simple pages: admin ones under 'admin', the reader's under 'cabinet' and 'simplePage'. */
export const qks = {
  admin: ['admin', 'simplePages'] as const,
  list: ['admin', 'simplePages', 'list'] as const,
  page: (id: number) => ['admin', 'simplePages', 'page', id] as const,
  version: (id: number) => ['admin', 'simplePages', 'version', id] as const,
  settings: ['admin', 'simplePages', 'settings'] as const,
  visible: ['cabinet', 'simplePages'] as const,
  read: (slug: string, v: number | null, lang: string) => ['simplePage', slug, v, lang] as const,
}

/** After any change: lists, the page, the menu's count of drafts and what readers see may differ. */
function changed(qc: QueryClient) {
  void qc.invalidateQueries({ queryKey: qks.admin })
  void qc.invalidateQueries({ queryKey: qka.summary })
  void qc.invalidateQueries({ queryKey: qks.visible })
  void qc.invalidateQueries({ queryKey: ['simplePage'] })
}

/** A 404 (missing or the module turned off) will not change on a retry. */
const retryUnless4xx = (count: number, err: unknown) => !(err instanceof ApiError && err.status < 500) && count < 1

export function useSimplePages() {
  return useQuery({ queryKey: qks.list, queryFn: () => api<SimplePageItem[]>('/admin/simple-pages') })
}

export function useSimplePage(id: number) {
  return useQuery({
    queryKey: qks.page(id),
    queryFn: () => api<{ page: SimplePage; versions: SimpleVersion[] }>(`/admin/simple-pages/${id}`),
    retry: retryUnless4xx,
  })
}

export interface NewSimplePage {
  slug: string
  visibility: Visibility
  title: LocalizedText
}

export function useCreateSimplePage() {
  const qc = useQueryClient()
  return useMutation<{ page: SimplePage; draftId: number }, ApiError, NewSimplePage>({
    mutationFn: (in_) => api('/admin/simple-pages', json('POST', in_)),
    onSuccess: () => changed(qc),
  })
}

export function useUpdateSimplePage(id: number) {
  const qc = useQueryClient()
  return useMutation<SimplePage, ApiError, { slug?: string; visibility?: Visibility }>({
    mutationFn: (in_) => api(`/admin/simple-pages/${id}`, json('PATCH', in_)),
    onSuccess: () => changed(qc),
  })
}

export function useDeleteSimplePage(id: number) {
  const qc = useQueryClient()
  return useMutation<void, ApiError, void>({
    mutationFn: () => api(`/admin/simple-pages/${id}`, json('DELETE')),
    onSuccess: () => {
      qc.removeQueries({ queryKey: qks.page(id) })
      changed(qc)
    },
  })
}

/** A new draft copied from an edition (by default the live one). */
export function useCreateSimpleDraft(id: number) {
  const qc = useQueryClient()
  return useMutation<SimpleVersionFull, ApiError, { fromEdition?: number }>({
    mutationFn: (in_) => api(`/admin/simple-pages/${id}/drafts`, json('POST', in_)),
    onSuccess: (v) => {
      qc.setQueryData(qks.version(v.id), v)
      changed(qc)
    },
  })
}

export function useUnpublishSimplePage(id: number) {
  const qc = useQueryClient()
  return useMutation<void, ApiError, void>({
    mutationFn: () => api(`/admin/simple-pages/${id}/unpublish`, json('POST')),
    onSuccess: () => changed(qc),
  })
}

export function useSimpleVersion(id: number) {
  return useQuery({
    queryKey: qks.version(id),
    queryFn: () => api<SimpleVersionFull>(`/admin/simple-pages/versions/${id}`),
    retry: retryUnless4xx,
  })
}

export interface SimpleDraftInput {
  title?: LocalizedText
  body?: LocalizedText
  note?: string
  /** The draft's updatedAt the editor loaded: a save over newer changes is a conflict. */
  updatedAt: string
}

export function useSaveSimpleVersion(id: number) {
  const qc = useQueryClient()
  return useMutation<SimpleVersionFull, ApiError, SimpleDraftInput>({
    mutationFn: (in_) => api(`/admin/simple-pages/versions/${id}`, json('PATCH', in_)),
    onSuccess: (v) => {
      qc.setQueryData(qks.version(id), v)
      changed(qc)
    },
  })
}

/** Publishes a draft, or an archived edition again (a rollback). */
export function usePublishSimpleVersion(id: number) {
  const qc = useQueryClient()
  return useMutation<SimpleVersionFull, ApiError, void>({
    mutationFn: () => api(`/admin/simple-pages/versions/${id}/publish`, json('POST')),
    onSuccess: (v) => {
      qc.setQueryData(qks.version(id), v)
      changed(qc)
    },
  })
}

export function useDeleteSimpleVersion(id: number) {
  const qc = useQueryClient()
  return useMutation<void, ApiError, void>({
    mutationFn: () => api(`/admin/simple-pages/versions/${id}`, json('DELETE')),
    onSuccess: () => {
      qc.removeQueries({ queryKey: qks.version(id) })
      changed(qc)
    },
  })
}

/** Renders Markdown on the server, exactly as readers will see it. */
export function useRenderMarkdown() {
  return useMutation<RenderedMarkdown, ApiError, string>({
    mutationFn: (markdown) => api('/admin/simple-pages/render', json('POST', { markdown })),
  })
}

export function usePagesSettings() {
  return useQuery({ queryKey: qks.settings, queryFn: () => api<PagesSettings>('/admin/simple-pages/settings') })
}

export function useSavePagesSettings() {
  const qc = useQueryClient()
  return useMutation<PagesSettings, ApiError, PagesSettings>({
    mutationFn: (st) => api('/admin/simple-pages/settings', json('PUT', st)),
    onSuccess: (st) => qc.setQueryData(qks.settings, st),
  })
}

/** Published pages the signed-in user may read (the cabinet card). */
export function useVisibleSimplePages(enabled = true) {
  return useQuery({ queryKey: qks.visible, queryFn: () => api<VisibleSimplePage[]>('/simple-pages/visible'), enabled })
}

/** A page as a reader gets it: the live edition, or v. */
export function useSimplePageRead(slug: string, v: number | null, lang: string) {
  const q = new URLSearchParams({ lang })
  if (v !== null) q.set('v', String(v))
  return useQuery({
    queryKey: qks.read(slug, v, lang),
    queryFn: () => api<SimplePageRead>(`/p/${encodeURIComponent(slug)}?${q}`),
    retry: retryUnless4xx,
    placeholderData: keepPreviousData,
  })
}

/** One "Send to chat" of a page and where it went. */
export interface PageSend {
  at: string
  pin: boolean
  deliveries: PostDelivery[]
}

export function usePageSends(id: number, enabled: boolean) {
  return useQuery({ queryKey: [...qks.page(id), 'sends'], queryFn: () => api<PageSend[]>(`/admin/simple-pages/${id}/send/history`), enabled })
}

export function useSendSimplePage(id: number) {
  const qc = useQueryClient()
  return useMutation<{ destinations: number }, ApiError, { labelIds: number[]; text: string; pin: boolean }>({
    mutationFn: (in_) => api(`/admin/simple-pages/${id}/send`, json('POST', in_)),
    onSuccess: () => void qc.invalidateQueries({ queryKey: [...qks.page(id), 'sends'] }),
  })
}
