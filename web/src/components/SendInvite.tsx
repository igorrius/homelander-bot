import { Alert, Button, Group, List, Modal, Skeleton, Stack, Switch, Text, Textarea } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconBrandTelegram, IconSend } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { useInvitePreview, usePostInvite } from '../api/invite'
import { errorText } from '../lib/errors'
import { LabelMultiSelect } from './LabelPicker'

const maxText = 2000

/** A refusal in words: no labels, no accepted chats, or the server's own. */
function refusal(t: (k: string) => string, err: unknown): string {
  if (err instanceof ApiError && err.fields.labelIds === 'required') return t('admin.invite.send.noLabels')
  if (err instanceof ApiError && err.fields.labelIds === 'no_chats') return t('admin.invite.send.noChats')
  return errorText(t as never, err)
}

/**
 * Send to chats (Invite residents): posts the invitation to join, a text the admin can edit and a "Join" button that
 * opens the bot, to the chats and topics of the labels picked. For communities whose chat was there before.
 */
export function SendInvite() {
  const { t } = useTranslation()
  const [opened, { open, close }] = useDisclosure(false)
  return (
    <>
      <Button variant="light" size="xs" leftSection={<IconBrandTelegram size={16} />} onClick={open} data-testid="invite-send">
        {t('admin.invite.send.button')}
      </Button>
      <Modal opened={opened} onClose={close} title={t('admin.invite.send.title')} size="lg" centered>
        {opened && <SendDialog onClose={close} />}
      </Modal>
    </>
  )
}

function SendDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const [ids, setIds] = useState<number[]>([])
  const [text, setText] = useState<string | null>(null)
  const [pin, setPin] = useState(true)
  const [sent, setSent] = useState<number | null>(null)
  const preview = useInvitePreview(ids)
  const post = usePostInvite()
  const pv = preview.data
  if (sent !== null) {
    return (
      <Stack gap="md" data-testid="invite-send-result">
        <Alert color="teal">{t('admin.invite.send.sent', { count: sent })}</Alert>
        <Group justify="flex-end">
          <Button onClick={onClose}>{t('common.close')}</Button>
        </Group>
      </Stack>
    )
  }
  const places = ids.length > 0 ? (pv?.places ?? []) : []
  // The default text until the admin edits it.
  const body = text ?? pv?.text ?? ''
  const tooLong = body.length > maxText
  return (
    <Stack gap="md" data-testid="invite-send-dialog">
      <Text size="sm">{t('admin.invite.send.intro')}</Text>
      <LabelMultiSelect label={t('admin.invite.send.labels')} description={t('admin.invite.send.labelsHint')} value={ids}
        onChange={setIds} data-testid="invite-send-labels" />
      {preview.isError ? (
        <Alert color="red">{refusal(t, preview.error)}</Alert>
      ) : ids.length === 0 ? null : preview.isFetching && !pv ? (
        <Skeleton h={48} />
      ) : places.length === 0 ? (
        <Alert color="yellow" data-testid="invite-send-refusal">{t('admin.invite.send.noChats')}</Alert>
      ) : (
        <Stack gap={4}>
          <Text size="sm" fw={600}>{t('admin.invite.send.places', { count: places.length })}</Text>
          <List size="sm" spacing={2} data-testid="invite-send-places">
            {places.map((p, i) => <List.Item key={i}>{p.title}</List.Item>)}
          </List>
        </Stack>
      )}
      {text === null && !pv ? <Skeleton h={120} /> : (
        <Textarea label={t('admin.invite.send.text')} description={t('admin.invite.send.textHint')} autosize minRows={5}
          maxRows={14} value={body} onChange={(e) => setText(e.currentTarget.value)}
          error={tooLong ? t('admin.invite.send.tooLong', { max: maxText }) : undefined} data-testid="invite-send-text" />
      )}
      <Switch label={t('admin.invite.send.pin')} description={t('admin.invite.send.pinHint')} checked={pin}
        onChange={(e) => setPin(e.currentTarget.checked)} data-testid="invite-send-pin" />
      {post.error && <Alert color="red" data-testid="invite-send-error">{refusal(t, post.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
        <Button leftSection={<IconSend size={16} />} loading={post.isPending}
          disabled={places.length === 0 || body.trim() === '' || tooLong} data-testid="invite-send-confirm"
          onClick={() => post.mutate({ labelIds: ids, text: body, pin }, { onSuccess: (r) => setSent(r.chats) })}>
          {t('admin.invite.send.confirm')}
        </Button>
      </Group>
    </Stack>
  )
}
