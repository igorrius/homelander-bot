import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { qkp } from './property'
import type { LocalizedText } from './types'

/** Additional (custom) fields an admin defines; v1 attaches them to ownership records only. */
export type FieldEntity = 'ownership' | 'person' | 'premise'
export type FieldType = 'text' | 'number' | 'date' | 'yes_no' | 'single' | 'multiple' | 'phone' | 'email' | 'url'
export type FieldVisibility = 'admins' | 'self'
export const fieldTypes: FieldType[] = ['text', 'number', 'date', 'yes_no', 'single', 'multiple', 'phone', 'email', 'url']

export interface FieldOption {
  id: string
  names: LocalizedText
}

export interface FieldRules {
  required?: boolean
  unique?: boolean
  /** A regular expression the whole text must match (text fields). */
  pattern?: string
  min?: number
  max?: number
  maxLength?: number
}

export interface FieldDef {
  id: number
  code: string
  entity: FieldEntity
  names: LocalizedText
  hint: LocalizedText
  type: FieldType
  options: FieldOption[]
  rules: FieldRules
  visibility: FieldVisibility
  searchable: boolean
  listColumn: boolean
  /** Values sealed on the server: lists get only {sensitive: true}; property.sensitive opens one (audited). */
  sensitive: boolean
  export: boolean
  sortOrder: number
  archived: boolean
  /** How many records have a value. */
  filled: number
  createdAt: string
  updatedAt: string
}

export type FieldInput = Partial<Omit<FieldDef, 'id' | 'filled' | 'createdAt' | 'updatedAt'>>

/** A record's values by field code: a string, a number, true/false or a list of option ids. */
export type FieldValues = Record<string, unknown>

export interface FieldImportLine {
  line: number
  premise: string
  owner: string
  outcome: 'create' | 'update' | 'same' | 'error'
  /** A created record's owner card is new; its share. */
  newOwner: boolean
  share: string
  warning: '' | 'shares_over'
  /** The line gives the owner card its tax number (ІПН); the number itself is never sent back. */
  taxId: boolean
  changes: { code: string; before: string; after: string }[]
  errors: Record<string, string>
}

export interface FieldImportResult {
  dryRun: boolean
  fields: string[]
  ignored: string[]
  created: number
  newOwners: number
  /** Owner cards that get a tax number. */
  taxIds?: number
  updated: number
  same: number
  errors: number
  values: number
  lines: FieldImportLine[]
}

export const qkf = {
  all: ['admin', 'fields'] as const,
  list: (archived: boolean) => ['admin', 'fields', archived] as const,
}

/** The fields of ownership records (archived ones too when asked). */
export function useFields(archived = false, enabled = true) {
  return useQuery({
    queryKey: qkf.list(archived),
    queryFn: () => api<{ items: FieldDef[]; max: number }>(`/admin/fields?entity=ownership${archived ? '&archived=true' : ''}`),
    enabled,
  })
}

/** The additional fields of ownership records that are in use (not archived). */
export function useOwnershipFields(enabled = true): FieldDef[] {
  return useFields(false, enabled).data?.items ?? []
}

export function useSaveField() {
  const qc = useQueryClient()
  return useMutation<FieldDef, ApiError, FieldInput & { id?: number }>({
    mutationFn: ({ id, ...body }) =>
      api<FieldDef>(id ? `/admin/fields/${id}` : '/admin/fields', { method: id ? 'PATCH' : 'POST', body: JSON.stringify(body) }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qkf.all })
      void qc.invalidateQueries({ queryKey: qkp.all })
    },
  })
}

/** Sets an ownership record's values; null clears one. */
/** Opens one sensitive value of an ownership record (property.sensitive); the server audits every call. */
export function useRevealFieldValue() {
  return useMutation<{ value: unknown }, ApiError, { id: number; code: string }>({
    mutationFn: ({ id, code }) => api<{ value: unknown }>(`/admin/property/ownerships/${id}/fields/${encodeURIComponent(code)}`),
  })
}

export function useSetOwnershipFields() {
  const qc = useQueryClient()
  return useMutation<{ fields: FieldValues }, ApiError, { id: number; fields: Record<string, unknown> }>({
    mutationFn: ({ id, fields }) =>
      api<{ fields: FieldValues }>(`/admin/property/ownerships/${id}/fields`, { method: 'PUT', body: JSON.stringify({ fields }) }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: qkp.all })
      void qc.invalidateQueries({ queryKey: qkf.all })
    },
  })
}

/** Uploads a CSV file (or pasted cells) of ownership records and values: a dry run only says what would change. */
export function useImportFields() {
  const qc = useQueryClient()
  return useMutation<FieldImportResult, ApiError, { file: File; dryRun: boolean }>({
    mutationFn: ({ file, dryRun }) => {
      const body = new FormData()
      body.append('file', file)
      return api<FieldImportResult>(`/admin/fields/import${dryRun ? '?dryRun=true' : ''}`, { method: 'POST', body })
    },
    onSuccess: (res) => {
      if (!res.dryRun) {
        void qc.invalidateQueries({ queryKey: qkp.all })
        void qc.invalidateQueries({ queryKey: qkf.all })
      }
    },
  })
}

/** What lists get for a sensitive field's value: only that it is filled. */
export const isSealed = (v: unknown): boolean => typeof v === 'object' && v !== null && (v as { sensitive?: unknown }).sensitive === true

/** A value as text for a person to read (a sensitive one as dots). */
export function fieldText(d: Pick<FieldDef, 'type' | 'options'>, v: unknown, label: (t: LocalizedText) => string, yes: string, no: string): string {
  if (v === null || v === undefined || v === '') return ''
  if (isSealed(v)) return '••••'
  const opt = (id: unknown) => label(d.options.find((o) => o.id === id)?.names ?? {}) || String(id)
  switch (d.type) {
    case 'yes_no':
      return v === true ? yes : no
    case 'single':
      return opt(v)
    case 'multiple':
      return Array.isArray(v) ? v.map(opt).join(', ') : ''
  }
  return String(v)
}
