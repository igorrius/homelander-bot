import { Alert, Anchor, Badge, Button, CloseButton, Group, Highlight, Loader, SegmentedControl, Stack, Table, Text, TextInput } from '@mantine/core'
import { IconDatabase, IconPlus, IconPuzzle, IconSearch } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useDataItems } from '../../api/data'
import { isCoreOwner, useModuleName, useModuleNames } from '../../api/modules'
import { visibilities, type DataItem, type Visibility } from '../../api/types'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { matchDataItem, searchWords } from '../../lib/dataSearch'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { DataCreateModal } from './DataCreateModal'
import { VisibilityBadge } from './VisibilityControl'

/** "Module: News feed", and "module off" while that module is turned off. */
function OwnerBadges({ item }: { item: DataItem }) {
  const { t } = useTranslation()
  const name = useModuleName(item.owner ?? '', item.ownerName)
  if (!item.owner) return null
  return (
    <Group gap={4} mt={4}>
      <Badge size="sm" variant="light" color="grape" leftSection={<IconPuzzle size={12} />}>
        {t(isCoreOwner(item.owner) ? 'admin.data.ownerCore' : 'admin.data.owner', { name })}
      </Badge>
      {item.ownerEnabled === false && (
        <Badge size="sm" variant="outline" color="gray">
          {t('admin.data.ownerOff')}
        </Badge>
      )}
    </Group>
  )
}

/** The data space: values and tables the site and, later, modules use. */
export function DataPage() {
  const { t, i18n } = useTranslation()
  const items = useDataItems()
  const [creating, setCreating] = useState(false)
  const nameOf = useModuleNames()
  // The search and the filter live in the address, so opening an item and coming back keeps them.
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const access = params.get('access')
  const filter = visibilities.find((v) => v === access) ?? 'all'
  const set = (k: string, v: string) =>
    setParams((prev) => {
      const next = new URLSearchParams(prev)
      if (v) next.set(k, v)
      else next.delete(k)
      return next
    }, { replace: true })
  const words = searchWords(q)
  const shown = (items.data ?? []).flatMap((it) => {
    if (filter !== 'all' && it.visibility !== filter) return []
    const match = matchDataItem(it, it.owner ? nameOf(it.owner, it.ownerName) : '', words)
    return match ? [{ it, columns: match.columns }] : []
  })
  const back = { list: params.size > 0 ? `?${params}` : '' }
  return (
    <Stack>
      <PageHeader icon={IconDatabase} title={t('admin.data.title')} description={t('admin.data.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setCreating(true)}>{t('admin.data.add')}</Button>} />
      {items.isPending ? (
        <Loader />
      ) : items.isError ? (
        <Alert color="red">{errorText(t, items.error)}</Alert>
      ) : items.data.length === 0 ? (
        <Text c="dimmed">{t('admin.data.empty')}</Text>
      ) : (
        <>
        <Group gap="sm">
        <TextInput leftSection={<IconSearch size={16} />} placeholder={t('admin.data.search')} aria-label={t('admin.data.search')} value={q}
          maw={{ sm: 420 }} miw={260} style={{ flex: 1 }} onChange={(e) => set('q', e.currentTarget.value)}
          rightSection={q ? <CloseButton size="sm" aria-label={t('common.clear')} onClick={() => set('q', '')} /> : undefined} />
        <SegmentedControl aria-label={t('admin.data.filterLabel')} size="sm" value={filter}
          onChange={(v) => set('access', v === 'all' ? '' : (v as Visibility))}
          data={[{ value: 'all', label: t('admin.data.filterAll') }, ...visibilities.map((v) => ({ value: v, label: t(`admin.data.visibility.${v}`) }))]} />
        </Group>
        {shown.length === 0 ? (
          <EmptyState icon={IconSearch} title={t('admin.data.noMatch')} hint={t('admin.data.noMatchHint')}
            action={<Button variant="light" onClick={() => setParams({}, { replace: true })}>{t('admin.data.showAll')}</Button>} />
        ) : (
        <Table.ScrollContainer minWidth={640}>
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.data.key')}</Table.Th>
              <Table.Th>{t('admin.data.kindLabel')}</Table.Th>
              <Table.Th>{t('admin.data.access')}</Table.Th>
              <Table.Th>{t('admin.data.rows')}</Table.Th>
              <Table.Th>{t('admin.data.updated')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {shown.map(({ it, columns }) => (
              <Table.Tr key={it.key}>
                <Table.Td>
                  <Anchor component={Link} to={`/admin/data/${it.key}`} state={back} ff="monospace">
                    <Highlight component="span" inherit highlight={words}>{it.key}</Highlight>
                  </Anchor>
                  {it.description && <Highlight size="xs" c="dimmed" highlight={words}>{it.description}</Highlight>}
                  {columns.length > 0 && (
                    <Highlight size="xs" highlight={words}>{t('admin.data.inColumns', { names: columns.join(', ') })}</Highlight>
                  )}
                  <OwnerBadges item={it} />
                </Table.Td>
                <Table.Td>
                  {t(`admin.data.kind.${it.kind}`)}
                  {it.valueType && <Text size="xs" c="dimmed">{t(`admin.data.type.${it.valueType}`)}</Text>}
                </Table.Td>
                <Table.Td>
                  <VisibilityBadge value={it.visibility} />
                </Table.Td>
                <Table.Td>{it.kind === 'table' ? it.rowCount : ''}</Table.Td>
                <Table.Td>
                  <Text size="sm">{formatDateTime(it.updatedAt, i18n.language)}</Text>
                  {it.updatedBy && <Text size="xs" c="dimmed">{it.updatedBy.name}</Text>}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
        </Table.ScrollContainer>
        )}
        </>
      )}
      <DataCreateModal opened={creating} onClose={() => setCreating(false)} />
    </Stack>
  )
}
