import { useMutation, useQuery } from '@tanstack/react-query'
import { json } from './admin'
import { api, ApiError } from './client'

/**
 * Report cards in chats: where a report's card would go now, and posting it (always the open level, in the
 * community's language). base is the report's post route: `/admin/reports/{kind}/{id}/post` in the admin panel
 * (id 0 for the register and coverage), `/projects/{id}/report/post` in the cabinet.
 */
export interface CardPreview {
  /** The labels whose chats get the card: the poll's or project's own, or the ones picked. */
  labelIds: number[]
  /** The chats and topics it reaches now. */
  places: { title: string }[]
  /** How many people get it privately in the bot; their names are not shown. */
  people: number
  /** How many of them have the report's card already: it is replaced there. */
  cards: number
}

export interface CardPosted {
  chats: number
  replaced: number
}

/** The post route of a report in the admin panel. */
export const adminCardBase = (kind: 'poll' | 'project' | 'questionnaire' | 'register' | 'coverage', id = 0) => `/admin/reports/${kind}/${id}/post`

/** The post route of a project's report in the cabinet. */
export const cabinetCardBase = (projectId: number) => `/projects/${projectId}/report/post`

export function useCardPreview(base: string, labels: number[] | null, enabled: boolean) {
  const q = labels && labels.length > 0 ? `?labels=${labels.join(',')}` : ''
  return useQuery<CardPreview, ApiError>({
    queryKey: ['report-card', base, labels ?? []],
    queryFn: () => api<CardPreview>(base + q),
    enabled,
    retry: false,
  })
}

export function usePostCard(base: string) {
  return useMutation<CardPosted, ApiError, { pin: boolean; labelIds?: number[] }>({
    mutationFn: (body) => api<CardPosted>(base, json('POST', body)),
  })
}
