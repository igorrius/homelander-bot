import { useQuery } from '@tanstack/react-query'
import { api } from './client'

export interface DayCount {
  /** YYYY-MM-DD */
  day: string
  n: number
}

/** The cards of the Overview's "Community life"; null: the module is off, there is nothing yet, or not for this person. */
export interface CommunityLife {
  registration: {
    apartments: boolean
    premises: number
    covered: number
    /** Premises that got their first resident in the last 7 days. */
    week: number
    days: DayCount[]
    /** The entrances (or houses) with the smallest share first. */
    sections: { name: string; done: number; of: number }[]
    sectionsTotal: number
  } | null
  chats: {
    week: number
    days: DayCount[]
    topics: { name: string; n: number }[]
    /** Messages of the topics left out of the list. */
    other: number
    /** null while the Penalties module is off. */
    writers: number | null
    unregistered: number | null
  } | null
  vehicles: { cars: number; owners: number; days: DayCount[]; calls: number; answered: number; declined: number; expired: number } | null
  requests: { open: number; unassigned: number; overdue: number; weeks: DayCount[]; medianCloseHours: number | null } | null
}

/** Someone who writes in the chats without being registered. */
export interface UnregisteredWriter {
  name: string
  /** null: the viewer may not see contacts. */
  username: string | null
  chatIds: number[]
  lastSeenAt: string
}

export function useCommunityLife() {
  return useQuery({ queryKey: ['admin', 'community', 'life'], queryFn: () => api<CommunityLife>('/admin/community/life') })
}

export function useUnregisteredWriters(enabled: boolean) {
  return useQuery({ queryKey: ['admin', 'community', 'unregistered'], queryFn: () => api<UnregisteredWriter[]>('/admin/community/unregistered'), enabled })
}
