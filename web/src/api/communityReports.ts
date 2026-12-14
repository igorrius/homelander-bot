import type { ReportFormat, ReportLevel } from './reports'

/** The reports about the whole community: ownership (while Property is on) and who is in the system. */
export type CommunityReportKind = 'register' | 'coverage'

/** A community report's file for an admin, at a level, in a language. */
export const communityReportPath = (kind: CommunityReportKind, format: ReportFormat, level: ReportLevel, lang: string) =>
  `/admin/reports/${kind}/${format}?level=${level}&lang=${lang}`

/** The file name a community report downloads as. */
export const communityReportFile = (kind: CommunityReportKind, format: ReportFormat, level: ReportLevel) => `${kind}-report-${level}.${format}`
