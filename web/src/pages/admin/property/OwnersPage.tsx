import { Alert, Anchor, Badge, Card, Group, Loader, Pagination, Stack, Text, TextInput } from '@mantine/core'
import { useDebouncedValue, useMediaQuery } from '@mantine/hooks'
import { IconBuildingStore, IconSearch, IconUser, IconUsers } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useOwners } from '../../../api/property'
import { EmptyState } from '../../../components/EmptyState'
import { errorText } from '../../../lib/errors'
import { ModuleGate } from '../ModuleOff'
import { PropertyHeader } from './PropertyHeader'

const pageSize = 20

function Owners() {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const page = Number(params.get('page') ?? '1') || 1
  const [debounced] = useDebouncedValue(q, 250)
  const owners = useOwners(debounced, page, pageSize)
  const set = (k: string, v: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (v) next.set(k, v)
      else next.delete(k)
      if (k !== 'page') next.delete('page')
      return next
    }, { replace: true })
  const total = owners.data?.total ?? 0
  return (
    <Stack>
      <PropertyHeader view="owners" />
      <TextInput placeholder={t('admin.property.search')} aria-label={t('admin.property.search')} leftSection={<IconSearch size={16} />}
        value={q} onChange={(e) => set('q', e.currentTarget.value)} maw={420} />
      {owners.isPending ? (
        <Loader />
      ) : owners.isError ? (
        <Alert color="red">{errorText(t, owners.error)}</Alert>
      ) : owners.data.items.length === 0 ? (
        <EmptyState icon={IconUsers} title={t('admin.property.noResults')} />
      ) : (
        <Stack gap="xs" data-testid="owners-list">
          {owners.data.items.map((o) => (
            <Card key={o.id} withBorder p="sm">
              <Group justify="space-between" gap="xs" wrap="nowrap">
                <Group gap="sm" wrap="nowrap" miw={0}>
                  {o.kind === 'organisation' ? <IconBuildingStore size={20} style={{ flexShrink: 0 }} /> : <IconUser size={20} style={{ flexShrink: 0 }} />}
                  <Stack gap={0} miw={0}>
                    <Anchor component={Link} to={`/admin/property/owners/${o.id}`} fw={500} truncate="end">{o.name}</Anchor>
                    <Text size="xs" c="dimmed" truncate="end">{o.userName ? `${t('admin.property.user')}: ${o.userName}` : t('admin.property.noUser')}</Text>
                  </Stack>
                </Group>
                <Badge variant="light" color="gray" style={{ flexShrink: 0 }}>{t('admin.property.premisesCount', { count: o.premises })}</Badge>
              </Group>
            </Card>
          ))}
          {total > pageSize && (
            <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={(p) => set('page', String(p))}
              size={phone ? 'sm' : 'md'} siblings={phone ? 0 : 1} />
          )}
        </Stack>
      )}
    </Stack>
  )
}

/** Every owner party, searchable by name or notes, 20 a page. */
export function OwnersPage() {
  return (
    <ModuleGate code="property">
      <Owners />
    </ModuleGate>
  )
}
