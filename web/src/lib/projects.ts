import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { ProjectPerms, WorkProgress } from '../api/projects'

/** "money, work" — a team member's ticks in words. */
export function permWords(t: (k: string) => string, p: ProjectPerms): string {
  return (['money', 'work', 'manage'] as const).filter((k) => p[k]).map((k) => t(`projects.perm.${k}`)).join(', ')
}

/** "1 Dec 2026 – 31 Jan 2027", "from …", "until …", or ''. Days are "YYYY-MM-DD". */
export function useDays() {
  const { t, i18n } = useTranslation()
  const day = (d: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(`${d}T00:00:00Z`))
  return {
    day,
    range: (from: string, to: string) =>
      from && to ? t('projects.dates.range', { from: day(from), to: day(to) }) : from ? t('projects.dates.from', { from: day(from) })
        : to ? t('projects.dates.until', { to: day(to) }) : '',
  }
}

/** Today as "YYYY-MM-DD" in the browser's time zone. */
export function today(): string {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

/** "Stages: 2 of 5 done" or "60% done": how far the work is, in words. */
export function progressText(t: TFunction, p: WorkProgress): string {
  return p.kind === 'stages' ? t('projects.work.stages', { done: p.done, total: p.total }) : t('projects.work.percent', { pct: p.percent })
}

/** A row of projects.list as the site reads it: how far the work is, from its progress columns. */
export function rowProgress(row: { progress?: number | null; stages_done?: number | null; stages_total?: number | null }): WorkProgress | null {
  if (row.progress === undefined || row.progress === null) return null
  if (row.stages_total) return { kind: 'stages', done: row.stages_done ?? 0, total: row.stages_total, percent: row.progress }
  return { kind: 'percent', percent: row.progress }
}

/** A project's page in the panel. */
export const projectAdminPath = (id: number) => `/admin/modules/projects/${id}`
