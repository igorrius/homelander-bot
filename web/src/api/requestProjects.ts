import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type ApiError } from './client'
import { qkProjects, type Project, type ProjectStatus } from './projects'
import { qkr, type RequestView } from './requests'

// Requests done in a project (#459): a dispatcher moves requests into a project (optionally one of its stages), and
// the project leads them: its news reach their people, its Done closes them, its Cancelled hands them back.

const json = (method: string, v?: unknown): RequestInit => ({ method, body: v === undefined ? undefined : JSON.stringify(v) })

function useBoth() {
  const qc = useQueryClient()
  return () => {
    void qc.invalidateQueries({ queryKey: qkr.all })
    void qc.invalidateQueries({ queryKey: qkProjects.admin })
    void qc.invalidateQueries({ queryKey: qkProjects.cabinet })
  }
}

export interface LinkInput { projectId: number; stageId: number | null }

/** Moves one request into a project (or another stage of it). */
export function useLinkProject(requestId: number) {
  const changed = useBoth()
  return useMutation<RequestView, ApiError, LinkInput>({
    mutationFn: (v) => api<RequestView>(`/admin/requests/${requestId}/project`, json('PUT', v)), onSuccess: changed,
  })
}

/** Takes a request out of its project: it goes back to "Accepted" for the dispatcher. */
export function useUnlinkProject(requestId: number) {
  const changed = useBoth()
  return useMutation<RequestView, ApiError>({
    mutationFn: () => api<RequestView>(`/admin/requests/${requestId}/project`, json('DELETE')), onSuccess: changed,
  })
}

/** Moves several requests into a project at once (the board's selection, the project page's "Add requests"). */
export function useLinkRequests() {
  const changed = useBoth()
  return useMutation<Project, ApiError, LinkInput & { requestIds: number[] }>({
    mutationFn: ({ projectId, ...v }) => api<Project>(`/admin/projects/${projectId}/requests`, json('POST', v)), onSuccess: changed,
  })
}

/** Makes a draft project from requests: its scope comes from their places, and they move into it. */
export function useProjectFromRequests() {
  const changed = useBoth()
  return useMutation<Project, ApiError, { title: string; summary: string; requestIds: number[] }>({
    mutationFn: (v) => api<Project>('/admin/projects/from-requests', json('POST', v)), onSuccess: changed,
  })
}

/** A project a request may move into: not finished; drafts too, marked. */
export interface ProjectOption {
  id: number
  title: string
  status: ProjectStatus
  published: boolean
  stages: { id: number; title: string; status: ProjectStatus }[]
}

/** The projects a dispatcher may move requests into (they need no rights in Projects to pick one). */
export function useProjectOptions() {
  return useQuery({ queryKey: [...qkr.all, 'project-options'], queryFn: () => api<ProjectOption[]>('/admin/requests/project-options') })
}
