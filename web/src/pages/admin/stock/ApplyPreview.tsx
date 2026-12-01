import { Accordion, Alert, Badge, Button, Group, Modal, Pagination, Stack, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { ApplyPlan } from '../../../api/stock'
import type { Premise } from '../../../api/types'
import { useApiErrors } from '../../../lib/errors'
import { premiseEntrance, premiseLabel } from '../../../lib/premises'

const pageSize = 20

/** One list of the preview, 20 lines a page. */
function Paged({ lines }: { lines: string[] }) {
  const [page, setPage] = useState(1)
  const pages = Math.ceil(lines.length / pageSize)
  return (
    <Stack gap="xs">
      <Stack gap={2}>
        {lines.slice((page - 1) * pageSize, page * pageSize).map((x, i) => (
          <Text key={i} size="sm">{x}</Text>
        ))}
      </Stack>
      {pages > 1 && <Pagination size="sm" total={pages} value={page} onChange={setPage} />}
    </Stack>
  )
}

/** What applying the rules changes: created, updated, removed and kept premises; Apply confirms. */
export function ApplyPreview({ plan, busy, error, onClose, onApply }: {
  plan: ApplyPlan | null
  busy: boolean
  error: unknown
  onClose(): void
  onApply(): void
}) {
  const { t } = useTranslation()
  const { message } = useApiErrors(error)
  if (!plan) return <Modal opened={false} onClose={onClose} />
  const where = (p: Premise) => [premiseLabel(t, p), premiseEntrance(t, p), p.floor !== null ? t('admin.stock.floorLabel', { n: p.floor }) : '']
    .filter(Boolean).join(' · ')
  const change = (c: ApplyPlan['update'][number]) => {
    const parts: string[] = []
    if (c.before.floor !== c.after.floor) parts.push(t('admin.stock.floorChange', { from: c.before.floor ?? '—', to: c.after.floor ?? '—' }))
    if ((c.before.entranceNumber ?? null) !== (c.after.entranceNumber ?? null)) {
      parts.push(t('admin.stock.entranceChange', { from: c.before.entranceNumber ?? '—', to: c.after.entranceNumber ?? '—' }))
    }
    if (c.before.type !== c.after.type) parts.push(t('admin.stock.typeChange', { from: t(`premise.type.${c.before.type}`), to: t(`premise.type.${c.after.type}`) }))
    if (parts.length === 0) parts.push(t('admin.stock.becomesRule'))
    return `${premiseLabel(t, c.before)}: ${parts.join(', ')}`
  }
  const sections = [
    { key: 'create', color: 'green', lines: plan.create.map(where) },
    { key: 'update', color: 'blue', lines: plan.update.map(change) },
    { key: 'remove', color: 'red', lines: plan.remove.map(where) },
    { key: 'kept', color: 'gray', lines: plan.kept.map((k) => `${where(k.premise)} — ${t(k.reason === 'manual' ? 'admin.stock.keptManual' : 'admin.stock.keptInUse')}`) },
  ]
  const newEntrances = plan.newEntrances ?? []
  const changes = plan.create.length + plan.update.length + plan.remove.length + newEntrances.length
  return (
    <Modal opened onClose={onClose} title={t('admin.stock.previewTitle')} size="lg" centered>
      <Stack>
        {changes === 0 && <Text>{t('admin.stock.nothing')}</Text>}
        {newEntrances.length > 0 && <Text size="sm">{t('admin.stock.newEntrances', { list: newEntrances.join(', ') })}</Text>}
        <Accordion variant="separated" multiple defaultValue={[]}>
          {sections.map((s) => (
            <Accordion.Item key={s.key} value={s.key}>
              <Accordion.Control disabled={s.lines.length === 0} data-testid={`preview-${s.key}`}>
                <Group gap="xs">
                  <Badge color={s.color} variant="light">{s.lines.length}</Badge>
                  <Text size="sm">{t(`admin.stock.${s.key}`)}</Text>
                </Group>
              </Accordion.Control>
              <Accordion.Panel>
                <Paged lines={s.lines} />
              </Accordion.Panel>
            </Accordion.Item>
          ))}
        </Accordion>
        {message && <Alert color="red">{message}</Alert>}
        <Text size="xs" c="dimmed">{t('admin.stock.applyHint')}</Text>
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={onApply} loading={busy} disabled={changes === 0}>{t('admin.stock.apply')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}
