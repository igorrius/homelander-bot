import { useTranslation } from 'react-i18next'
import type { ProjectPerms } from '../api/projects'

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
