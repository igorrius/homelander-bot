import { Alert, Anchor, Badge, Button, Card, Group, Loader, Select, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { IconDownload, IconFileZip, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useHouses } from '../../../api/admin'
import { ApiError } from '../../../api/client'
import { formatDay, today } from '../../../api/property'
import {
  exportDownloadUrl, preparedExportUrl, useDeleteExport, useExportEstimate, usePreparedExports, useStartExport,
  type ExportQuery, type RegisterExport,
} from '../../../api/propertyExport'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { DayInput } from '../../../components/DayInput'
import { EmptyState } from '../../../components/EmptyState'
import { errorText, useApiErrors } from '../../../lib/errors'
import { formatDateTime, formatSize } from '../../../lib/format'
import { orderedHouses } from '../../../lib/premises'
import { ModuleGate } from '../ModuleOff'
import { PropertyHeader } from './PropertyHeader'

const docs = 'https://igorrius.github.io/homelander-bot/'

const statusColor = { building: 'blue', ready: 'green', failed: 'red' } as const

/** One prepared export: what it covers, its state, and download / delete. */
function Prepared({ e }: { e: RegisterExport }) {
  const { t, i18n } = useTranslation()
  const del = useDeleteExport()
  const scope = e.scope === 'all' ? t('admin.property.export.all') : e.scope === 'common' ? t('premise.common') : e.houseName
  const meta = [
    e.createdBy ? t('admin.property.export.by', { name: e.createdBy.name }) : '',
    formatDateTime(e.createdAt, i18n.language),
    e.status === 'ready' ? formatSize(e.size) : '',
    e.status === 'ready' ? t('admin.property.export.until', { at: formatDateTime(e.expiresAt, i18n.language) }) : '',
  ].filter(Boolean).join(' · ')
  return (
    <Card withBorder p="sm" data-testid="prepared-export">
      <Group justify="space-between" gap="xs" wrap="wrap">
        <Stack gap={2} miw={0} style={{ flex: '1 1 16rem' }}>
          <Group gap="xs" miw={0}>
            <Text fw={500} style={{ overflowWrap: 'anywhere' }}>{t('admin.property.export.title', { scope, date: formatDay(e.date, i18n.language) })}</Text>
            <Badge variant="light" color={statusColor[e.status]} style={{ flexShrink: 0 }}>{t(`admin.property.export.status.${e.status}`)}</Badge>
          </Group>
          <Text size="xs" c="dimmed">{meta}</Text>
          {e.status === 'ready' && e.counts.missingFiles > 0 && (
            <Text size="xs" c="orange">{t('admin.property.export.missing', { count: e.counts.missingFiles })}</Text>
          )}
          {e.status === 'failed' && <Text size="xs" c="red">{e.error}</Text>}
        </Stack>
        <Group gap="xs" wrap="nowrap">
          {e.status === 'building' && <Loader size="sm" />}
          {e.status === 'ready' && (
            <Button component="a" href={preparedExportUrl(e.token)} download size="xs" variant="light" leftSection={<IconDownload size={14} />}>
              {t('admin.property.export.download')}
            </Button>
          )}
          {e.status !== 'building' && (
            <ConfirmButton size="xs" variant="subtle" color="red" leftSection={<IconTrash size={14} />} loading={del.isPending}
              title={t('admin.property.export.delete')} message={t('admin.property.export.deleteConfirm')} onConfirm={() => del.mutate(e.token)}>
              {t('admin.property.export.delete')}
            </ConfirmButton>
          )}
        </Group>
      </Group>
    </Card>
  )
}

function Export() {
  const { t, i18n } = useTranslation()
  const houses = useHouses(true)
  const [house, setHouse] = useState<string | null>(null)
  const [date, setDate] = useState(today)
  const lang = i18n.language.startsWith('uk') ? 'uk' : 'en'
  const q: ExportQuery = { house: house === 'common' ? 'common' : house ? Number(house) : undefined, date, lang }
  const estimate = useExportEstimate({ house: q.house, date }, date !== '')
  const prepared = usePreparedExports()
  const start = useStartExport()
  const { message } = useApiErrors(start.error)
  // busy, too_many: said in this page's own words.
  const startReason = start.error instanceof ApiError ? start.error.fields.export : undefined
  const startError = startReason ? t(`admin.property.export.error.${startReason}`, { max: 3 }) : message
  const e = estimate.data
  const building = prepared.data?.items.some((x) => x.status === 'building') ?? false
  return (
    <Stack>
      <PropertyHeader view="export" />
      <Card>
        <Stack gap="sm">
          <Title order={3} size="h4">{t('admin.property.export.heading')}</Title>
          <Text size="sm" c="dimmed">
            {t('admin.property.export.hint')}{' '}
            <Anchor href={`${docs}${lang === 'uk' ? 'uk/' : ''}guide/property#export`} target="_blank" rel="noreferrer" size="sm">
              {t('admin.property.export.more')}
            </Anchor>
          </Text>
          <SimpleGrid cols={{ base: 1, xs: 2 }} maw={520}>
            <Select label={t('admin.property.export.scope')} value={house} onChange={setHouse} clearable placeholder={t('admin.property.export.all')}
              data={[...orderedHouses(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name })), { value: 'common', label: t('premise.common') }]} />
            <DayInput label={t('admin.property.export.date')} value={date} onChange={(v) => setDate(v)} required />
          </SimpleGrid>
          {estimate.isError ? (
            <Alert color="red">{errorText(t, estimate.error)}</Alert>
          ) : !e ? (
            date !== '' && <Loader size="sm" />
          ) : (
            <Stack gap="xs" data-testid="export-estimate">
              <Text size="sm">
                {t('admin.property.export.counts', { premises: e.premises, ownerships: e.ownerships, poas: e.poas, documents: e.documents })}
                {e.deletedDocuments + e.deletedRecords > 0 && ` · ${t('admin.property.export.deleted', { count: e.deletedDocuments + e.deletedRecords })}`}
              </Text>
              <Text size="sm" fw={500}>{t('admin.property.export.size', { size: formatSize(e.size) })}</Text>
              {e.background ? (
                <>
                  <Text size="sm" c="dimmed">{t('admin.property.export.backgroundHint', { limit: formatSize(e.limit) })}</Text>
                  <Group>
                    <Button leftSection={<IconFileZip size={16} />} loading={start.isPending} disabled={building || date === ''}
                      onClick={() => start.mutate(q)}>
                      {t('admin.property.export.prepare')}
                    </Button>
                  </Group>
                </>
              ) : (
                <Group>
                  <Button component="a" href={exportDownloadUrl(q)} download leftSection={<IconDownload size={16} />} disabled={date === ''}
                    data-testid="export-download">
                    {t('admin.property.export.downloadZip')}
                  </Button>
                </Group>
              )}
              {startError && <Alert color="red">{startError}</Alert>}
            </Stack>
          )}
        </Stack>
      </Card>
      <Card>
        <Stack gap="sm">
          <Title order={3} size="h4">{t('admin.property.export.prepared')}</Title>
          <Text size="sm" c="dimmed">{t('admin.property.export.preparedHint')}</Text>
          {prepared.isPending ? (
            <Loader size="sm" />
          ) : prepared.isError ? (
            <Alert color="red">{errorText(t, prepared.error)}</Alert>
          ) : prepared.data.items.length === 0 ? (
            <EmptyState icon={IconFileZip} title={t('admin.property.export.none')} />
          ) : (
            <Stack gap="xs" data-testid="prepared-exports">
              {prepared.data.items.map((x) => <Prepared key={x.token} e={x} />)}
            </Stack>
          )}
        </Stack>
      </Card>
    </Stack>
  )
}

/** The register with its documents as a ZIP for an audit: small ones download at once, large ones are prepared. */
export function ExportPage() {
  return (
    <ModuleGate code="property">
      <Export />
    </ModuleGate>
  )
}
