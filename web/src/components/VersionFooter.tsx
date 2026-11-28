import { Anchor, Group, Stack, Text } from '@mantine/core'
import { IconArrowUpCircle, IconBug, IconExternalLink } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSummary } from '../api/admin'
import { useSite } from '../api/public'
import { bugReportUrl } from '../lib/bugReport'

const NAME = 'homelander-bot'

/** "v0.4.0 available", linking to its release page, when the server has seen a newer release. */
function UpdateLink() {
  const { t } = useTranslation()
  const update = useSummary().data?.update
  if (!update) return null
  return (
    <Anchor href={update.url} target="_blank" rel="noopener" size="xs" c="teal" fw={600} data-testid="update-available">
      <IconArrowUpCircle size={12} style={{ marginRight: 4, verticalAlign: '-1px' }} aria-hidden />
      {t('admin.updateAvailable', { version: update.version })}
    </Anchor>
  )
}

/**
 * The running build at the bottom of our pages. Residents and guests get
 * "homelander-bot · a1b2c3d" with only the repository linked; admins also get
 * the version linked to that build, a newer release when there is one, and
 * "Report a bug".
 */
export function VersionFooter({ admin = false }: { admin?: boolean }) {
  const { t } = useTranslation()
  const b = useSite().data?.build
  if (!b) return null
  const ext = { target: '_blank', rel: 'noopener' }
  const line = (
    <Text size="xs" c="dimmed" component="span">
      <Anchor href={b.repoUrl} {...ext} c="dimmed" inherit>
        {NAME}
      </Anchor>
      {' · '}
      {admin && b.url ? (
        <Anchor href={b.url} {...ext} c="dimmed" inherit title={b.commit || undefined}>
          {b.version}
          <IconExternalLink size={11} style={{ marginLeft: 2, verticalAlign: '-1px' }} aria-hidden />
        </Anchor>
      ) : (
        b.version
      )}
    </Text>
  )
  if (!admin) {
    return (
      <Group component="footer" justify="center" data-testid="version-footer">
        {line}
      </Group>
    )
  }
  // The admin navbar is narrow: the bug report gets its own line.
  return (
    <Stack component="footer" gap={2} data-testid="version-footer">
      {line}
      <UpdateLink />
      <Anchor href={bugReportUrl(b)} {...ext} size="xs" c="dimmed">
        <IconBug size={12} style={{ marginRight: 4, verticalAlign: '-1px' }} aria-hidden />
        {t('admin.reportBug')}
      </Anchor>
    </Stack>
  )
}
