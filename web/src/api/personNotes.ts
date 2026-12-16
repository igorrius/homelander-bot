import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { qka } from './admin'

/** The staff note about a person (people.notes): seen and written only with that permission. */
export type PersonNote = {
  body: string
  updatedBy: { id: number; name: string } | null
  updatedAt: string | null
}

const noteKey = (userId: number) => ['admin', 'user', userId, 'note'] as const

export function usePersonNote(userId: number, enabled: boolean) {
  return useQuery({ queryKey: noteKey(userId), queryFn: () => api<PersonNote>(`/admin/users/${userId}/note`), enabled })
}

export function useSetPersonNote(userId: number) {
  const qc = useQueryClient()
  return useMutation<PersonNote, ApiError, string>({
    mutationFn: (body) =>
      api<PersonNote>(`/admin/users/${userId}/note`, { method: 'PUT', body: JSON.stringify({ body }) }),
    onSuccess: (note) => {
      qc.setQueryData(noteKey(userId), note)
      // The card's history gains an entry, and the people search matches the new text.
      void qc.invalidateQueries({ queryKey: qka.user(userId), exact: true })
      void qc.invalidateQueries({ queryKey: qka.users() })
    },
  })
}
