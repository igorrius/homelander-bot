import { ActionIcon, Alert, Anchor, Badge, Box, Button, Divider, Group, Modal, Stack, Text, TextInput } from '@mantine/core'
import { IconArrowDown, IconArrowUp, IconPlus, IconTrash, IconX } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useDeleteDocument, useDeleteEdition, useSaveDocumentSections, type AdminDocument, type DocumentSection } from '../../../api/documents'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { DocumentIcon } from '../../../components/documents/DocumentIcon'
import { errorText, fieldErrors } from '../../../lib/errors'
import { formatDateTime, formatSize } from '../../../lib/format'

/** Every file a document has or had: the current one, the earlier ones and an agent's that waits. */
export function EditionsDialog({ doc, onClose }: { doc: AdminDocument; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const remove = useDeleteEdition()
  return (
    <Modal opened onClose={onClose} title={t('admin.documents.history.title')} size="lg">
      <Stack gap="sm">
        <Text fw={500}>{doc.title}</Text>
        <Text size="sm" c="dimmed">{t('admin.documents.history.hint')}</Text>
        {doc.editions.map((e, i) => {
          const state = e.current ? 'current' : e.published ? 'earlier' : 'waiting'
          return (
            <Fragment key={e.id}>
              {i > 0 && <Divider />}
              <Group wrap="nowrap" gap="sm" data-testid={`edition-${e.id}`}>
                <DocumentIcon kind={e.kind} />
                <Stack gap={2} style={{ flex: 1, minWidth: 0 }}>
                  <Anchor size="sm" fw={500} href={e.open} target="_blank" rel="noopener noreferrer" style={{ overflowWrap: 'anywhere' }}>{e.fileName || e.open}</Anchor>
                  <Text size="xs" c="dimmed">{[formatDateTime(e.addedAt, i18n.language), e.size ? formatSize(e.size) : ''].filter(Boolean).join(' · ')}</Text>
                  <Group gap="xs">
                    <Badge size="sm" variant="light" color={{ current: 'green', earlier: 'gray', waiting: 'yellow' }[state]}>{t(`admin.documents.history.${state}`)}</Badge>
                    {state === 'waiting' && <Anchor size="xs" component={Link} to="/admin/proposals">{t('admin.documents.history.toProposals')}</Anchor>}
                  </Group>
                </Stack>
                {state === 'earlier' && (
                  <ConfirmButton size="xs" variant="subtle" color="red" title={t('admin.documents.history.delete')} message={t('admin.documents.history.deleteText')}
                    onConfirm={() => remove.mutate({ id: doc.id, edition: e.id })}>{t('common.delete')}</ConfirmButton>
                )}
              </Group>
            </Fragment>
          )
        })}
        {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
      </Stack>
    </Modal>
  )
}

export function DeleteDialog({ doc, onClose }: { doc: AdminDocument; onClose(): void }) {
  const { t } = useTranslation()
  const remove = useDeleteDocument()
  return (
    <Modal opened onClose={onClose} title={t('admin.documents.delete.title')} centered>
      <Stack>
        <Text>{t('admin.documents.delete.text', { title: doc.title })}</Text>
        {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button color="red" loading={remove.isPending} onClick={() => remove.mutate(doc.id, { onSuccess: onClose })}>{t('common.delete')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/** The sections of the list: names, order, new and removed ones, saved together. */
export function SectionsDialog({ sections, onClose }: { sections: DocumentSection[]; onClose(): void }) {
  const { t } = useTranslation()
  const save = useSaveDocumentSections()
  // key: a new section has no id yet.
  const [rows, setRows] = useState(() => sections.map((s) => ({ ...s, key: s.id })))
  const [next, setNext] = useState(-1)
  const fields = fieldErrors(t, save.error)
  const move = (i: number, by: number) => {
    save.reset()
    setRows((r) => {
      const out = [...r]
      ;[out[i], out[i + by]] = [out[i + by], out[i]]
      return out
    })
  }
  return (
    <Modal opened onClose={onClose} title={t('admin.documents.sectionsForm.title')}>
      <form onSubmit={(e) => { e.preventDefault(); save.mutate(rows.map(({ id, name }) => ({ id, name: name.trim() })), { onSuccess: onClose }) }}>
        <Stack gap="sm">
          <Text size="sm" c="dimmed">{t('admin.documents.sectionsForm.hint')}</Text>
          {rows.length === 0 && <Text size="sm">{t('admin.documents.sectionsForm.empty')}</Text>}
          {rows.map((s, i) => (
            <Group key={s.key} gap={4} wrap="nowrap" align="flex-start">
              <TextInput style={{ flex: 1 }} mr={4} aria-label={t('admin.documents.sectionsForm.name')} placeholder={t('admin.documents.sectionsForm.name')} value={s.name} required
                error={fields[`sections.${i}`]} data-autofocus={s.id === 0 || undefined}
                onChange={(e) => { const name = e.currentTarget.value; setRows((r) => r.map((x) => (x.key === s.key ? { ...x, name } : x))) }} />
              <ActionIcon size={36} variant="subtle" color="gray" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('admin.documents.sectionsForm.up', { name: s.name })}><IconArrowUp size={16} /></ActionIcon>
              <ActionIcon size={36} variant="subtle" color="gray" disabled={i === rows.length - 1} onClick={() => move(i, 1)} aria-label={t('admin.documents.sectionsForm.down', { name: s.name })}><IconArrowDown size={16} /></ActionIcon>
              <ActionIcon size={36} variant="subtle" color="red" onClick={() => { save.reset(); setRows((r) => r.filter((x) => x.key !== s.key)) }} aria-label={t('admin.documents.sectionsForm.remove', { name: s.name })}>{s.id ? <IconTrash size={16} /> : <IconX size={16} />}</ActionIcon>
            </Group>
          ))}
          <Box>
            <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => { setRows((r) => [...r, { id: 0, name: '', key: next }]); setNext(next - 1) }}>{t('admin.documents.sectionsForm.new')}</Button>
          </Box>
          {save.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, save.error)}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
