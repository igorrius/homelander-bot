import { Alert, Anchor, Button, Card, Group, Loader, Stack, Text, Textarea, Title } from '@mantine/core'
import { IconArrowRight, IconRobot } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { useApplyProposal, useProposal, useRejectProposal, type ChatLeavePreview, type DataProposalPreview, type LabelDeletePreview, type Proposal, type StockApplyPreview, type StockDeletePreview } from '../../api/proposals'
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

function Ranges({ label, list, count, color }: { label: string; list: string[]; count: number; color?: string }) {
  if (count === 0) return null
  return (
    <Text size="sm" c={color}>
      <b>{label} ({count}):</b> {list.join(', ')}
    </Text>
  )
}

/** What leaving a chat or deleting a label would do. */
function ChatPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  if (p.kind === 'chat.leave') {
    const v = p.preview as ChatLeavePreview | null
    return (
      <Stack gap="xs">
        {v && <Anchor component={Link} to="/admin/chats" size="sm">{v.title}</Anchor>}
        <Text size="sm">{t('admin.proposals.chatLeave')}</Text>
      </Stack>
    )
  }
  const v = p.preview as LabelDeletePreview | null
  return (
    <Stack gap="xs">
      {v && (
        <>
          <Anchor component={Link} to="/admin/chats/labels" size="sm">{v.name}</Anchor>
          <Text size="sm">{t('admin.proposals.labelUse', { chats: v.chats, topics: v.topics, users: v.users })}</Text>
          {v.usedByApplications && <Text size="sm">{t('admin.proposals.labelApplications')}</Text>}
        </>
      )}
      <Text size="sm">{t('admin.proposals.labelDelete')}</Text>
    </Stack>
  )
}

/** What a housing stock proposal would do. */
function StockPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  if (p.kind === 'stock.apply') {
    const v = p.preview as StockApplyPreview | null
    if (!v) return null
    const entrances = Object.keys(v.byEntrance).map(Number).sort((a, b) => a - b)
    return (
      <Stack gap="xs">
        <Anchor component={Link} to={`/admin/stock/${v.houseId}`} size="sm">{v.house}</Anchor>
        <Ranges label={t('admin.proposals.stock.remove')} list={v.remove} count={v.removeCount} color="red" />
        <Ranges label={t('admin.proposals.stock.create')} list={v.create} count={v.createCount} />
        <Ranges label={t('admin.proposals.stock.update')} list={v.update} count={v.updateCount} />
        <Ranges label={t('admin.proposals.stock.kept')} list={v.kept} count={v.keptCount} />
        {v.newEntrances.length > 0 && <Text size="sm">{t('admin.proposals.stock.newEntrances', { list: v.newEntrances.join(', ') })}</Text>}
        {entrances.some((n) => n > 0) && (
          <Stack gap={2}>
            <Text size="sm" fw={600}>{t('admin.proposals.stock.byEntrance')}</Text>
            {entrances.map((n) => (
              <Text key={n} size="sm">
                {n === 0 ? t('admin.proposals.stock.noEntrance') : t('admin.proposals.stock.entrance', { n })}: {v.byEntrance[String(n)].join(', ')}
              </Text>
            ))}
          </Stack>
        )}
      </Stack>
    )
  }
  const v = p.preview as StockDeletePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      {v.houseId > 0 && <Anchor component={Link} to={`/admin/stock/${v.houseId}`} size="sm">{v.house}</Anchor>}
      <Text size="sm">{p.kind === 'stock.premise_delete' ? t('admin.proposals.stock.premiseGone') : t('admin.proposals.stock.entranceGone')}</Text>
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
          {p.kind.startsWith('stock.') && <StockPreview p={p} />}
          {p.kind === 'module.disable' && <Text size="sm">{t('admin.proposals.moduleOff')}</Text>}
          {(p.kind === 'chat.leave' || p.kind === 'label.delete') && <ChatPreview p={p} />}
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
