import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { Visibility } from './types'

/** A module an AI agent built and an admin installed. */
export interface InstalledModule {
  code: string
  version: string
  name: Record<string, string>
  description: Record<string, string>
  enabled: boolean
  /** Its messages go to admins privately instead of the groups. */
  shadow: boolean
  /** Who gets its shadow-mode messages: the chats and people carrying these labels; empty, every admin privately. */
  shadowLabels: number[]
  /** Actions an admin switched off; "*" all of them. */
  actionsOff?: string[]
  failures: number
  pausedAt: string | null
  pauseReason: string
  installedBy: { id: number; name: string } | null
  installedAt: string
  updatedAt: string
}

export type SettingType =
  | 'text' | 'textarea' | 'localized_text' | 'number' | 'bool' | 'select' | 'multiselect' | 'time' | 'time_range'
  | 'schedule' | 'template' | 'secret' | 'destination' | 'destinations' | 'label' | 'labels' | 'data_key' | 'house' | 'entrance'
  | 'date' | 'color' | 'period' | 'list' | 'datetime' | 'person' | 'files'

/** One field of a module's settings schema. */
export interface SettingField {
  key: string
  type: SettingType
  label: Record<string, string>
  help?: Record<string, string>
  required?: boolean
  min?: number
  max?: number
  default?: unknown
  options?: { value: string; label: Record<string, string> }[]
  vars?: string[]
  /** A list's columns: each row is an object of these fields. */
  fields?: SettingField[]
  /** A person field: the module permission whose holders may be chosen. */
  permission?: string
  /** A files field (forms only): the kinds it takes, image and pdf (none: both); max caps how many. */
  accept?: ('image' | 'pdf')[]
}

export interface ModuleManifest {
  code: string
  version: string
  name: Record<string, string>
  description?: Record<string, string>
  events?: string[]
  publishes?: { topic: string }[]
  data: { own?: string[]; read?: string[] }
  http?: string[]
  settings: { fields?: SettingField[] }
  /** What it offers residents in the bot and the cabinet, each guarded by one of its permissions. */
  actions?: ModuleAction[]
  /** What it does with a message a person hands it: forwarded to the bot, or by a command in reply to it in a chat. */
  message_actions?: ModuleMessageAction[]
  /** Its own permissions roles may hold (module:<code>.<key>); a risky one is as sensitive as a core one. */
  permissions?: ModuleRolePermission[]
  /** A data key it keeps its current state in, shown next to its actions. */
  status?: string
  /** Its own pages, each a menu item for the holders of its permission. */
  pages?: { name: string; title: Record<string, string>; icon?: string; permission: string; surfaces: string[]; admin_group?: string; card?: boolean; command?: string }[]
  /** Forms its pages and its bot messages open. */
  forms?: { name: string; title: Record<string, string>; permission: string; submit?: Record<string, string>; fields: SettingField[] }[]
  /** It may list the holders of its permissions. */
  people?: { read?: boolean }
}

/** An action a module offers residents. */
export interface ModuleAction {
  name: string
  label: Record<string, string>
  description?: Record<string, string>
  /** The key of one of the module's own permissions: the roles holding it may use it. */
  permission: string
  confirm?: boolean
  cooldown_s?: number
}

/** Something a module does with a message; in actionsOff and the last calls it is "message:<name>". */
export interface ModuleMessageAction {
  name: string
  title: Record<string, string>
  description?: Record<string, string>
  permission: string
  accept?: ('text' | 'image' | 'pdf')[]
  /** The group command, such as "vote", in the chats of the settings field chats. */
  command?: string
  chats?: string
}

/** A permission a module declares for roles; key is short ("cameras.view"). */
export interface ModuleRolePermission {
  key: string
  name: Record<string, string>
  description?: Record<string, string>
  risk?: boolean
}

/** A call of a module action, newest first: who, which, from where and how it went. */
export interface ActionCall {
  at: string
  user: { id: number; name: string } | null
  action: string
  surface: 'bot' | 'cabinet' | 'forward' | 'command' | string
  result: string
}

export interface ModuleVersion {
  version: string
  /** What the version brought, by language (may be empty). */
  changes?: Record<string, string>
  hash: string
  installedBy: { id: number; name: string } | null
  installedAt: string
  current: boolean
}

/** Everything a module's page shows. */
export interface InstalledModuleView {
  module: InstalledModule
  manifest: ModuleManifest
  /** Saved settings without secrets. */
  settings: Record<string, unknown>
  /** Keys of the secrets that are set. */
  secretsSet: string[]
  versions: ModuleVersion[]
  data: { key: string; kind: 'value' | 'table'; description: string; visibility: Visibility; updatedAt: string }[]
  /** Whether the server shows metrics. */
  metrics: boolean
  /** Schedule events an admin can run now, with their cron expressions. */
  schedules?: { event: string; cron: string }[]
  /** The last calls of its actions (only for a module with actions). */
  activity?: ActionCall[]
  /** Who a person field of its settings may name, by module permission key. */
  people?: Record<string, { id: number; name: string }[]>
  /** How many keys its private state (kv) holds. */
  kvKeys?: number
}

/** One key of a module's private state (kv), without its value. */
export interface ModuleKVEntry {
  key: string
  /** Bytes of the value's JSON. */
  size: number
  expiresAt: string | null
  /** When the module last wrote it; null for keys written before this was kept. */
  updatedAt: string | null
}

export interface ModuleKVPage {
  items: ModuleKVEntry[]
  more: boolean
  stats: { keys: number; bytes: number; largest: number; largestKey: string }
  limits: { maxKeys: number; maxValue: number; maxTtlSeconds: number }
}

export interface ModuleLogLine {
  id: number
  at: string
  level: 'debug' | 'info' | 'warn' | 'error'
  runId: string
  message: string
  attrs: Record<string, unknown>
}

/** One series of a metric in a promtop.summary/v1 document. */
export interface MetricSeries {
  labels?: Record<string, string>
  last?: number
  avg?: number
  max?: number
  /** Counters: the value since the start. */
  total?: number
  /** Histograms: the average observation. */
  mean?: number
  trend?: string
}

/** A promtop.summary/v1 document limited to one module. */
export interface ModuleMetrics {
  window?: { from: string; to: string }
  metrics?: { name: string; kind: string; unit?: string; value?: string; help?: string; labels?: Record<string, string>; series?: MetricSeries[] }[]
}

const base = '/admin/installed-modules'
export const qki = {
  list: ['admin', 'installed-modules'] as const,
  one: (code: string) => ['admin', 'installed-modules', code] as const,
  logs: (code: string, before: number) => ['admin', 'installed-modules', code, 'logs', before] as const,
  map: ['admin', 'module-map'] as const,
  traces: (module: string, failed: boolean) => ['admin', 'module-traces', module, failed] as const,
  metrics: (code: string) => ['admin', 'installed-modules', code, 'metrics'] as const,
  version: (code: string, v: string) => ['admin', 'installed-modules', code, 'versions', v] as const,
  kv: (code: string, prefix: string, after: string) => ['admin', 'installed-modules', code, 'kv', prefix, after] as const,
  kvValue: (code: string, key: string) => ['admin', 'installed-modules', code, 'kv-value', key] as const,
}

/** A module an admin removed whose data waits: hidden, deleted at deleteAt unless kept. */
export interface RemovedModule {
  code: string
  version: string
  name: Record<string, string>
  removedBy: { id: number; name: string } | null
  removedAt: string
  deleteAt: string
  /** Keys of its data. */
  data: string[]
}

export function useInstalledModules() {
  return useQuery({ queryKey: qki.list, queryFn: () => api<{ items: InstalledModule[]; removed?: RemovedModule[] }>(base), retry: false })
}

/** Removes a module: it stops, its data waits (see RemovedModule). */
export function useRemoveModule(code: string) {
  const qc = useQueryClient()
  return useMutation<{ removal: { code: string; deleteAt: string } | null }, ApiError, void>({
    mutationFn: () => api(`${base}/${code}`, { method: 'DELETE' }),
    onSuccess: () => {
      qc.removeQueries({ queryKey: qki.one(code) })
      void qc.invalidateQueries({ queryKey: qki.list })
      void qc.invalidateQueries({ queryKey: ['admin', 'data'] })
    },
  })
}

/** Keeps a removed module's data as the admins' own, or deletes it now. */
export function useRemovedData(code: string, keep: boolean) {
  const qc = useQueryClient()
  return useMutation<{ keys: string[] }, ApiError, void>({
    mutationFn: () => api(`${base}/${code}/${keep ? 'keep-data' : 'data'}`, { method: keep ? 'POST' : 'DELETE' }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qki.list })
      void qc.invalidateQueries({ queryKey: ['admin', 'data'] })
    },
  })
}

export function useInstalledModule(code: string) {
  return useQuery({ queryKey: qki.one(code), queryFn: () => api<InstalledModuleView>(`${base}/${code}`) })
}

export function useModuleLogs(code: string, before: number) {
  return useQuery({
    queryKey: qki.logs(code, before),
    queryFn: () => api<{ items: ModuleLogLine[]; more: boolean }>(`${base}/${code}/logs?limit=100${before ? `&before=${before}` : ''}`),
    placeholderData: keepPreviousData,
  })
}

export type ModuleTraceState = 'ok' | 'retried' | 'retrying' | 'failed'

/** One delivery of an event to one module, its retries included. */
export interface ModuleTraceStep {
  step: string
  /** The step that caused it; empty when it started the chain. */
  parent: string
  module: string
  event: string
  at: string
  durationMs: number
  attempts: number
  state: Exclude<ModuleTraceState, 'retried'>
  error: string
  /** What it changed or sent: the host call, the data key, topic or host. */
  did: { call: string; on?: string; times: number }[]
}

/** Everything one event led to, first step first. */
export interface ModuleTrace {
  id: number
  trace: string
  at: string
  state: ModuleTraceState
  steps: ModuleTraceStep[]
}

/** event: from publishes on, to listens. data: from writes on, to reads it. call: from calls on, to answers. */
export interface ModuleMapLink {
  kind: 'event' | 'data' | 'call'
  /** A module's code, a rule's id ("rule:3"), "core" or a built-in part of it ("core:requests"). */
  from: string
  to: string
  /** The topic, the data key or the method. */
  on: string
  /** missing: nobody offers it; off: the module that should is off or paused. */
  problem?: 'missing' | 'off'
}

export interface ModuleMapModule {
  code: string
  name: Record<string, string>
  version: string
  state: 'on' | 'off' | 'paused'
  http: string[]
  webhooks: string[]
}

/** Which installed module depends on which. */
export interface ModuleMap {
  modules: ModuleMapModule[]
  /** The rules that open requests, those that are on. */
  rules: { id: string; name: string }[]
  links: ModuleMapLink[]
}

export function useModuleMap() {
  return useQuery({ queryKey: qki.map, queryFn: () => api<ModuleMap>('/admin/module-map') })
}

/** Chains of module runs, newest first; module "" is every module. */
export function useModuleTraces(module: string, failed: boolean) {
  return useInfiniteQuery({
    queryKey: qki.traces(module, failed),
    queryFn: ({ pageParam }) => api<{ items: ModuleTrace[]; more: boolean }>(`/admin/module-traces?${new URLSearchParams({
      limit: '20', ...(module && { module }), ...(failed && { failed: '1' }), ...(pageParam && { before: String(pageParam) }) }).toString()}`),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.more ? last.items.at(-1)?.id : undefined),
  })
}

export function useModuleMetrics(code: string, enabled: boolean) {
  return useQuery({ queryKey: qki.metrics(code), queryFn: () => api<ModuleMetrics>(`${base}/${code}/metrics`), enabled, refetchInterval: 30_000 })
}

/** A page of the module's private state: keys from prefix, after after. */
export function useModuleKV(code: string, prefix: string, after: string) {
  const q = new URLSearchParams({ limit: '100', prefix, after })
  return useQuery({
    queryKey: qki.kv(code, prefix, after),
    queryFn: () => api<ModuleKVPage>(`${base}/${code}/kv?${q}`),
    placeholderData: keepPreviousData,
  })
}

/** One key of the module's private state with its value. */
export function useModuleKVValue(code: string, key: string | null) {
  return useQuery({
    queryKey: qki.kvValue(code, key ?? ''),
    queryFn: () => api<{ entry: ModuleKVEntry; value: unknown }>(`${base}/${code}/kv/value?${new URLSearchParams({ key: key ?? '' })}`),
    enabled: key !== null,
  })
}

export function useModuleVersion(code: string, version: string | null) {
  return useQuery({
    queryKey: qki.version(code, version ?? ''),
    queryFn: () => api<{ version: string; source: string; installedAt: string }>(`${base}/${code}/versions/${version}`),
    enabled: version !== null,
  })
}

function useModuleChange<In>(code: string, path: string, method: string) {
  const qc = useQueryClient()
  return useMutation<InstalledModuleView, ApiError, In>({
    mutationFn: (body) => api<InstalledModuleView>(`${base}/${code}${path}`, { method, body: JSON.stringify(body) }),
    onSuccess: (v) => {
      qc.setQueryData(qki.one(code), v)
      void qc.invalidateQueries({ queryKey: qki.list })
      // Turning a module off hides its data.
      void qc.invalidateQueries({ queryKey: ['admin', 'data'] })
    },
  })
}

/** Turns a module on or off, switches shadow mode, chooses who gets its shadow-mode messages or resumes a paused module. */
export const useSetInstalledModule = (code: string) =>
  useModuleChange<{ enabled?: boolean; shadow?: boolean; shadowLabels?: number[]; actionsOff?: string[]; resume?: boolean }>(code, '', 'PUT')

/** Saves settings; a secret left empty keeps its saved value. */
export const useSaveModuleSettings = (code: string) => useModuleChange<{ settings: Record<string, unknown> }>(code, '/settings', 'PUT')

/** Runs one of the module's schedule events now; its log shows the run. */
export function useRunModule(code: string) {
  const qc = useQueryClient()
  return useMutation<{ queued: boolean }, ApiError, { event: string }>({
    mutationFn: (body) => api<{ queued: boolean }>(`${base}/${code}/run`, { method: 'POST', body: JSON.stringify(body) }),
    onSuccess: () => {
      // The run takes a moment: look at the log a little later.
      setTimeout(() => void qc.invalidateQueries({ queryKey: ['admin', 'installed-modules', code, 'logs'] }), 2000)
    },
  })
}

/** Installs an earlier version again. */
export const useRollbackModule = (code: string) => useModuleChange<{ version: string }>(code, '/rollback', 'POST')

/** A text in the admin's language, then English, then any. */
export function pickText(m: Record<string, string> | undefined, lang: string): string {
  if (!m) return ''
  return m[lang] ?? m.en ?? Object.values(m)[0] ?? ''
}

/** Addresses in the building's network (host or host:port) modules may call. */
export interface LocalNetwork {
  hosts: string[]
}

const qkNetwork = ['admin', 'module-network'] as const

export function useLocalNetwork() {
  return useQuery<LocalNetwork, ApiError>({ queryKey: qkNetwork, queryFn: () => api('/admin/module-network'), retry: false })
}

export function useSaveLocalNetwork() {
  const qc = useQueryClient()
  return useMutation<LocalNetwork, ApiError, LocalNetwork>({
    mutationFn: (body) => api('/admin/module-network', { method: 'PUT', body: JSON.stringify(body) }),
    onSuccess: (n) => qc.setQueryData(qkNetwork, n),
  })
}
