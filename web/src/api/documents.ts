import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { Visibility } from './types'

export type DocumentKind = 'pdf' | 'image' | 'word' | 'excel' | 'link'

/** A document as a reader sees it; link is its permanent address. */
export interface LibraryDocument {
  link: string
  title: string
  description: string
  /** The paper's own date, YYYY-MM-DD, or ''. */
  date: string
  kind: DocumentKind
  size?: number
  visibility: Visibility
}

export interface DocumentShelf {
  groups: { section: string; documents: LibraryDocument[] }[]
  /** Signing in would show more. */
  signIn: boolean
}

/** One file (or link) a document has or had. */
export interface DocumentEdition {
  id: number
  kind: DocumentKind
  fileName?: string
  size?: number
  open: string
  addedAt: string
  current: boolean
  /** False: an agent's, waiting for an admin. */
  published: boolean
}

export interface AdminDocument extends LibraryDocument {
  id: number
  sectionId: number | null
  editions: DocumentEdition[]
}

export interface DocumentSection {
  /** 0: a new one. */
  id: number
  name: string
}

export interface AdminDocuments {
  sections: DocumentSection[]
  documents: AdminDocument[]
}

/** What to save; omitted fields stay as they are. */
export interface DocumentInput {
  title?: string
  section?: string
  description?: string
  date?: string
  visibility?: Visibility
  fileId?: number
  url?: string
}

export interface UploadedDocument {
  fileId: number
  fileName: string
  size: number
  kind: DocumentKind
}

/** The largest file the store takes. */
export const maxDocumentSize = 25 * 1024 * 1024

const qk = { shelf: ['documents'] as const, admin: ['admin', 'documents'] as const }

/** The documents this reader may open, by section. userId keeps a guest's list apart from a resident's. */
export function useDocumentShelf(userId?: number) {
  return useQuery({ queryKey: [...qk.shelf, 'list', userId ?? 0], queryFn: () => api<DocumentShelf>('/documents') })
}

/** What a permanent link opens for this reader. The answer has an address signed for a short time, so it is asked anew. */
export function useDocumentLink(code: string) {
  return useQuery({
    queryKey: [...qk.shelf, 'open', code], staleTime: 0, gcTime: 0, refetchOnWindowFocus: false, retry: false,
    queryFn: () => api<LibraryDocument & { open: string }>(`/documents/${encodeURIComponent(code)}`),
  })
}

export function useAdminDocuments() {
  return useQuery({ queryKey: qk.admin, queryFn: () => api<AdminDocuments>('/admin/documents') })
}

export function uploadDocumentFile(file: File): Promise<UploadedDocument> {
  const body = new FormData()
  body.append('file', file)
  return api<UploadedDocument>('/admin/documents/files', { method: 'POST', body })
}

function useChange<V>(run: (v: V) => Promise<unknown>) {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, V>({
    mutationFn: run,
    onSuccess: () => Promise.all([qc.invalidateQueries({ queryKey: qk.admin }), qc.invalidateQueries({ queryKey: qk.shelf })]),
  })
}

/** Adds a document (no id) or changes one. */
export const useSaveDocument = () => useChange<{ id?: number; input: DocumentInput }>(({ id, input }) =>
  api(`/admin/documents${id ? `/${id}` : ''}`, { method: id ? 'PATCH' : 'POST', body: JSON.stringify(input) }))

export const useDeleteDocument = () => useChange<number>((id) => api(`/admin/documents/${id}`, { method: 'DELETE' }))

export const useDeleteEdition = () => useChange<{ id: number; edition: number }>(({ id, edition }) =>
  api(`/admin/documents/${id}/editions/${edition}`, { method: 'DELETE' }))

export const useSaveDocumentSections = () => useChange<DocumentSection[]>((sections) =>
  api('/admin/documents/sections', { method: 'PUT', body: JSON.stringify({ sections }) }))
