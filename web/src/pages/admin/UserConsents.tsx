import { Alert, Badge, Button, Card, Group, Loader, Select, Stack, Table, Text, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePaperConsent, useUserConsents, type ConsentState } from '../../api/privacy'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function stateBadge(s: ConsentState) {
  if (s.given) return { color: 'teal', key: 'given' }
  if (s.renewal) return { color: 'orange', key: 'renewal' }
  if (s.last?.action === 'withdrawn') return { color: 'red', key: 'withdrawn' }
  return { color: 'gray', key: 'none' }
}

/** A resident's consents: where they stand per purpose, the log, and a consent signed on paper. */
export function UserConsents({ userId, locale }: { userId: number; locale: string }) {
  const { t, i18n } = useTranslation()
  const q = useUserConsents(userId, i18n.language)
  const paper = usePaperConsent(userId)
  const [purpose, setPurpose] = useState<string | null>(null)
  const [note, setNote] = useState('')
  const { message, fields } = useApiErrors(paper.error)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { states, history } = q.data
  const title = (code: string) => states.find((s) => s.purpose === code)?.title ?? code
  return (
    <Stack>
      <Card withBorder>
        <Stack>
          <Title order={3} size="h4">{t('admin.user.consents.title')}</Title>
          {states.length === 0 ? (
            <Text size="sm" c="dimmed">{t('admin.user.consents.noneAsked')}</Text>
          ) : (
            <Table.ScrollContainer minWidth={440}>
              <Table aria-label={t('admin.user.consents.title')}>
                <Table.Tbody>
                  {states.map((s) => {
                    const b = stateBadge(s)
                    return (
                      <Table.Tr key={s.purpose}>
                        <Table.Td>{s.title}</Table.Td>
                        <Table.Td>
                          <Badge color={b.color} variant="light">{t(`admin.user.consents.state.${b.key}`)}</Badge>
                        </Table.Td>
                        <Table.Td>
                          <Text size="xs" c="dimmed">
                            {s.last ? `${formatDateTime(s.last.at, i18n.language)} · ${t(`admin.user.consents.via.${s.last.via}`)}` : ''}
                          </Text>
                        </Table.Td>
                      </Table.Tr>
                    )
                  })}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Card>
      {states.length > 0 && (
        <Card withBorder>
          <Stack>
            <Title order={3} size="h4">{t('admin.user.consents.paperTitle')}</Title>
            <Text size="sm" c="dimmed">{t('admin.user.consents.paperHint')}</Text>
            <Group align="flex-end">
              <Select label={t('admin.user.consents.purpose')} data={states.map((s) => ({ value: s.purpose, label: s.title }))} value={purpose}
                onChange={setPurpose} w={260} error={fields.purpose ?? fields.document} />
              <TextInput label={t('admin.user.consents.note')} placeholder={t('admin.user.consents.notePlaceholder')} value={note}
                onChange={(e) => setNote(e.currentTarget.value)} error={fields.via} />
              <Button disabled={!purpose} loading={paper.isPending} onClick={() => purpose && paper.mutate({ purpose, locale, note: note.trim() }, {
                onSuccess: () => {
                  setNote('')
                  notifications.show({ message: t('common.saved'), color: 'green' })
                },
              })}>
                {t('admin.user.consents.record')}
              </Button>
            </Group>
            {message && <Alert color="red">{message}</Alert>}
          </Stack>
        </Card>
      )}
      <Card withBorder>
        <Stack>
          <Title order={3} size="h4">{t('admin.user.consents.history')}</Title>
          {history.length === 0 ? (
            <Text size="sm" c="dimmed">{t('admin.user.consents.empty')}</Text>
          ) : (
            <Table.ScrollContainer minWidth={440}>
              <Table aria-label={t('admin.user.consents.history')}>
                <Table.Tbody>
                  {[...history].reverse().map((e) => (
                    <Table.Tr key={e.id}>
                      <Table.Td>{formatDateTime(e.at, i18n.language)}</Table.Td>
                      <Table.Td>{title(e.purpose)}</Table.Td>
                      <Table.Td>{t(`admin.user.consents.action.${e.action}`)}</Table.Td>
                      <Table.Td>
                        {t(`admin.user.consents.via.${e.via}`)}
                        {e.byUser ? ` · ${e.byUser.name}` : ''}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
        </Stack>
      </Card>
    </Stack>
  )
}
