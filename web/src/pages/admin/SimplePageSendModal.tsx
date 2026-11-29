import { Alert, Badge, Button, Checkbox, Divider, Group, Loader, Modal, MultiSelect, Stack, Text, Textarea, Title } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useChats, useLabels } from '../../api/chats'
import { usePageSends, useSendSimplePage } from '../../api/simplePages'
import type { DeliveryState } from '../../api/types'
import { reachesSomeone } from '../../lib/chats'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

const colors: Record<DeliveryState, string> = { pending: 'yellow', sent: 'teal', failed: 'red' }

function History({ pageId }: { pageId: number }) {
  const { t, i18n } = useTranslation()
  const sends = usePageSends(pageId, true)
  if (sends.isPending) return <Loader size="sm" />
  if (sends.isError) return <Alert color="red">{errorText(t, sends.error)}</Alert>
  if (sends.data.length === 0) return <Text size="sm" c="dimmed">{t('admin.simplePages.send.noHistory')}</Text>
  return (
    <Stack gap="md">
      {sends.data.map((s) => (
        <Stack key={s.at} gap={6}>
          <Text size="xs" c="dimmed">
            {formatDateTime(s.at, i18n.language)}
            {s.pin && ` · ${t('admin.simplePages.send.pinned')}`}
          </Text>
          {s.deliveries.map((d) => (
            <Stack key={d.id} gap={2} data-testid={`send-delivery-${d.id}`}>
              <Group justify="space-between" wrap="nowrap" gap="xs">
                <Text size="sm" fw={500} truncate style={{ minWidth: 0 }}>
                  {d.topicTitle ? `${d.chatTitle} › ${d.topicTitle}` : d.chatTitle}
                </Text>
                <Badge variant="light" color={colors[d.state]} style={{ flex: 'none' }}>
                  {t(`admin.feed.deliveries.state.${d.state}`)}
                </Badge>
              </Group>
              {/* A sent message with an error is a warning: it arrived, pinning failed. */}
              {d.error && <Text size="xs" c={d.state === 'sent' ? 'orange' : 'red'}>{d.error}</Text>}
            </Stack>
          ))}
        </Stack>
      ))}
    </Stack>
  )
}

/** Posts a link to the page's live edition to the chats that labels reach, optionally pinned. */
export function SimplePageSendModal({ pageId, title, opened, onClose }: { pageId: number; title: string; opened: boolean; onClose(): void }) {
  const { t } = useTranslation()
  const labels = useLabels()
  const chats = useChats()
  const send = useSendSimplePage(pageId)
  const [labelIds, setLabelIds] = useState<string[]>([])
  const [text, setText] = useState(title)
  const [pin, setPin] = useState(true)
  const { message, fields } = useApiErrors(send.error)
  const offered = labels.data && chats.data ? labels.data.filter((l) => reachesSomeone(l, chats.data)) : []
  const close = () => {
    send.reset()
    setLabelIds([])
    setText(title)
    onClose()
  }
  return (
    <Modal opened={opened} onClose={close} title={t('admin.simplePages.send.title')} size="lg">
      <Stack>
        {labels.isPending || chats.isPending ? (
          <Loader size="sm" />
        ) : offered.length === 0 ? (
          <Alert color="orange" p="xs">{t('admin.simplePages.send.noLabels')}</Alert>
        ) : (
          <MultiSelect label={t('admin.simplePages.send.labels')} description={t('admin.simplePages.send.labelsHint')}
            data={offered.map((l) => ({ value: String(l.id), label: l.name }))} value={labelIds} error={fields.labelIds}
            onChange={(v) => {
              send.reset()
              setLabelIds(v)
            }} />
        )}
        <Textarea label={t('admin.simplePages.send.text')} value={text} autosize minRows={2} maxLength={1000} error={fields.text}
          onChange={(e) => setText(e.currentTarget.value)} />
        <Checkbox label={t('admin.simplePages.send.pin')} description={t('admin.simplePages.send.pinHint')} checked={pin}
          onChange={(e) => setPin(e.currentTarget.checked)} />
        {message && <Alert color="red">{message}</Alert>}
        {send.isSuccess && <Text size="sm" c="teal">{t('admin.simplePages.send.done', { count: send.data.destinations })}</Text>}
        <Group justify="flex-end">
          <Button variant="default" onClick={close}>{t('common.close')}</Button>
          <Button loading={send.isPending} disabled={labelIds.length === 0 || !text.trim()}
            onClick={() => send.mutate({ labelIds: labelIds.map(Number), text: text.trim(), pin })}>
            {t('admin.simplePages.send.submit')}
          </Button>
        </Group>
        <Divider />
        <Title order={3} size="h5">{t('admin.simplePages.send.history')}</Title>
        <History pageId={pageId} />
      </Stack>
    </Modal>
  )
}
