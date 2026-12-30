import { ActionIcon, Alert, Anchor, Badge, Box, Button, Card, Divider, Group, Loader, Menu, SegmentedControl, Select, Stack, Text, TextInput, Title } from '@mantine/core'
import { useClipboard } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconCopy, IconDots, IconFolders, IconHistory, IconPencil, IconPlus, IconSearch, IconTrash } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAdminDocuments, type AdminDocument, type AdminDocuments } from '../../../api/documents'
import { visibilities, type Visibility } from '../../../api/types'
import { CountBadge } from '../../../components/CountBadge'
import { DocumentIcon } from '../../../components/documents/DocumentIcon'
import { matches, useDocumentMeta } from '../../../lib/documents'
import { EmptyState } from '../../../components/EmptyState'
import { PageHeader } from '../../../components/PageHeader'
import { errorText } from '../../../lib/errors'
import { ModuleGate } from '../ModuleOff'
import { VisibilityBadge } from '../VisibilityControl'
import { DeleteDialog, EditionsDialog, SectionsDialog } from './DocumentDialogs'
import { DocumentForm } from './DocumentForm'

type Dialog = { kind: 'add' | 'sections' } | { kind: 'edit' | 'history' | 'delete'; id: number }

function Row({ d, onOpen }: { d: AdminDocument; onOpen(x: Dialog): void }) {
  const { t } = useTranslation()
  const meta = useDocumentMeta()
  const clipboard = useClipboard()
  // The file itself, signed for this admin; a document whose only file waits has no current one.
  const file = d.editions.find((e) => e.current) ?? d.editions[0]
  const waiting = d.editions.some((e) => !e.published)
  const badges = (
    <Group gap={6} wrap="nowrap" lh={0}>
      {waiting && <Badge variant="light" color="yellow" miw="max-content">{t('admin.documents.waiting')}</Badge>}
      <VisibilityBadge value={d.visibility} />
    </Group>
  )
  return (
    <Group wrap="nowrap" gap="sm" px="md" py="sm" data-testid={`document-${d.id}`}>
      <DocumentIcon kind={d.kind} />
      <Stack gap={0} style={{ flex: 1, minWidth: 0 }}>
        <Anchor fw={500} href={file?.open} target="_blank" rel="noopener noreferrer" style={{ overflowWrap: 'anywhere' }}>{d.title}</Anchor>
        {d.description && <Text size="sm" lineClamp={2}>{d.description}</Text>}
        <Text size="xs" c="dimmed">{meta(d)}</Text>
        <Box hiddenFrom="xs" mt={6}>{badges}</Box>
      </Stack>
      <Box visibleFrom="xs">{badges}</Box>
      <Menu position="bottom-end" withinPortal>
        <Menu.Target>
          <ActionIcon variant="subtle" color="gray" aria-label={t('admin.documents.actions', { title: d.title })}><IconDots size={18} /></ActionIcon>
        </Menu.Target>
        <Menu.Dropdown>
          <Menu.Item leftSection={<IconPencil size={16} />} onClick={() => onOpen({ kind: 'edit', id: d.id })}>{t('common.edit')}</Menu.Item>
          <Menu.Item leftSection={<IconCopy size={16} />} onClick={() => { clipboard.copy(d.link); notifications.show({ message: t('admin.documents.copied') }) }}>{t('admin.documents.copyLink')}</Menu.Item>
          <Menu.Item leftSection={<IconHistory size={16} />} rightSection={<CountBadge size="sm" variant="light" n={d.editions.length} />} onClick={() => onOpen({ kind: 'history', id: d.id })}>{t('admin.documents.history.open')}</Menu.Item>
          <Menu.Divider />
          <Menu.Item color="red" leftSection={<IconTrash size={16} />} onClick={() => onOpen({ kind: 'delete', id: d.id })}>{t('common.delete')}</Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </Group>
  )
}

function List({ data, onOpen }: { data: AdminDocuments; onOpen(x: Dialog): void }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const [who, setWho] = useState<'all' | Visibility>('all')
  if (data.documents.length === 0) {
    return <EmptyState icon={IconFolders} title={t('admin.documents.empty')} hint={t('admin.documents.emptyHint')}
      action={<Button leftSection={<IconPlus size={16} />} onClick={() => onOpen({ kind: 'add' })}>{t('admin.documents.add')}</Button>} />
  }
  const options = (['all', ...visibilities] as const).map((v) => ({
    value: v, text: t(`admin.documents.filter.${v}`), n: data.documents.filter((d) => v === 'all' || d.visibility === v).length,
  }))
  const names = new Map(data.sections.map((s) => [s.id, s.name]))
  const shown = data.documents.filter((d) => (who === 'all' || d.visibility === who) && matches(q.trim(), d.title, d.description, names.get(d.sectionId ?? 0) ?? ''))
  const groups = [...data.sections.map((s) => ({ id: s.id as number | null, name: s.name })), { id: null, name: data.sections.length > 0 ? t('documents.other') : '' }]
    .map((s) => ({ ...s, documents: shown.filter((d) => (d.sectionId ?? null) === s.id) }))
    .filter((s) => s.documents.length > 0)
  return (
    <>
      <Group justify="space-between" gap="sm">
        <TextInput value={q} onChange={(e) => setQ(e.currentTarget.value)} placeholder={t('documents.search')} aria-label={t('documents.search')}
          leftSection={<IconSearch size={16} />} style={{ flex: '1 1 240px' }} maw={{ base: '100%', xs: 420 }} />
        <SegmentedControl visibleFrom="xs" aria-label={t('admin.documents.filter.label')} value={who} onChange={(v) => setWho(v as typeof who)} styles={{ label: { paddingInline: 8 } }}
          data={options.map((o) => ({ value: o.value, label: <Group gap={6} wrap="nowrap" justify="center"><span>{o.text}</span><CountBadge size="sm" variant="light" n={o.n} /></Group> }))} />
        <Select hiddenFrom="xs" w="100%" aria-label={t('admin.documents.filter.label')} allowDeselect={false} value={who} onChange={(v) => setWho((v ?? 'all') as typeof who)}
          data={options.map((o) => ({ value: o.value, label: `${o.text} · ${o.n}` }))} />
      </Group>
      {groups.length === 0 && <Text c="dimmed">{t('documents.noneFound')}</Text>}
      {groups.map((s) => (
        <Stack key={s.id ?? 0} gap="xs">
          {s.name && <Group gap={8}><Title order={3} size="h5">{s.name}</Title><CountBadge size="sm" variant="light" n={s.documents.length} /></Group>}
          <Card withBorder p={0}>
            {s.documents.map((d, i) => (
              <Fragment key={d.id}>
                {i > 0 && <Divider />}
                <Row d={d} onOpen={onOpen} />
              </Fragment>
            ))}
          </Card>
        </Stack>
      ))}
    </>
  )
}

function Documents() {
  const { t } = useTranslation()
  const q = useAdminDocuments()
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const close = () => setDialog(null)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const doc = dialog && 'id' in dialog ? q.data.documents.find((d) => d.id === dialog.id) : undefined
  return (
    <Stack>
      <Group gap="xs">
        <Button leftSection={<IconPlus size={16} />} onClick={() => setDialog({ kind: 'add' })}>{t('admin.documents.add')}</Button>
        <Button variant="default" leftSection={<IconFolders size={16} />} rightSection={<CountBadge size="sm" variant="light" n={q.data.sections.length} />} onClick={() => setDialog({ kind: 'sections' })}>{t('admin.documents.sections')}</Button>
      </Group>
      <List data={q.data} onOpen={setDialog} />
      {dialog?.kind === 'add' && <DocumentForm sections={q.data.sections} onClose={close} />}
      {dialog?.kind === 'sections' && <SectionsDialog sections={q.data.sections} onClose={close} />}
      {doc && dialog?.kind === 'edit' && <DocumentForm doc={doc} sections={q.data.sections} onClose={close} />}
      {doc && dialog?.kind === 'history' && <EditionsDialog doc={doc} onClose={close} />}
      {doc && dialog?.kind === 'delete' && <DeleteDialog doc={doc} onClose={close} />}
    </Stack>
  )
}

/** The community's documents: files and links, their sections, who sees each, and their history. */
export function DocumentsAdminPage() {
  const { t } = useTranslation()
  return (
    <Stack>
      <PageHeader icon={IconFolders} title={t('admin.documents.title')} description={t('admin.documents.description')} />
      <ModuleGate code="documents"><Documents /></ModuleGate>
    </Stack>
  )
}
