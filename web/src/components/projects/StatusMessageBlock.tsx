import { Alert, Badge, Button, Card, Group, MultiSelect, Paper, Skeleton, Stack, Switch, Text, Title } from '@mantine/core'
import { IconPin, IconSend } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePostStatus, useProjectOptions, useProjectStatus, useUpdateProject, type Project, type ProjectStatusInfo } from '../../api/projects'
import { useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ConfirmButton } from '../ConfirmButton'

/** Telegram HTML as the server escapes it (html.EscapeString) back to text. */
function unescape(s: string): string {
  return s.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&#34;/g, '"').replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, '&')
}

/** One line of the message: its <b> parts bold, the rest as text. */
function Line({ line }: { line: string }) {
  const parts = line.split(/(<b>.*?<\/b>)/)
  return (
    <>
      {parts.map((part, i) => {
        const bold = /^<b>(.*)<\/b>$/.exec(part)
        return bold ? <b key={i}>{unescape(bold[1])}</b> : <Fragment key={i}>{unescape(part)}</Fragment>
      })}
    </>
  )
}

/** The status message as the chats will show it: the text and its buttons. */
export function StatusPreview({ info }: { info: ProjectStatusInfo }) {
  const lines = info.text.split('\n')
  return (
    <Paper withBorder radius="md" p="sm" maw={460} bg="var(--mantine-color-default-hover)" data-testid="status-preview">
      <Stack gap="xs">
        <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
          {lines.map((l, i) => (
            <Fragment key={i}>
              {i > 0 && '\n'}
              <Line line={l} />
            </Fragment>
          ))}
        </Text>
        {info.buttons.length > 0 && (
          <Group gap={6} grow>
            {info.buttons.map((b, i) => (
              <Paper key={i} withBorder radius="sm" px="xs" py={4} ta="center">
                <Text size="sm" fw={500} truncate>{b.text}</Text>
              </Paper>
            ))}
          </Group>
        )}
      </Stack>
    </Paper>
  )
}

/**
 * The status message (§9): Announce to, a preview of the exact text, the last posting and Post status to chats. For
 * the Project tick and admins; the same block in the cabinet and the admin panel.
 */
export function StatusMessageBlock({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const options = useProjectOptions()
  const update = useUpdateProject(p.id)
  const labelErr = useApiErrors(update.error)
  const status = useProjectStatus(p.id, p.published)
  const post = usePostStatus(p.id)
  const postErr = useApiErrors(post.error)
  const [labels, setLabels] = useState(p.labelIds.map(String))
  const [pin, setPin] = useState(false)
  const savedLabels = labels.length === p.labelIds.length && labels.every((l) => p.labelIds.includes(Number(l)))
  const labelData = (options.data?.labels ?? []).map((l) => ({ value: String(l.id), label: l.name }))
  const posted = status.data?.posted
  return (
    <Card withBorder data-testid="manage-telegram">
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={2} size="h4">{t('manage.telegram.title')}</Title>
          <Text size="sm" c="dimmed">{t('manage.telegram.hint')}</Text>
        </Stack>
        <MultiSelect label={t('manage.telegram.labels')} description={t('manage.telegram.labelsHint')} data={labelData} value={labels}
          onChange={(v) => {
            update.reset()
            setLabels(v)
          }} searchable clearable nothingFoundMessage={t('manage.telegram.noLabels')} error={labelErr.fields.labelIds} data-testid="announce-labels" />
        {options.data && labelData.length === 0 && <Text size="sm" c="dimmed">{t('manage.telegram.noLabels')}</Text>}
        {labelErr.message && <Alert color="red">{labelErr.message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {update.isSuccess && savedLabels && <Text size="sm" c="teal">{t('common.saved')}</Text>}
          <Button variant="default" disabled={savedLabels} loading={update.isPending}
            onClick={() => update.mutate({ labelIds: labels.map(Number) })}>
            {t('manage.telegram.saveLabels')}
          </Button>
        </Group>
        {!p.published ? (
          <Text size="sm" c="dimmed">{t('manage.telegram.draft')}</Text>
        ) : (
          <Stack gap="sm">
            <Text size="sm" fw={500}>{t('manage.telegram.preview')}</Text>
            {status.isPending ? <Skeleton h={120} maw={460} radius="md" /> : status.data && <StatusPreview info={status.data} />}
            <Group gap="xs" data-testid="status-posted">
              {posted ? (
                <>
                  <Text size="sm" c="dimmed">
                    {t('manage.telegram.posted', { date: formatDateTime(posted.at, i18n.language), name: posted.by || '—', count: posted.chats })}
                  </Text>
                  {posted.pin && !posted.final && <Badge variant="light" color="orange" leftSection={<IconPin size={12} />}>{t('manage.telegram.pinned')}</Badge>}
                  {posted.final && <Badge variant="light" color="gray">{t('manage.telegram.finalBadge')}</Badge>}
                </>
              ) : (
                <Text size="sm" c="dimmed">{t('manage.telegram.never')}</Text>
              )}
            </Group>
            {p.can.postStatus ? (
              <Stack gap="xs">
                <Switch label={t('manage.telegram.pin')} description={t('manage.telegram.pinHint')} checked={pin} onChange={(e) => setPin(e.currentTarget.checked)} />
                {!savedLabels || p.labelIds.length === 0 ? (
                  <Text size="sm" c="orange">{t('manage.telegram.needLabels')}</Text>
                ) : null}
                <Group gap="sm">
                  <ConfirmButton leftSection={<IconSend size={16} />} loading={post.isPending} disabled={!savedLabels || p.labelIds.length === 0}
                    message={t(posted ? 'manage.telegram.repostConfirm' : 'manage.telegram.postConfirm')} onConfirm={() => post.mutate({ pin })}
                    data-testid="post-status">
                    {t(posted ? 'manage.telegram.repost' : 'manage.telegram.post')}
                  </ConfirmButton>
                  {post.isSuccess && !post.isPending && <Text size="sm" c="teal">{t('manage.telegram.sent', { count: post.data.chats })}</Text>}
                </Group>
                {(postErr.message || postErr.fields.labelIds) && <Alert color="red">{postErr.message ?? postErr.fields.labelIds}</Alert>}
              </Stack>
            ) : (
              <Text size="sm" c="dimmed">{t('manage.telegram.finished')}</Text>
            )}
          </Stack>
        )}
      </Stack>
    </Card>
  )
}
