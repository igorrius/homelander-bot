import { Badge, Button, Card, Chip, Group, Pagination, Stack, Table, Text } from '@mantine/core'
import { IconDownload } from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { entranceLabel, premiseEntrance } from '../../../lib/premises'
import type { ImportLine, ImportOutcome, ImportResult } from '../../../api/stock'
import type { Premise } from '../../../api/types'
import { formatArea } from '../../../lib/area'

const pageSize = 10

const outcomeColor: Record<ImportOutcome, string> = { create: 'teal', update: 'blue', unchanged: 'gray', error: 'red' }
const outcomes: ImportOutcome[] = ['create', 'update', 'unchanged', 'error']

/** A field's value as people read it. */
function show(t: TFunction, lang: string, field: string, p: Premise | null): string {
  if (!p) return '—'
  switch (field) {
    case 'entrance':
      return premiseEntrance(t, p) || '—'
    case 'floor':
      return p.floor == null ? '—' : String(p.floor)
    case 'type':
      return t(`premise.type.${p.type}`)
    case 'areaTotal':
      return formatArea(p.areaTotal, lang)
    case 'areaLiving':
      return formatArea(p.areaLiving, lang)
    case 'rooms':
      return p.rooms == null ? '—' : String(p.rooms)
    case 'notes':
      return p.notes || '—'
  }
  return '—'
}

/** What one line does, in words: one part per change or problem. */
function lineResult(t: TFunction, lang: string, l: ImportLine): string[] {
  const field = (f: string) => t(`admin.import.fields.${f}`, { defaultValue: f })
  switch (l.outcome) {
    case 'error':
      return Object.entries(l.errors)
        .map(([f, code]) => t('admin.import.problem', { field: field(f), reason: t(`validation.${code}`, { defaultValue: t('validation.invalid') }) }))
    case 'unchanged':
      return [t('admin.import.noChange')]
    case 'create': {
      const fields = ['type', 'entrance', 'floor', 'areaTotal', 'areaLiving', 'rooms'].filter((f) => show(t, lang, f, l.after) !== '—')
      return [t('admin.import.newPremise', { list: fields.map((f) => `${field(f)} ${show(t, lang, f, l.after)}`).join(', ') })]
    }
    case 'update':
      return l.changed.map((f) => t('admin.import.change', { field: field(f), from: show(t, lang, f, l.before), to: show(t, lang, f, l.after) }))
  }
}

/**
 * The dry run of an import: counts, a filter by result and the lines, 10 a page; Apply writes the
 * valid lines. After Apply (`applied`) it shows only the skipped lines with their reasons.
 */
export function ImportPreview({ result, busy = false, applied = false, onApply, onCancel, onDownloadSkipped }: {
  result: ImportResult
  busy?: boolean
  applied?: boolean
  onApply?(): void
  onCancel(): void
  /** Saves the lines with errors as a CSV file to fix and upload again. */
  onDownloadSkipped(): void
}) {
  const { t, i18n } = useTranslation()
  const [filter, setFilter] = useState<'all' | ImportOutcome>(applied ? 'error' : 'all')
  const [page, setPage] = useState(1)
  const counts: Record<ImportOutcome, number> = { create: result.created, update: result.updated, unchanged: result.unchanged, error: result.skipped }
  const lines = filter === 'all' ? result.lines : result.lines.filter((l) => l.outcome === filter)
  const pages = Math.max(1, Math.ceil(lines.length / pageSize))
  const shown = lines.slice((page - 1) * pageSize, page * pageSize)
  const writes = result.created + result.updated
  return (
    <Stack data-testid={applied ? 'import-skipped' : 'import-preview'}>
      {!applied && (
        <Chip.Group multiple={false} value={filter} onChange={(v) => { setFilter(v as typeof filter); setPage(1) }}>
          <Group gap="xs">
            <Chip value="all" size="sm">{`${t('admin.import.all')} · ${result.lines.length}`}</Chip>
            {outcomes.map((o) => (
              <Chip key={o} value={o} size="sm" color={outcomeColor[o]}>{`${t(`admin.import.${o}`)} · ${counts[o]}`}</Chip>
            ))}
          </Group>
        </Chip.Group>
      )}
      <Group gap="sm" justify="space-between" align="center">
        <Stack gap={2} align="flex-start">
          {result.skipped > 0 && (
            <Text size="sm" c="orange.8">
              {t(applied ? 'admin.import.skippedAfter' : 'admin.import.skipHint', { count: result.skipped })}
            </Text>
          )}
          {!applied && <Text size="sm" c="dimmed">{writes > 0 ? t('admin.import.applyHint') : t('admin.import.nothing')}</Text>}
          {(result.newEntrances ?? []).length > 0 && (
            <Text size="sm" data-testid="import-new-entrances">
              {t(applied || !result.dryRun ? 'admin.import.newEntrancesAfter' : 'admin.import.newEntrances', {
                list: (result.newEntrances ?? []).map((e) => `${e.houseName} · ${entranceLabel(t, { number: e.number, name: '' }, true)}`).join(', '),
              })}
            </Text>
          )}
          {result.skipped > 0 && (
            <Button variant="subtle" size="compact-sm" px={0} leftSection={<IconDownload size={14} />} onClick={onDownloadSkipped}>
              {t('admin.import.downloadSkipped')}
            </Button>
          )}
        </Stack>
        <Group gap="sm">
          {!applied && <Button onClick={onApply} loading={busy} disabled={writes === 0}>{t('admin.import.apply')}</Button>}
          <Button variant="default" onClick={onCancel}>{t('admin.import.another')}</Button>
        </Group>
      </Group>
      <Card p={0}>
        <Table striped verticalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              <Table.Th w={64}>{t('admin.import.line')}</Table.Th>
              <Table.Th>{t(applied ? 'admin.import.why' : 'admin.import.result')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {shown.map((l) => (
              <Table.Tr key={l.line} data-testid="import-line">
                <Table.Td valign="top">{l.line}</Table.Td>
                <Table.Td>
                  <Group gap="xs" wrap="wrap">
                    <Badge variant="light" color={outcomeColor[l.outcome]}>{t(`admin.import.${l.outcome}`)}</Badge>
                    <Text size="sm" fw={600}>
                      {`${l.houseName || (l.errors.house ? '—' : t('premise.common'))} · ${l.number || '—'}`}
                    </Text>
                  </Group>
                  <Text size="sm" c={l.outcome === 'error' ? 'red' : 'dimmed'} mt={4} style={{ overflowWrap: 'anywhere' }}>
                    {lineResult(t, i18n.language, l).join('; ')}
                  </Text>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Card>
      {pages > 1 && <Pagination total={pages} value={page} onChange={setPage} size="sm" siblings={0} />}
    </Stack>
  )
}
