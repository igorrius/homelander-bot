import { useQuery } from '@tanstack/react-query'
import { api, ApiError } from './client'
import type { ReportFormat, ReportLevel } from './reports'

/** The reports about the whole community: ownership (while Property is on) and who is in the system. */
export type CommunityReportKind = 'register' | 'coverage'

/** The coverage report's open-level counts, for the cabinet's My home (ownership counts are for admins only). */
export interface CommunitySummary {
  /** Apartments (or every premise, in a community without apartments) with at least one registered resident. */
  coverage: { apartments: boolean; premises: number; covered: number }
}

/** A community report's file for an admin, at a level, in a language. */
export const communityReportPath = (kind: CommunityReportKind, format: ReportFormat, level: ReportLevel, lang: string) =>
  `/admin/reports/${kind}/${format}?level=${level}&lang=${lang}`

/** The coverage report's open PDF for a resident. */
export const cabinetCommunityReportPath = (kind: CommunityReportKind, lang: string) => `/reports/${kind}/pdf?lang=${lang}`

/** The file name a community report downloads as. */
export const communityReportFile = (kind: CommunityReportKind, format: ReportFormat, level: ReportLevel) => `${kind}-report-${level}.${format}`

export function useCommunitySummary() {
  return useQuery<CommunitySummary, ApiError>({ queryKey: ['cabinet', 'reports'], queryFn: () => api<CommunitySummary>('/reports'), retry: false })
}
