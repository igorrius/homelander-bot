import { Alert, Anchor, Badge, Breadcrumbs, Button, Card, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { IconGavel, IconShieldCheck } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { usePenaltyPerson } from '../../api/penalties'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'
import { personName } from '../../lib/penalties'
import { PenaltyPager } from './PenaltyPager'
import { PenaltyTable } from './PenaltyTable'
import { PageLink } from '../../components/PageLink'

/** Opens the issue page with this person already picked. */
export function IssueButton({ messenger, externalId }: { messenger: string; externalId: string }) {
  const { t } = useTranslation()
  const to = `/admin/modules/penalties/new?messenger=${encodeURIComponent(messenger)}&externalId=${encodeURIComponent(externalId)}`
  return (
    <Button component={Link} to={to} size="sm" variant="light" leftSection={<IconGavel size={16} />}>
      {t('admin.penalties.issue.new')}
    </Button>
  )
}

function Person({ messenger, externalId }: { messenger: string; externalId: string }) {
  const { t, i18n } = useTranslation()
  const [page, setPage] = useState(1)
  const q = usePenaltyPerson(messenger, externalId, page)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { person, items, total } = q.data
  return (
    <Stack>
      <Card withBorder padding="md">
        <Stack gap="xs">
          <Group justify="space-between" align="flex-start" gap="sm">
          <Group gap="sm" wrap="wrap">
            <Title order={2} size="h3">{personName(person)}</Title>
            {person.userId ? (
              <PageLink to={`/admin/users/${person.userId}?tab=penalties`} size="sm">{t('admin.penalties.person.card')}</PageLink>
            ) : (
              <Badge variant="light" color="gray">{t('admin.penalties.person.notRegistered')}</Badge>
            )}
          </Group>
            <IssueButton messenger={person.messenger} externalId={person.externalId} />
          </Group>
          <Group gap="md">
            {person.username && person.name && <Text size="sm">@{person.username}</Text>}
            <Text size="sm" c="dimmed">{t('admin.penalties.person.telegramId', { id: person.externalId })}</Text>
          </Group>
          {person.chats.length > 0 && (
            <Text size="sm" c="dimmed">
              {t('admin.penalties.person.seen')}{' '}
              {person.chats.map((c) => `${c.title || `#${c.chatId}`} (${formatDateTime(c.lastSeenAt, i18n.language)})`).join(', ')}
            </Text>
          )}
        </Stack>
      </Card>
      {items.length === 0 ? <EmptyState icon={IconShieldCheck} title={t('admin.penalties.empty.person')} /> : (
        <Stack gap={0}>
          <PenaltyTable items={items} withPerson={false} canLift />
          <PenaltyPager total={total} page={page} onChange={setPage} />
        </Stack>
      )}
    </Stack>
  )
}

/** A messenger account that may not be registered: who they are and their penalties. */
export function PenaltyPersonPage() {
  const { t } = useTranslation()
  const { messenger = '', externalId = '' } = useParams()
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/modules/penalties" size="sm">{t('admin.penalties.title')}</Anchor>
        <Text size="sm" c="dimmed">{externalId}</Text>
      </Breadcrumbs>
      <ModuleGate code="penalties">
        <Person messenger={messenger} externalId={externalId} />
      </ModuleGate>
    </Stack>
  )
}
