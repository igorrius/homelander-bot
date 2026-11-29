import { Alert, Anchor, Blockquote, Breadcrumbs, Card, Grid, Group, Loader, Stack, Text, Title } from '@mantine/core'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useLiftPenalty, usePenalty, type PenaltyDetail } from '../../api/penalties'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { AuditTable } from './AuditTable'
import { ModuleGate } from './ModuleOff'
import { personName, personPath, useUntil } from '../../lib/penalties'
import { PenaltyStateBadge } from './PenaltyTable'

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack gap={2}>
      <Text size="xs" c="dimmed" tt="uppercase" fw={600}>{label}</Text>
      <Text size="sm" component="div">{children}</Text>
    </Stack>
  )
}

function Summary({ p }: { p: PenaltyDetail }) {
  const { t, i18n } = useTranslation()
  const until = useUntil()
  const noticeColor = p.notice === 'failed' ? 'orange' : p.notice === 'sent' ? 'teal' : 'dimmed'
  return (
    <Card withBorder padding="md">
      <Stack gap="sm">
        <Fact label={t('admin.penalties.col.person')}>
          <Anchor component={Link} to={personPath(p.person)}>{personName(p.person)}</Anchor>
          {p.person.username && p.person.name && <Text span size="xs" c="dimmed">{` @${p.person.username}`}</Text>}
        </Fact>
        <Fact label={t('admin.penalties.col.until')}>{until(p)}</Fact>
        <Fact label={t('admin.penalties.col.issued')}>
          {p.issuedBy?.name ?? '—'} · {formatDateTime(p.createdAt, i18n.language)} · {t(`admin.penalties.via.${p.issuedVia}`)}
        </Fact>
        {p.note && <Fact label={t('admin.penalties.note')}>{p.note}</Fact>}
        {p.notice && (
          <Fact label={t('admin.penalties.notice.label')}>
            <Text span size="sm" c={noticeColor}>{t(`admin.penalties.notice.${p.notice}`)}</Text>
          </Fact>
        )}
      </Stack>
    </Card>
  )
}

function Chats({ p }: { p: PenaltyDetail }) {
  const { t, i18n } = useTranslation()
  const lift = useLiftPenalty()
  return (
    <Card withBorder padding="md">
      <Stack gap="xs">
        <Title order={3} size="h5">{t('admin.penalties.col.chats')}</Title>
        {lift.isError && <Alert color="red" p="xs">{errorText(t, lift.error)}</Alert>}
        <Stack gap={0}>
          {p.chats.map((c, i) => (
            <Group key={c.id} justify="space-between" align="flex-start" wrap="nowrap" gap="sm" py="xs"
              style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
              <Stack gap={4} style={{ minWidth: 0 }}>
                <Group gap="xs" wrap="wrap">
                  <Text size="sm" fw={500}>{c.title || `#${c.chatId}`}</Text>
                  <PenaltyStateBadge state={c.state} />
                </Group>
                {c.error && <Text size="xs" c="orange" style={{ overflowWrap: 'anywhere' }}>{c.error}</Text>}
                {c.liftedAt && (
                  <Text size="xs" c="dimmed">
                    {formatDateTime(c.liftedAt, i18n.language)}{c.liftedBy ? ` · ${c.liftedBy.name}` : ''}
                  </Text>
                )}
              </Stack>
              {c.state === 'active' && (
                <ConfirmButton size="xs" variant="light" color="teal" message={t('admin.penalties.liftChatMessage', { chat: c.title })}
                  onConfirm={() => lift.mutate({ id: p.id, chatId: c.chatId })}>
                  {t('admin.penalties.lift')}
                </ConfirmButton>
              )}
            </Group>
          ))}
        </Stack>
      </Stack>
    </Card>
  )
}

function Detail({ id }: { id: number }) {
  const { t, i18n } = useTranslation()
  const q = usePenalty(id)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const p = q.data
  return (
    <Stack>
      <Group gap="sm">
        <Title order={2} size="h3">{t(`admin.penalties.kind.${p.kind}`)}</Title>
        <PenaltyStateBadge state={p.state} />
      </Group>
      <Grid gap="md" align="flex-start">
        <Grid.Col span={{ base: 12, md: 4 }}>
          <Summary p={p} />
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 8 }}>
          <Stack>
            {p.evidence && (
              <Card withBorder padding="md">
                <Stack gap="xs">
                  <Title order={3} size="h5">{t('admin.penalties.evidence')}</Title>
                  <Blockquote p="sm" color="gray">
                    <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{p.evidence.text || t(`admin.penalties.messageKind.${p.evidence.kind}`, p.evidence.kind)}</Text>
                  </Blockquote>
                  <Text size="xs" c="dimmed">{formatDateTime(p.evidence.at, i18n.language)} · {t('admin.penalties.evidenceHint')}</Text>
                </Stack>
              </Card>
            )}
            <Chats p={p} />
            <Card withBorder padding="md">
              <Stack gap="xs">
                <Title order={3} size="h5">{t('admin.user.tabs.history')}</Title>
                <AuditTable entries={p.audit} />
              </Stack>
            </Card>
          </Stack>
        </Grid.Col>
      </Grid>
    </Stack>
  )
}

/** One penalty: what, where it stands per chat, the punished message and its audit. */
export function PenaltyPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/modules/penalties" size="sm">{t('admin.penalties.title')}</Anchor>
        <Text size="sm" c="dimmed">#{id}</Text>
      </Breadcrumbs>
      <ModuleGate code="penalties">
        <Detail id={id} />
      </ModuleGate>
    </Stack>
  )
}
