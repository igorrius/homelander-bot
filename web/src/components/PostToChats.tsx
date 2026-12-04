import { Alert, Button, Group, List, Modal, MultiSelect, Skeleton, Stack, Switch, Text } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconSpeakerphone } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLabels } from '../api/chats'
import { ApiError } from '../api/client'
import { useCardPreview, usePostCard, type CardPosted } from '../api/reportCards'
import { errorText } from '../lib/errors'

/** A refusal of a posting in words: no labels, no accepted chats, the renderer busy, or the server's own. */
function refusal(t: (k: string) => string, err: unknown): string {
  if (err instanceof ApiError && err.fields.labelIds === 'required') return t('reports.post.noLabels')
  if (err instanceof ApiError && err.fields.labelIds === 'no_chats') return t('reports.post.noChats')
  return errorText(t as never, err)
}

/**
 * Post to chats (reports design §8): a button and its confirm dialog — the chats the card will reach (for the
 * community reports the admin picks the labels first), the pin switch, and the result. The card is always the
 * report's open level, in the community's language; posting again replaces the card in place.
 */
export function PostToChats({ base, pickLabels = false }: { base: string; pickLabels?: boolean }) {
  const { t } = useTranslation()
  const [opened, { open, close }] = useDisclosure(false)
  return (
    <>
      <Button variant="light" size="sm" leftSection={<IconSpeakerphone size={16} />} onClick={open} data-testid="report-post">
        {t('reports.post.button')}
      </Button>
      <Modal opened={opened} onClose={close} title={t('reports.post.title')} centered>
        {opened && <PostDialog base={base} pickLabels={pickLabels} onClose={close} />}
      </Modal>
    </>
  )
}

/** The labels to post a community report to (the admin panel's label list). */
function LabelPicker({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const { t } = useTranslation()
  const labels = useLabels()
  return (
    <MultiSelect label={t('reports.post.labels')} description={t('reports.post.labelsHint')} value={value} onChange={onChange}
      data={(labels.data ?? []).map((l) => ({ value: String(l.id), label: l.name }))} searchable clearable
      comboboxProps={{ withinPortal: true }} data-testid="report-post-labels" />
  )
}

function PostDialog({ base, pickLabels, onClose }: { base: string; pickLabels: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const [picked, setPicked] = useState<string[]>([])
  const [pin, setPin] = useState(false)
  const [done, setDone] = useState<CardPosted | null>(null)
  const ids = picked.map(Number)
  const preview = useCardPreview(base, pickLabels ? ids : null, !pickLabels || ids.length > 0)
  const post = usePostCard(base)
  if (done) {
    return (
      <Stack gap="md" data-testid="report-post-result">
        <Alert color="teal">
          {t('reports.post.sent', { count: done.chats })}
          {done.replaced > 0 && <> {t('reports.post.replacedN', { count: done.replaced })}</>}
        </Alert>
        <Group justify="flex-end">
          <Button onClick={onClose}>{t('common.close')}</Button>
        </Group>
      </Stack>
    )
  }
  const pv = preview.data
  const places = pv?.places ?? []
  const people = pv?.people ?? 0
  const reach = places.length + people
  const noLabels = !pickLabels && pv !== undefined && pv.labelIds.length === 0
  const noChats = pv !== undefined && !noLabels && reach === 0 && (!pickLabels || ids.length > 0)
  return (
    <Stack gap="md" data-testid="report-post-dialog">
      <Text size="sm">{t('reports.post.intro')}</Text>
      {pickLabels && <LabelPicker value={picked} onChange={setPicked} />}
      {preview.isError ? (
        <Alert color="red">{refusal(t, preview.error)}</Alert>
      ) : preview.isLoading ? (
        <Skeleton h={48} />
      ) : noLabels ? (
        <Alert color="yellow" data-testid="report-post-refusal">{t('reports.post.noLabels')}</Alert>
      ) : noChats ? (
        <Alert color="yellow" data-testid="report-post-refusal">{t('reports.post.noChats')}</Alert>
      ) : reach > 0 ? (
        <Stack gap={4}>
          {places.length > 0 && <>
            <Text size="sm" fw={600}>{t('reports.post.places', { count: places.length })}</Text>
            <List size="sm" spacing={2} data-testid="report-post-places">
              {places.map((p, i) => <List.Item key={i}>{p.title}</List.Item>)}
            </List>
          </>}
          {people > 0 && <Text size="sm" fw={600} data-testid="report-post-people">{t('reports.post.people', { count: people })}</Text>}
          {pv && pv.cards > 0 && <Text size="sm" c="dimmed">{t('reports.post.replaces', { count: pv.cards })}</Text>}
        </Stack>
      ) : null}
      <Switch label={t('reports.post.pin')} description={t('reports.post.pinHint')} checked={pin}
        onChange={(e) => setPin(e.currentTarget.checked)} data-testid="report-post-pin" />
      {post.error && <Alert color="red" data-testid="report-post-error">{refusal(t, post.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
        <Button leftSection={<IconSpeakerphone size={16} />} loading={post.isPending} disabled={reach === 0}
          data-testid="report-post-confirm"
          onClick={() => post.mutate({ pin, labelIds: pickLabels ? ids : undefined }, { onSuccess: setDone })}>
          {t('reports.post.confirm')}
        </Button>
      </Group>
    </Stack>
  )
}
