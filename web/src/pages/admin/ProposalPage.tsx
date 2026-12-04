import { Alert, Anchor, Button, Card, Group, Loader, Stack, Text, Textarea, Title } from '@mantine/core'
import { IconArrowRight, IconRobot } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useApplyProposal, useProposal, useRejectProposal, type DataProposalPreview, type Proposal } from '../../api/proposals'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ProposalStatusBadge } from './ProposalStatusBadge'
import { VisibilityBadge } from './VisibilityControl'

/** What a data proposal would do, in plain words. */
function DataPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as DataProposalPreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Group gap="xs">
        <Text size="sm" c="dimmed">{t('admin.proposals.item')}</Text>
        <Anchor component={Link} to={`/admin/data/${v.key}`} size="sm" ff="monospace">{v.key}</Anchor>
        {v.description && <Text size="sm">— {v.description}</Text>}
      </Group>
      {p.kind === 'data.visibility' && v.from && v.to && (
        <>
          <Group gap="xs">
            <VisibilityBadge value={v.from} />
            <IconArrowRight size={16} aria-hidden />
            <VisibilityBadge value={v.to} />
          </Group>
          <Text size="sm">{t(`admin.proposals.who.${v.to}`)}</Text>
        </>
      )}
      {p.kind === 'data.delete' && (
        <Text size="sm">{v.kind === 'table' ? t('admin.proposals.deleteTable', { count: v.rows }) : t('admin.proposals.deleteValue')}</Text>
      )}
    </Stack>
  )
}

function Decide({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const apply = useApplyProposal(p.id)
  const reject = useRejectProposal(p.id)
  const [comment, setComment] = useState('')
  const err = apply.error ?? reject.error
  const changed = apply.error?.code === 'proposal_changed'
  return (
    <Stack gap="sm">
      {changed ? (
        <Alert color="yellow">{t('admin.proposals.changed')}</Alert>
      ) : err ? (
        <Alert color="red">{errorText(t, err)}</Alert>
      ) : null}
      <Textarea label={t('admin.proposals.comment')} description={t('admin.proposals.commentHint')} maxLength={500} autosize minRows={2}
        value={comment} onChange={(e) => setComment(e.currentTarget.value)} />
      <Group>
        <Button loading={apply.isPending} disabled={reject.isPending} onClick={() => { apply.reset(); apply.mutate(p.previewHash) }}>
          {t('admin.proposals.apply')}
        </Button>
        <Button variant="default" color="red" loading={reject.isPending} disabled={apply.isPending} onClick={() => reject.mutate(comment)}>
          {t('admin.proposals.reject')}
        </Button>
      </Group>
    </Stack>
  )
}

/** One proposal: what it would do (checked against the current state), and apply or reject. */
export function ProposalPage() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const q = useProposal(id)
  if (q.isPending) return <Loader size="sm" />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const p = q.data
  const failed = p.status === 'failed' ? (p.result as { error?: string } | null)?.error : undefined
  return (
    <Stack>
      <Anchor component={Link} to="/admin/proposals" size="sm">← {t('admin.proposals.title')}</Anchor>
      <PageHeader icon={IconRobot} title={p.summary} actions={<ProposalStatusBadge status={p.status} />} />
      <Card>
        <Stack gap="sm">
          <Text size="sm">
            {t('admin.proposals.by', { agent: p.agent, name: p.user?.name ?? '—', date: formatDateTime(p.createdAt, i18n.language) })}
          </Text>
          {p.note && (
            <Alert variant="light" color="blue" title={t('admin.proposals.note')}>{p.note}</Alert>
          )}
          {p.kind.startsWith('data.') && <DataPreview p={p} />}
        </Stack>
      </Card>
      {p.status === 'pending' ? (
        <Card>
          <Stack gap="sm">
            <Title order={3} size="h5">{t('admin.proposals.decide')}</Title>
            <Text size="sm" c="dimmed">{t('admin.proposals.decideHint')}</Text>
            <Decide p={p} />
          </Stack>
        </Card>
      ) : (
        <Card>
          <Stack gap={4}>
            {p.decidedAt && (
              <Text size="sm">
                {p.decidedBy
                  ? t('admin.proposals.decidedBy', { name: p.decidedBy.name, date: formatDateTime(p.decidedAt, i18n.language) })
                  : t('admin.proposals.decidedAt', { date: formatDateTime(p.decidedAt, i18n.language) })}
              </Text>
            )}
            {p.comment && <Text size="sm">{t('admin.proposals.commentWas', { comment: p.comment })}</Text>}
            {failed && <Text size="sm" c="orange">{t('admin.proposals.failed', { reason: t(`admin.proposals.reason.${failed}`, { defaultValue: failed }) })}</Text>}
          </Stack>
        </Card>
      )}
    </Stack>
  )
}
