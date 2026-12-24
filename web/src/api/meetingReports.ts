import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type ApiError } from './client'
import type { ReportFormat, ReportLevel } from './reports'

/** Reports of a general meeting's voting and the rules that send them to chats. */

export type MeetingReportPart = 'all' | 'section' | 'public'

/** An entrance, or a house without entrances. */
export interface MeetingSection {
  key: string
  name: string
  premises: number
}

export interface MeetingSend {
  /** 0: not saved yet. */
  id: number
  report: MeetingReportPart
  /** "HH:MM", every day of the survey; "" for no daily report. */
  at: string
  onClose: boolean
  active: boolean
  labelIds: number[]
  sections: { section: string; labelIds: number[] }[]
  lastAt: string | null
  lastPlaces: number
  lastError: '' | 'no_chats' | 'no_sections' | 'failed'
}

export interface MeetingMessage {
  section: string
  text: string
  places: string[]
  people: number
}

const base = (id: number) => `/admin/meetings/${id}`
const sendsKey = (id: number) => ['admin', 'meeting-sends', id] as const

export const meetingReportPath = (id: number, part: MeetingReportPart, section: string, format: ReportFormat, level: ReportLevel, lang: string) =>
  `${base(id)}/report/${format}?${new URLSearchParams({ part, ...(part === 'section' ? { section } : {}), level, lang }).toString()}`

export const meetingReportFile = (id: number, part: MeetingReportPart, section: string, format: ReportFormat, level: ReportLevel) =>
  `meeting-${id}-report-${part === 'public' ? 'public' : `${part === 'section' ? `${section}-` : ''}${level}`}.${format}`

export const useMeetingSections = (id: number) =>
  useQuery({ queryKey: ['admin', 'meeting-sections', id], queryFn: async () => (await api<{ items: MeetingSection[] }>(`${base(id)}/sections`)).items })

export const useMeetingSends = (id: number) =>
  useQuery({ queryKey: sendsKey(id), queryFn: async () => (await api<{ items: MeetingSend[] }>(`${base(id)}/sends`)).items })

export function useSaveMeetingSends(id: number) {
  const qc = useQueryClient()
  return useMutation<MeetingSend[], ApiError, MeetingSend[]>({
    mutationFn: async (items) => (await api<{ items: MeetingSend[] }>(`${base(id)}/sends`, { method: 'PUT', body: JSON.stringify({ items }) })).items,
    onSuccess: (items) => qc.setQueryData(sendsKey(id), items),
  })
}

export function useSendMeetingNow(id: number) {
  const qc = useQueryClient()
  return useMutation<{ chats: number }, ApiError, number>({
    mutationFn: (send) => api(`${base(id)}/sends/${send}/send`, { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: sendsKey(id) }),
  })
}

/** What a rule would send now. */
export const useMeetingMessages = (id: number, send: number) =>
  useQuery({
    queryKey: [...sendsKey(id), send, 'preview'], gcTime: 0,
    queryFn: async () => (await api<{ items: MeetingMessage[] }>(`${base(id)}/sends/${send}/preview`)).items,
  })

export const meetingMessagePicture = (id: number, send: number, n: number) => `${base(id)}/sends/${send}/picture?n=${n}`
