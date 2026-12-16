import { Alert, Badge, Button, Card, Group, Loader, SegmentedControl, Stack, Text, Title } from '@mantine/core'
import { IconPlus, IconTool } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams } from 'react-router'
import { useMyRequests, useRequestCatalog, type RequestItem } from '../../api/requests'
import { BackLink } from '../../components/BackLink'
import { EmptyState } from '../../components/EmptyState'
import { RequestDetail } from '../../components/requests/RequestDetail'
import { RequestForm } from '../../components/requests/RequestForm'
import { CategoryIcon, StateBadge } from '../../components/requests/parts'
import { placeText, processOf } from '../../lib/requests'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'

function RequestCard({ r }: { r: RequestItem }) {
  const { t, i18n } = useTranslation()
  const catalog = useRequestCatalog()
  const cat = catalog.data?.categories.find((c) => c.id === r.categoryId)
  return (
    <Card withBorder component={Link} to={`/my/requests/${r.id}`} data-testid={`my-request-${r.id}`} style={{ textDecoration: 'none', color: 'inherit' }}>
      <Group gap="sm" wrap="nowrap" align="flex-start">
        <CategoryIcon icon={cat?.icon ?? 'other'} size={22} />
        <Stack gap={4} style={{ minWidth: 0 }}>
          <Text fw={600} lineClamp={2}>{r.title}</Text>
          <Group gap={6}>
            <StateBadge p={processOf(catalog.data, r)} state={r.state} isPublic />
            {!r.own && <Badge size="sm" variant="default">{t('requests.my.neighbours')}</Badge>}
          </Group>
          <Text size="sm" c="dimmed">№{r.number} · {cat?.name} · {formatDateTime(r.createdAt, i18n.language)}</Text>
          <Text size="sm">{placeText(t, r.place)}</Text>
        </Stack>
      </Group>
    </Card>
  )
}

/** The resident's requests: theirs, their premises', and their shared places' (which they may follow). */
export function MyRequestsPage() {
  const { t } = useTranslation()
  const [open, setOpen] = useState<'open' | 'closed'>('open')
  const list = useMyRequests({ open: open === 'open', limit: 100 })
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconTool size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
          <Title order={1} size="h2">{t('requests.my.title')}</Title>
        </Group>
        <Button component={Link} to="/my/requests/new" leftSection={<IconPlus size={16} />} data-testid="new-request">{t('requests.my.new')}</Button>
      </Group>
      <Text c="dimmed">{t('requests.my.intro')}</Text>
      <SegmentedControl value={open} onChange={(v) => setOpen(v as typeof open)} w="fit-content"
        data={[{ value: 'open', label: t('requests.board.open') }, { value: 'closed', label: t('requests.board.closed') }]} />
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data && list.data.items.length === 0 && <EmptyState icon={IconTool} title={t(open === 'open' ? 'requests.my.empty' : 'requests.my.emptyClosed')} />}
      {list.data && list.data.items.length > 0 && <Stack gap="sm">{list.data.items.map((r) => <RequestCard key={r.id} r={r} />)}</Stack>}
    </Stack>
  )
}

/** A new request from the cabinet. */
export function MyRequestNewPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const catalog = useRequestCatalog()
  return (
    <Stack gap="lg">
      <BackLink to="/my/requests">{t('requests.my.title')}</BackLink>
      <Title order={1} size="h2">{t('requests.my.new')}</Title>
      {catalog.isPending && <Loader />}
      {catalog.isError && <Alert color="red">{errorText(t, catalog.error)}</Alert>}
      {catalog.data && (catalog.data.places.length === 0 ? <Alert color="yellow">{t('requests.my.noPlaces')}</Alert>
        : catalog.data.categories.length === 0 ? <Alert color="yellow">{t('requests.my.noCategories')}</Alert>
          : <RequestForm catalog={catalog.data} staff={false} onDone={(r) => void navigate(`/my/requests/${r.id}`, { replace: true })} />)}
    </Stack>
  )
}

/** One request in the cabinet: its public part. */
export function MyRequestPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  return (
    <Stack gap="lg">
      <BackLink to="/my/requests">{t('requests.my.title')}</BackLink>
      <RequestDetail key={id} id={id} />
    </Stack>
  )
}
