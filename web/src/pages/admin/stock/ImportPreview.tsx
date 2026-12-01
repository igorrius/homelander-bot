import { Alert, Badge, Button, Card, Chip, Group, Pagination, Stack, Table, Text } from '@mantine/core'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { ImportLine, ImportOutcome, ImportResult } from '../../../api/stock'
import type { Premise } from '../../../api/types'
import { formatArea } from '../../../lib/area'

const pageSize = 20

const outcomeColor: Record<ImportOutcome, string> = { create: 'teal', update: 'blue', unchanged: 'gray', error: 'red' }
const outcomes: ImportOutcome[] = ['create', 'update', 'unchanged', 'error']

/** A field's value as people read it. */
function show(t: TFunction, lang: string, field: string, p: Premise | null): string {
  if (!p) return '—'
  switch (field) {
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

/** What one line does, in words. */
function lineResult(t: TFunction, lang: string, l: ImportLine): string {
  const field = (f: string) => t(`admin.import.fields.${f}`, { defaultValue: f })
  switch (l.outcome) {
    case 'error':
      return Object.entries(l.errors)
        .map(([f, code]) => t('admin.import.problem', { field: field(f), reason: t(`validation.${code}`, { defaultValue: t('validation.invalid') }) }))
        .join('; ')
    case 'unchanged':
      return t('admin.import.noChange')
    case 'create': {
      const fields = ['type', 'floor', 'areaTotal', 'areaLiving', 'rooms'].filter((f) => show(t, lang, f, l.after) !== '—')
      return t('admin.import.newPremise', { list: fields.map((f) => `${field(f)} ${show(t, lang, f, l.after)}`).join(', ') })
    }
    case 'update':
      return l.changed.map((f) => t('admin.import.change', { field: field(f), from: show(t, lang, f, l.before), to: show(t, lang, f, l.after) })).join('; ')
  }
}

/** The dry run of an import: counts, a filter by result and the lines, 20 a page; Apply writes the valid lines. */
export function ImportPreview({ result, busy, onApply, onCancel }: { result: ImportResult; busy: boolean; onApply(): void; onCancel(): void }) {
  const { t, i18n } = useTranslation()
  const [filter, setFilter] = useState<'all' | ImportOutcome>('all')
  const [page, setPage] = useState(1)
  const counts: Record<ImportOutcome, number> = { create: result.created, update: result.updated, unchanged: result.unchanged, error: result.skipped }
  const lines = filter === 'all' ? result.lines : result.lines.filter((l) => l.outcome === filter)
  const pages = Math.max(1, Math.ceil(lines.length / pageSize))
  const shown = lines.slice((page - 1) * pageSize, page * pageSize)
  const writes = result.created + result.updated
  return (
    <Stack data-testid="import-preview">
      <Chip.Group multiple={false} value={filter} onChange={(v) => { setFilter(v as typeof filter); setPage(1) }}>
        <Group gap="xs">
          <Chip value="all" size="sm">{`${t('admin.import.all')} · ${result.lines.length}`}</Chip>
          {outcomes.map((o) => (
            <Chip key={o} value={o} size="sm" color={outcomeColor[o]}>{`${t(`admin.import.${o}`)} · ${counts[o]}`}</Chip>
          ))}
        </Group>
      </Chip.Group>
      <Card p={0}>
        <Table.ScrollContainer minWidth={600}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th w={64}>{t('admin.import.line')}</Table.Th>
                <Table.Th>{t('admin.import.house_')}</Table.Th>
                <Table.Th>{t('admin.import.number')}</Table.Th>
                <Table.Th>{t('admin.import.result')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {shown.map((l) => (
                <Table.Tr key={l.line} data-testid="import-line">
                  <Table.Td>{l.line}</Table.Td>
                  <Table.Td>{l.houseName || (l.errors.house ? '—' : t('premise.common'))}</Table.Td>
                  <Table.Td>{l.number || '—'}</Table.Td>
                  <Table.Td>
                    <Group gap="xs" wrap="nowrap" align="flex-start">
                      <Badge variant="light" color={outcomeColor[l.outcome]} style={{ flexShrink: 0 }}>{t(`admin.import.${l.outcome}`)}</Badge>
                      <Text size="sm">{lineResult(t, i18n.language, l)}</Text>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
      {pages > 1 && <Pagination total={pages} value={page} onChange={setPage} />}
      {result.skipped > 0 && <Alert color="yellow" p="xs">{t('admin.import.skipHint', { count: result.skipped })}</Alert>}
      <Text size="sm" c="dimmed">{writes > 0 ? t('admin.import.applyHint') : t('admin.import.nothing')}</Text>
      <Group gap="sm">
        <Button onClick={onApply} loading={busy} disabled={writes === 0}>{t('admin.import.apply')}</Button>
        <Button variant="default" onClick={onCancel}>{t('admin.import.another')}</Button>
      </Group>
    </Stack>
  )
}
