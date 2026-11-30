import type { ReactNode } from 'react'
import { Anchor, Group, Text } from '@mantine/core'
import { IconArrowUpCircle, IconBug } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSummary } from '../api/admin'
import { useSite } from '../api/public'
import { bugReportUrl } from '../lib/bugReport'

const ext = { target: '_blank', rel: 'noopener' }

/**
 * "Powered by Homelander", linked to the original repository. It keeps the
 * source visible wherever the app runs (NOTICE, ADR-0002); `children` follow it
 * on the same line.
 */
export function PoweredBy({ children }: { children?: ReactNode }) {
  const { t } = useTranslation()
  const b = useSite().data?.build
  if (!b) return null
  return (
    <Text size="xs" c="dimmed" component="span" data-testid="powered-by">
      {t('app.poweredBy')}{' '}
      <Anchor href={b.repoUrl} {...ext} c="dimmed" inherit>
        {t('app.name')}
      </Anchor>
      {children}
    </Text>
  )
}

/**
 * The bottom of the public built-in home page and simple pages:
 * "Powered by Homelander · a1b2c3d", with only the repository linked.
 */
export function VersionFooter() {
  const b = useSite().data?.build
  if (!b) return null
  return (
    <Group component="footer" justify="center" data-testid="version-footer">
      <PoweredBy>
        {' · '}
        {b.version}
      </PoweredBy>
    </Group>
  )
}

/** The cabinet's quiet version line under its title: the version as plain text. */
export function ResidentVersion() {
  const b = useSite().data?.build
  if (!b) return null
  return (
    <Text size="xs" c="dimmed" lh={1.3} data-testid="resident-version">
      {b.version}
    </Text>
  )
}

/**
 * The admin panel's quiet version line: the version linked to that build on
 * GitHub, then "v0.4.0 available" when the server has seen a newer release.
 */
export function AdminVersion() {
  const { t } = useTranslation()
  const b = useSite().data?.build
  const update = useSummary().data?.update
  if (!b) return null
  return (
    <Text size="xs" c="dimmed" component="div" lh={1.3} data-testid="admin-version">
      {b.url ? (
        <Anchor href={b.url} {...ext} c="dimmed" inherit title={b.commit || undefined}>
          {b.version}
        </Anchor>
      ) : (
        b.version
      )}
      {update && (
        <>
          {' · '}
          <Anchor href={update.url} {...ext} c="teal" fw={600} inherit data-testid="update-available">
            <IconArrowUpCircle size={12} style={{ marginRight: 2, verticalAlign: '-2px' }} aria-hidden />
            {t('admin.updateAvailable', { version: update.version })}
          </Anchor>
        </>
      )}
    </Text>
  )
}

/** "Report a bug": a new GitHub issue with only the version filled in. */
export function ReportBugLink() {
  const { t } = useTranslation()
  const b = useSite().data?.build
  if (!b) return null
  return (
    <Anchor href={bugReportUrl(b)} {...ext} size="xs" c="dimmed">
      <IconBug size={12} style={{ marginRight: 4, verticalAlign: '-1px' }} aria-hidden />
      {t('admin.reportBug')}
    </Anchor>
  )
}
