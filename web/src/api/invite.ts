import { useMutation, useQuery } from '@tanstack/react-query'
import { json } from './admin'
import { api, ApiError } from './client'

/** The invitation to join posted to chats: the default text and the chats the labels reach, and posting it. */
export interface InvitePreview {
  /** The default invitation, in the community's language. */
  text: string
  /** The chats and topics the labels reach now (people never get the invitation). */
  places: { title: string }[]
}

const base = '/admin/invite/post'

export function useInvitePreview(labels: number[]) {
  const q = labels.length > 0 ? `?labels=${labels.join(',')}` : ''
  return useQuery<InvitePreview, ApiError>({
    queryKey: ['invite-post', labels],
    queryFn: () => api<InvitePreview>(base + q),
    retry: false,
    placeholderData: (prev) => prev,
  })
}

export function usePostInvite() {
  return useMutation<{ chats: number }, ApiError, { labelIds: number[]; text: string; pin: boolean }>({
    mutationFn: (body) => api<{ chats: number }>(base, json('POST', body)),
  })
}
