import { Alert, Anchor, Badge, Button, Card, Divider, Group, Skeleton, Stack, Text, Textarea, Title } from '@mantine/core'
import { IconShieldCheck } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../api/client'
import { useMyPenalties, useSubmitAppeal, type MyPenalty } from '../../api/myPenalties'
import { EmptyState } from '../../components/EmptyState'
import { errorText } from '../../lib/errors'
import { formatDate } from '../../lib/format'
import { usePenaltyStatus } from '../../lib/penalties'
import { NotFoundPage } from '../NotFoundPage'

const maxText = 1000

function AppealForm({ p }: { p: MyPenalty }) {
  const { t, i18n } = useTranslation()
  const submit = useSubmitAppeal()
  const [text, setText] = useState('')
  const err = submit.error instanceof ApiError ? submit.error : null
  const notAppealable = err?.code === 'not_appealable'
  const fieldError = err?.fields?.text ? t(`cabinet.penalties.appeal.error.${err.fields.text}`, err.fields.text) : undefined
  const hint = p.appealUntil
    ? t('cabinet.penalties.appeal.until', { date: formatDate(p.appealUntil, i18n.language) })
    : t('cabinet.penalties.appeal.whileActive')
  return (
    <Stack gap="xs">
      <Textarea label={t('cabinet.penalties.appeal.label')} description={hint} value={text} onChange={(e) => setText(e.currentTarget.value)}
        autosize minRows={2} maxRows={8} maxLength={maxText} error={fieldError}
        rightSection={<Text size="xs" c="dimmed">{text.length}/{maxText}</Text>} rightSectionWidth={72}
        styles={{ section: { alignItems: 'flex-end', paddingBottom: 6 } }} />
      {notAppealable && <Alert color="orange" p="xs">{t('cabinet.penalties.appeal.notAppealable')}</Alert>}
      {submit.isError && !notAppealable && !fieldError && <Alert color="red" p="xs">{errorText(t, submit.error)}</Alert>}
      <Group justify="flex-end">
        <Button disabled={text.trim() === ''} loading={submit.isPending} onClick={() => submit.mutate({ id: p.id, text: text.trim() })}>
          {t('cabinet.penalties.appeal.submit')}
        </Button>
      </Group>
    </Stack>
  )
}

function AppealState({ appeal }: { appeal: NonNullable<MyPenalty['appeal']> }) {
  const { t } = useTranslation()
  const color = appeal.state === 'open' ? 'yellow' : appeal.state === 'accepted' ? 'teal' : 'gray'
  return (
    <Stack gap={4}>
      <Group gap="xs">
        <Text size="sm" fw={500}>{t('cabinet.penalties.appeal.title')}</Text>
        <Badge variant="light" color={color}>{t(`cabinet.penalties.appeal.${appeal.state}`)}</Badge>
      </Group>
      {appeal.answer && (
        <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
          {t('cabinet.penalties.appeal.answer', { answer: appeal.answer })}
        </Text>
      )}
    </Stack>
  )
}

function PenaltyItem({ p }: { p: MyPenalty }) {
  const { t, i18n } = useTranslation()
  const status = usePenaltyStatus()(p)
  return (
    <Card withBorder padding="md" data-testid={`my-penalty-${p.id}`}>
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap">
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Text fw={600}>{t(`admin.penalties.kind.${p.kind}`)}</Text>
            <Text size="sm" c="dimmed">{p.chats.map((c) => c.title).join(', ')} · {formatDate(p.startsAt, i18n.language)}</Text>
          </Stack>
          <Badge variant="light" color={status.color} style={{ flexShrink: 0, maxWidth: 'none' }}>{status.label}</Badge>
        </Group>
        {p.rule && ((p.rule.items?.length ?? 0) > 1 ? (
          <Stack gap={2}>
            {p.rule.items!.map((it) => (
              <Text key={it.anchor} size="sm">
                <Anchor href={it.url} target="_blank" rel="noopener">{t('admin.penalties.rule.number', { n: it.anchor })}</Anchor>
                {it.text && `: ${it.text.startsWith(`${it.anchor}.`) ? it.text.slice(it.anchor.length + 1).trim() : it.text}`}
              </Text>
            ))}
          </Stack>
        ) : (
          <Text size="sm">
            <Anchor href={p.rule.url} target="_blank" rel="noopener">{t('admin.penalties.rule.number', { n: p.rule.anchor })}</Anchor>
            {p.rule.text && `: ${p.rule.text}`}
          </Text>
        ))}
        {p.note && <Text size="sm">{t('cabinet.penalties.note', { note: p.note })}</Text>}
        {(p.appeal || p.appealable) && <Divider />}
        {p.appeal ? <AppealState appeal={p.appeal} /> : p.appealable && <AppealForm p={p} />}
      </Stack>
    </Card>
  )
}

/** The signed-in person's own penalties, with a way to appeal them. */
export function MyPenaltiesPage() {
  const { t } = useTranslation()
  const q = useMyPenalties()
  if (q.error instanceof ApiError && q.error.status === 404) return <NotFoundPage />
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">{t('cabinet.penalties.title')}</Title>
        <Text c="dimmed">{t('cabinet.penalties.subtitle')}</Text>
      </Stack>
      {q.isPending ? (
        <Skeleton h={160} radius="md" />
      ) : q.isError ? (
        <Alert color="red">{errorText(t, q.error)}</Alert>
      ) : q.data.items.length === 0 ? (
        <Card>
          <EmptyState icon={IconShieldCheck} title={t('cabinet.penalties.empty')} />
        </Card>
      ) : (
        <Stack>
          {q.data.items.map((p) => <PenaltyItem key={p.id} p={p} />)}
        </Stack>
      )}
    </Stack>
  )
}
