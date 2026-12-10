import { Alert, Anchor, Badge, Button, Card, CloseButton, FileInput, Group, Loader, Modal, Pagination, Stack, Table, Tabs, Text, Textarea, TextInput } from '@mantine/core'
import { useDebouncedCallback, useDisclosure } from '@mantine/hooks'
import { IconListCheck, IconFileTypeCsv, IconPlaylistAdd, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import {
  listStates, useDeleteResidentList, useImportResidentList, useResidentList, type ListImportResult, type ListState, type ResidentListQuery,
} from '../../api/residentList'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText, useApiErrors } from '../../lib/errors'
import { fullName } from '../../lib/format'
import { useLocalized } from '../../lib/localized'
import { premisePlace } from '../../lib/premises'

const pageSize = 50

const stateColors: Record<ListState, string> = { waiting: 'gray', review: 'yellow', registered: 'green', rejected: 'red', disabled: 'red' }

/** The result of checking (or adding) a list: the counts, then the lines that are not added and why. */
function ImportSummary({ res }: { res: ListImportResult }) {
  const { t } = useTranslation()
  return (
    <Stack gap="xs" data-testid="list-check">
      <Alert color={res.errors > 0 ? 'yellow' : 'green'}>
        {t(res.dryRun ? 'admin.residentList.check.willAdd' : 'admin.residentList.check.added', { count: res.added })}
        {res.approved > 0 && <> {t(res.dryRun ? 'admin.residentList.check.willApprove' : 'admin.residentList.check.approved', { count: res.approved })}</>}
        {res.errors > 0 && <> {t('admin.residentList.check.errors', { count: res.errors })}</>}
        {res.duplicates > 0 && <> {t('admin.residentList.check.duplicates', { count: res.duplicates })}</>}
        {res.existing > 0 && <> {t('admin.residentList.check.existing', { count: res.existing })}</>}
      </Alert>
      {res.lines.length > 0 && (
        <Table.ScrollContainer minWidth={480} mah={260}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('admin.residentList.check.line')}</Table.Th>
                <Table.Th>{t('admin.residentList.phone')}</Table.Th>
                <Table.Th>{t('admin.residentList.premise')}</Table.Th>
                <Table.Th>{t('admin.residentList.check.why')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {res.lines.map((l) => (
                <Table.Tr key={l.line}>
                  <Table.Td>{l.line}</Table.Td>
                  <Table.Td>{l.phone || '—'}</Table.Td>
                  <Table.Td>{l.premise || '—'}</Table.Td>
                  <Table.Td>
                    {l.outcome === 'error'
                      ? Object.entries(l.errors).map(([f, code]) => t(`admin.residentList.reasons.${f}.${code}`, { defaultValue: t('validation.invalid') })).join('; ')
                      : t(`admin.residentList.check.${l.outcome}`)}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  )
}

/** Adds numbers to the list: pasted cells or a CSV file, checked first, saved on Save. */
function AddListModal({ opened, onClose, onDone }: { opened: boolean; onClose(): void; onDone(res: ListImportResult): void }) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [checked, setChecked] = useState<ListImportResult | null>(null)
  const run = useImportResidentList()
  const { message, fields } = useApiErrors(run.error)
  const source = (): Blob | null => file ?? (text.trim() ? new Blob([text], { type: 'text/csv' }) : null)
  const reset = () => {
    setChecked(null)
    run.reset()
  }
  const close = () => {
    setText('')
    setFile(null)
    reset()
    onClose()
  }
  const check = () => {
    const src = source()
    if (src) run.mutate({ file: src, dryRun: true }, { onSuccess: setChecked })
  }
  const save = () => {
    const src = source()
    if (src)
      run.mutate({ file: src, dryRun: false }, {
        onSuccess: (res) => {
          onDone(res)
          close()
        },
      })
  }
  const fileProblem = fields.file ? t(`admin.residentList.fileErrors.${run.error?.fields?.file}`, { defaultValue: fields.file }) : null
  return (
    <Modal opened={opened} onClose={close} title={t('admin.residentList.add')} size="xl" centered>
      <Stack gap="sm">
        <Text size="sm" c="dimmed">{t('admin.residentList.format')}</Text>
        <Textarea label={t('admin.residentList.paste')} placeholder={t('admin.residentList.pasteHint')} autosize minRows={5} maxRows={12}
          value={text} disabled={!!file} styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)' } }}
          onChange={(e) => {
            setText(e.currentTarget.value)
            reset()
          }} />
        <FileInput label={t('admin.residentList.file')} placeholder={t('admin.import.choose')} accept=".csv,.tsv,.txt,text/csv,text/plain" clearable
          leftSection={<IconFileTypeCsv size={16} />} value={file}
          onChange={(f) => {
            setFile(f)
            reset()
          }} />
        {(fileProblem || message) && <Alert color="red">{fileProblem ?? message}</Alert>}
        {checked && <ImportSummary res={checked} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={close}>{t('common.cancel')}</Button>
          {checked ? (
            <Button onClick={save} loading={run.isPending} disabled={checked.added === 0 && checked.approved === 0}>
              {t('admin.residentList.save')}
            </Button>
          ) : (
            <Button onClick={check} loading={run.isPending} disabled={!file && !text.trim()}>
              {t('admin.residentList.check.run')}
            </Button>
          )}
        </Group>
      </Stack>
    </Modal>
  )
}

/**
 * Applications → Auto-approve by phone: numbers admins know belong to residents, masked. An application whose phone Telegram proved
 * and whose premises the list covers is approved at once.
 */
export function ResidentListPage() {
  const { t } = useTranslation()
  const text = useLocalized()
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState(params.get('q') ?? '')
  const [adding, { open, close }] = useDisclosure(false)
  const [done, setDone] = useState<ListImportResult | null>(null)
  const state = (listStates as string[]).includes(params.get('state') ?? '') ? (params.get('state') as ListState) : undefined
  const pageNo = Math.max(1, Number(params.get('page')) || 1)
  const q: ResidentListQuery = { state, q: params.get('q') || undefined, page: pageNo, pageSize }
  const list = useResidentList(q)
  const del = useDeleteResidentList()

  const setParam = (key: string, value: string | null) => {
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set(key, value)
        else next.delete(key)
        if (key !== 'page') next.set('page', '1')
        return next
      },
      { replace: true },
    )
  }
  const searchLater = useDebouncedCallback((v: string) => {
    if (v.trim() !== (params.get('q') ?? '')) setParam('q', v.trim() || null)
  }, 300)
  const clearSearch = () => {
    searchLater.cancel()
    setSearch('')
    if (params.get('q')) setParam('q', null)
  }
  const counts = list.data?.counts
  const all = counts ? Object.values(counts).reduce((a, b) => a + b, 0) : undefined
  const total = list.data?.total ?? 0
  return (
    <Stack>
      <BackLink to="/admin/applications">{t('admin.applications.title')}</BackLink>
      <PageHeader icon={IconListCheck} title={t('admin.residentList.title')} description={t('admin.residentList.hint')}
        actions={
          <Group gap="xs">
            {!!all && (
              <ConfirmButton variant="light" color="red" leftSection={<IconTrash size={16} />} loading={del.isPending}
                message={t('admin.residentList.clearConfirm', { count: all })} onConfirm={() => del.mutate({ all: true })}>
                {t('admin.residentList.clear')}
              </ConfirmButton>
            )}
            <Button leftSection={<IconPlaylistAdd size={16} />} onClick={open}>{t('admin.residentList.add')}</Button>
          </Group>
        } />
      {done && (
        <Alert color="green" withCloseButton onClose={() => setDone(null)} data-testid="list-done">
          {t('admin.residentList.check.added', { count: done.added })}
          {done.approved > 0 && <> {t('admin.residentList.check.approved', { count: done.approved })}</>}
        </Alert>
      )}
      {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Tabs variant="pills" value={state ?? 'all'} onChange={(v) => setParam('state', v && v !== 'all' ? v : null)}>
        <Tabs.List>
          <Tabs.Tab value="all" rightSection={all !== undefined ? <CountBadge size="xs" variant="light" n={all} /> : undefined}>
            {t('admin.residentList.states.all')}
          </Tabs.Tab>
          {listStates.map((s) => (
            <Tabs.Tab key={s} value={s} rightSection={counts ? <CountBadge size="xs" variant="light" n={counts[s]} /> : undefined}>
              {t(`admin.residentList.states.${s}`)}
            </Tabs.Tab>
          ))}
        </Tabs.List>
      </Tabs>
      <TextInput label={t('admin.residentList.search')} placeholder={t('admin.residentList.searchHint')} value={search} w={320}
        onChange={(e) => {
          setSearch(e.currentTarget.value)
          searchLater(e.currentTarget.value)
        }}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && search) clearSearch()
        }}
        rightSection={search ? <CloseButton size="sm" aria-label={t('admin.users.clearSearch')} onClick={clearSearch} /> : undefined} />
      {list.isPending ? (
        <Loader />
      ) : list.isError ? (
        <Alert color="red">{errorText(t, list.error)}</Alert>
      ) : list.data.items.length === 0 ? (
        <Card>
          <EmptyState icon={IconListCheck} title={t(all ? 'admin.residentList.noMatch' : 'admin.residentList.empty')}
            hint={all ? undefined : t('admin.residentList.emptyHint')}
            action={all ? undefined : <Button variant="light" leftSection={<IconPlaylistAdd size={16} />} onClick={open}>{t('admin.residentList.add')}</Button>} />
        </Card>
      ) : (
        <Card p={0}>
          <Table.ScrollContainer minWidth={760}>
            <Table striped>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('admin.residentList.phone')}</Table.Th>
                  <Table.Th>{t('admin.residentList.premise')}</Table.Th>
                  <Table.Th>{t('admin.residentList.status')}</Table.Th>
                  <Table.Th>{t('admin.residentList.note')}</Table.Th>
                  <Table.Th>{t('admin.residentList.state')}</Table.Th>
                  <Table.Th />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {list.data.items.map((r) => (
                  <Table.Tr key={r.id}>
                    <Table.Td style={{ whiteSpace: 'nowrap' }}>{r.phone}</Table.Td>
                    <Table.Td>{r.premise ? premisePlace(t, r.premise) : t('admin.residentList.anyPremise')}</Table.Td>
                    <Table.Td>{r.statusNames ? text(r.statusNames) : t('admin.residentList.anyStatus')}</Table.Td>
                    <Table.Td>{r.note}</Table.Td>
                    <Table.Td>
                      <Group gap={6} wrap="nowrap">
                        <Badge variant="light" color={stateColors[r.state]}>{t(`admin.residentList.states.${r.state}`)}</Badge>
                        {r.user && (
                          <Anchor component={Link} to={`/admin/users/${r.user.id}`} size="sm">
                            {fullName({ ...r.user, phone: r.phone })}
                          </Anchor>
                        )}
                      </Group>
                    </Table.Td>
                    <Table.Td>
                      <ConfirmButton size="compact-xs" variant="subtle" color="red" title={t('admin.residentList.delete')}
                        aria-label={t('admin.residentList.delete')} message={t('admin.residentList.deleteConfirm', { phone: r.phone })}
                        onConfirm={() => del.mutate({ ids: [r.id] })}>
                        <IconTrash size={14} />
                      </ConfirmButton>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      {total > pageSize && <Pagination total={Math.ceil(total / pageSize)} value={pageNo} onChange={(p) => setParam('page', String(p))} />}
      <Text size="xs" c="dimmed">{t('admin.residentList.privacy')}</Text>
      <AddListModal opened={adding} onClose={close} onDone={setDone} />
    </Stack>
  )
}
