import { Alert, Anchor, Button, Group, Stack, Text } from '@mantine/core'
import { IconAlertTriangle, IconArrowRight, IconExternalLink } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useAdminDocuments } from '../../../api/documents'
import type { DocumentProposalPreview, Proposal } from '../../../api/proposals'
import { DocumentIcon } from '../../../components/documents/DocumentIcon'
import { formatSize } from '../../../lib/format'
import { useCan } from '../../../lib/permissions'
import { VisibilityBadge } from '../VisibilityControl'

/** The document an agent asks to show to everyone or to delete, with the very file to look at first. */
export function DocumentProposal({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const may = useCan('documents.manage')
  const v = p.preview as DocumentProposalPreview | null
  if (!v) return null
  const publish = p.kind === 'document.publish'
  return (
    <Stack gap="sm">
      <Group gap="sm" wrap="nowrap">
        <DocumentIcon kind={v.kind} />
        <Stack gap={0} style={{ minWidth: 0 }}>
          {may ? <Anchor component={Link} to="/admin/documents" fw={500}>{v.title}</Anchor> : <Text fw={500}>{v.title}</Text>}
          <Text size="xs" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{[v.fileName ?? v.url, v.size ? formatSize(v.size) : ''].filter(Boolean).join(' · ')}</Text>
        </Stack>
      </Group>
      {publish && !v.replaces && (
        <Group gap="xs">
          <VisibilityBadge value={v.from} />
          <IconArrowRight size={16} aria-hidden />
          <VisibilityBadge value="public" />
        </Group>
      )}
      {publish ? (
        <Alert color="yellow" icon={<IconAlertTriangle size={18} />}>{t(v.replaces ? 'admin.proposals.document.replace' : 'admin.proposals.document.publish')}</Alert>
      ) : <Text size="sm">{t('admin.proposals.document.delete')}</Text>}
      {may && <OpenFile v={v} />}
    </Stack>
  )
}

function OpenFile({ v }: { v: DocumentProposalPreview }) {
  const { t } = useTranslation()
  const open = useAdminDocuments().data?.documents.find((d) => d.id === v.documentId)?.editions.find((e) => e.id === v.editionId)?.open
  if (!open) return null
  return (
    <Group>
      <Button size="xs" variant="light" component="a" href={open} target="_blank" rel="noopener noreferrer" leftSection={<IconExternalLink size={14} />}>{t('admin.proposals.document.open')}</Button>
    </Group>
  )
}
