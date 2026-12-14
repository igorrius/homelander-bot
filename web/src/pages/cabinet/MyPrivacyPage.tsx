import { Alert, Anchor, Badge, Button, Card, Group, List, Loader, Stack, Table, Text, Title } from '@mantine/core'
import { IconDownload, IconEraser, IconShieldLock } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useEraseRequest, useMyConsents, useWithdrawConsent, type MyConsent } from '../../api/consents'
import { ConfirmButton } from '../../components/ConfirmButton'
import { ConsentDialog } from '../../components/consent/ConsentDialog'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function status(c: MyConsent): { color: string; key: string } {
  if (c.given) return { color: 'teal', key: 'given' }
  if (c.renewal) return { color: 'orange', key: 'renewal' }
  if (c.last?.action === 'withdrawn') return { color: 'red', key: 'withdrawn' }
  return { color: 'gray', key: 'none' }
}

function ConsentCard({ c }: { c: MyConsent }) {
  const { t, i18n } = useTranslation()
  const withdraw = useWithdrawConsent()
  const [asking, setAsking] = useState(false)
  const s = status(c)
  return (
    <Card withBorder data-testid={`consent-${c.purpose}`}>
      <Stack gap="xs">
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Text fw={600}>{c.title}</Text>
            {c.description && <Text size="sm" c="dimmed">{c.description}</Text>}
          </Stack>
          <Badge color={s.color} variant="light" style={{ flex: 'none' }}>{t(`myPrivacy.state.${s.key}`)}</Badge>
        </Group>
        {c.data.length > 0 && (
          <Text size="sm">
            <Text span c="dimmed" size="sm">{t('myPrivacy.data')} </Text>
            {c.data.join(', ')}
          </Text>
        )}
        {c.last && (
          <Text size="xs" c="dimmed">
            {t(`myPrivacy.lastAction.${c.last.action}`, { at: formatDateTime(c.last.at, i18n.language) })}
          </Text>
        )}
        <Group gap="xs">
          {!c.given && (
            <Button size="xs" onClick={() => setAsking(true)}>{t(c.renewal ? 'myPrivacy.agreeAgain' : 'myPrivacy.agree')}</Button>
          )}
          {c.given && (
            <ConfirmButton size="xs" variant="default" loading={withdraw.isPending}
              message={t(c.purpose === 'users.account' ? 'myPrivacy.withdrawAccount' : 'myPrivacy.withdrawConfirm', { purpose: c.title })}
              onConfirm={() => withdraw.mutate(c.purpose)}>
              {t('myPrivacy.withdraw')}
            </ConfirmButton>
          )}
          {c.given && <Button size="xs" variant="subtle" onClick={() => setAsking(true)}>{t('myPrivacy.readText')}</Button>}
        </Group>
        {withdraw.error && <Alert color="red">{errorText(t, withdraw.error)}</Alert>}
      </Stack>
      {asking && <ConsentDialog purpose={c.purpose} onClose={() => setAsking(false)} />}
    </Card>
  )
}

/** Asking the admins to erase the person's data (when they moved out, say), or taking the request back. */
function EraseCard({ requestedAt }: { requestedAt?: string | null }) {
  const { t, i18n } = useTranslation()
  const erase = useEraseRequest()
  return (
    <Card withBorder data-testid="erase-card">
      <Stack gap="xs">
        <Group gap="xs">
          <IconEraser size={20} stroke={1.6} />
          <Title order={2} size="h4">{t('myPrivacy.erase.title')}</Title>
        </Group>
        {requestedAt ? (
          <>
            <Text size="sm">{t('myPrivacy.erase.requested', { at: formatDateTime(requestedAt, i18n.language) })}</Text>
            <Group>
              <Button size="xs" variant="default" loading={erase.isPending} onClick={() => erase.mutate(false)}>
                {t('myPrivacy.erase.cancel')}
              </Button>
            </Group>
          </>
        ) : (
          <>
            <Text size="sm" c="dimmed">{t('myPrivacy.erase.about')}</Text>
            <Group>
              <ConfirmButton size="xs" color="red" variant="light" loading={erase.isPending}
                message={t('myPrivacy.erase.confirm')} onConfirm={() => erase.mutate(true)}>
                {t('myPrivacy.erase.ask')}
              </ConfirmButton>
            </Group>
          </>
        )}
        {erase.error && <Alert color="red">{errorText(t, erase.error)}</Alert>}
      </Stack>
    </Card>
  )
}

/** The person's own data: their consents per purpose, the log, a copy of their data and their rights. */
export function MyPrivacyPage() {
  const { t, i18n } = useTranslation()
  const q = useMyConsents(i18n.language)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { consents, history, policyUrl, eraseRequestedAt } = q.data
  const title = (code: string) => consents.find((c) => c.purpose === code)?.title ?? code
  return (
    <Stack gap="lg">
      <Group gap="sm">
        <IconShieldLock size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
        <Title order={1} size="h2">{t('myPrivacy.title')}</Title>
      </Group>
      <Text c="dimmed">{t('myPrivacy.intro')}</Text>
      {consents.length === 0 ? (
        <Text>{t('myPrivacy.noneAsked')}</Text>
      ) : (
        <Stack gap="sm">{consents.map((c) => <ConsentCard key={c.purpose} c={c} />)}</Stack>
      )}
      <Card withBorder>
        <Stack gap="xs">
          <Title order={2} size="h4">{t('myPrivacy.rightsTitle')}</Title>
          <List size="sm" spacing={4}>
            <List.Item>{t('myPrivacy.rights.access')}</List.Item>
            <List.Item>{t('myPrivacy.rights.fix')}</List.Item>
            <List.Item>{t('myPrivacy.rights.withdraw')}</List.Item>
            <List.Item>{t('myPrivacy.rights.complain')}</List.Item>
          </List>
          <Group gap="sm">
            <Button component="a" href="/api/v1/me/export" download leftSection={<IconDownload size={16} />} variant="light" size="xs">
              {t('myPrivacy.export')}
            </Button>
            <Anchor href={policyUrl} target="_blank" size="sm">{t('myPrivacy.policy')}</Anchor>
          </Group>
        </Stack>
      </Card>
      <EraseCard requestedAt={eraseRequestedAt} />
      <Card withBorder>
        <Stack gap="xs">
          <Title order={2} size="h4">{t('myPrivacy.history')}</Title>
          {history.length === 0 ? (
            <Text size="sm" c="dimmed">{t('myPrivacy.historyEmpty')}</Text>
          ) : (
            <Table.ScrollContainer minWidth={360}>
              <Table aria-label={t('myPrivacy.history')}>
                <Table.Tbody>
                  {[...history].reverse().map((e) => (
                    <Table.Tr key={e.id}>
                      <Table.Td><Text size="sm">{formatDateTime(e.at, i18n.language)}</Text></Table.Td>
                      <Table.Td><Text size="sm">{title(e.purpose)}</Text></Table.Td>
                      <Table.Td><Text size="sm">{e.action === 'attested' && e.byUser ? t('myPrivacy.action.attestedBy', { name: e.byUser.name }) : t(`myPrivacy.action.${e.action}`)} · {t(`myPrivacy.via.${e.via}`)}</Text></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Card>
      <Stack gap={2}>
        <Anchor component={Link} to="/my/tokens" size="sm" data-testid="my-tokens-link">{t('myTokens.title')}</Anchor>
        <Text size="xs" c="dimmed">{t('myPrivacy.tokensHint')}</Text>
      </Stack>
    </Stack>
  )
}
