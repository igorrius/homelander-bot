import { Alert, Anchor, Badge, Button, Card, Grid, Group, Loader, Modal, Pagination, Progress, Select, Stack, Switch, Table, Tabs, Text, Textarea, TextInput, Title } from '@mantine/core'
import { useDebouncedValue, useDisclosure } from '@mantine/hooks'
import { IconChartBar, IconDownload, IconPlayerStop, IconX } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams, useSearchParams } from 'react-router'
import { ballotsPageSize, usePoll, usePollAction, usePollBallots, useUpdatePoll, type AdminPoll } from '../../api/polls'
import type { DeliveryState } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { PageHeader } from '../../components/PageHeader'
import { PollShareLinks } from '../../components/PollShareLinks'
import { PollResults } from '../../components/PollResults'
import { AdminPollReport } from '../../components/PollReport'
import { percent } from '../../lib/percent'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'
import { PollForm } from './PollForm'
import { PollStateBadge } from './PollsAdminPage'
import { premiseLabel } from '../../lib/premises'
import { useCan } from '../../lib/permissions'
import { ReadOnly } from '../../components/ReadOnly'

const deliveryColors: Record<DeliveryState, string> = { pending: 'yellow', sent: 'teal', failed: 'red' }

const answer = (poll: AdminPoll, idx: number[]) => idx.map((i) => poll.options[i]?.text ?? `#${i + 1}`).join(', ')

function Ballots({ poll }: { poll: AdminPoll }) {
  const { t, i18n } = useTranslation()
  const [page, setPage] = useState(1)
  const [house, setHouse] = useState<string | null>(null)
  const [option, setOption] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [q] = useDebouncedValue(search.trim(), 300)
  const filter = { page, house: house === 'common' ? ('common' as const) : house ? Number(house) : undefined, option: option === null ? undefined : Number(option), q: q || undefined }
  const ballots = usePollBallots(poll.id, filter, poll.state !== 'draft')
  const [open, setOpen] = useState<string | null>(null)
  // A new filter starts from the first page.
  const refilter = <T,>(set: (v: T) => void) => (v: T) => {
    set(v)
    setPage(1)
  }
  const houses = poll.houses ?? []
  let body
  if (ballots.isPending) body = <Loader size="sm" />
  else if (ballots.isError) body = <Alert color="red">{errorText(t, ballots.error)}</Alert>
  else if (ballots.data.total === 0) body = <Text size="sm" c="dimmed">{t(house || option !== null || q ? 'admin.polls.page.noMatch' : 'admin.polls.page.noBallots')}</Text>
  else {
    const items = ballots.data.items
    const pages = Math.ceil(ballots.data.total / ballotsPageSize)
    body = (
      <Stack gap="sm">
      <Table.ScrollContainer minWidth={520}>
        <Table verticalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t(poll.count === 'person' ? 'admin.polls.page.person' : 'admin.polls.page.apartment')}</Table.Th>
              <Table.Th>{t('admin.polls.page.vote')}</Table.Th>
              <Table.Th>{t('admin.polls.page.castBy')}</Table.Th>
              <Table.Th>{t('admin.polls.page.castAt')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((b) => (
              <Fragment key={b.unit}>
                <Table.Tr>
                  <Table.Td>{b.person || t('admin.polls.page.flat', { premise: premiseLabel(t, b), house: b.houseName || t('premise.common') })}</Table.Td>
                  <Table.Td>{answer(poll, b.options)}</Table.Td>
                  <Table.Td>{b.castBy?.name}</Table.Td>
                  <Table.Td>
                    {formatDateTime(b.castAt, i18n.language)}
                    {b.history.length > 1 && (
                      <Anchor component="button" size="xs" ml="xs" onClick={() => setOpen(open === b.unit ? null : b.unit)}>
                        {t('admin.polls.page.history', { count: b.history.length })}
                      </Anchor>
                    )}
                  </Table.Td>
                </Table.Tr>
                {open === b.unit && (
                  <Table.Tr>
                    <Table.Td colSpan={4}>
                      <Stack gap={2}>
                        {b.history.map((h, i) => (
                          <Text key={i} size="xs" c="dimmed">
                            {formatDateTime(h.at, i18n.language)} · {h.by?.name} · {h.from.length ? `${answer(poll, h.from)} → ` : ''}{answer(poll, h.to)} · {t(`admin.polls.page.via.${h.via}`)}
                          </Text>
                        ))}
                      </Stack>
                    </Table.Td>
                  </Table.Tr>
                )}
              </Fragment>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      <Group justify="space-between" gap="xs">
        <Text size="xs" c="dimmed">{t('admin.polls.page.shown', { shown: items.length, total: ballots.data.total })}</Text>
        {pages > 1 && <Pagination size="sm" total={pages} value={page} onChange={setPage} />}
      </Group>
      </Stack>
    )
  }
  const filters = (
    <Group gap="xs" align="flex-end">
      {houses.length > 1 && (
        <Select size="xs" w={150} placeholder={t('admin.polls.page.allHouses')} aria-label={t('admin.polls.page.allHouses')} clearable value={house}
          data={houses.map((h) => ({ value: h.houseId === null ? 'common' : String(h.houseId), label: h.houseId === null ? t('admin.polls.page.common') : h.name }))} onChange={refilter(setHouse)} />
      )}
      <Select size="xs" w={150} placeholder={t('admin.polls.page.allAnswers')} aria-label={t('admin.polls.page.allAnswers')} clearable value={option}
        data={poll.options.map((o) => ({ value: String(o.index), label: o.text }))} onChange={refilter(setOption)} />
      <TextInput size="xs" style={{ flex: '1 1 140px' }} placeholder={t('admin.polls.page.search')} aria-label={t('admin.polls.page.search')} value={search}
        onChange={(e) => refilter(setSearch)(e.currentTarget.value)} />
    </Group>
  )
  return (
    <Card withBorder data-testid="poll-ballots">
      <Stack gap="sm">
        <Group justify="space-between">
          <Title order={3} size="h5">{t('admin.polls.page.ballots')}</Title>
          <Anchor href={`/api/v1/admin/polls/${poll.id}/export.csv`} size="sm" style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
            <IconDownload size={14} aria-hidden />
            {t('admin.polls.page.exportCsv')}
          </Anchor>
        </Group>
        {filters}
        {body}
      </Stack>
    </Card>
  )
}

function Deliveries({ poll }: { poll: AdminPoll }) {
  const { t } = useTranslation()
  const rows = poll.deliveries ?? []
  return (
    <Card withBorder>
      <Stack gap="sm">
        <Title order={3} size="h5">{t('admin.polls.page.delivery')}</Title>
        <Group gap={6}>
          <Badge variant="dot" color="teal">{t('admin.feed.delivery.sent', { count: poll.delivery.sent })}</Badge>
          {poll.delivery.pending > 0 && <Badge variant="dot" color="yellow">{t('admin.feed.delivery.pending', { count: poll.delivery.pending })}</Badge>}
          {poll.delivery.failed > 0 && <Badge variant="dot" color="red">{t('admin.feed.delivery.failed', { count: poll.delivery.failed })}</Badge>}
        </Group>
        {rows.filter((d) => d.state === 'failed').map((d) => (
          <Group key={d.id} justify="space-between" wrap="nowrap" gap="xs">
            <Text size="sm" truncate>{d.topicTitle ? `${d.chatTitle} › ${d.topicTitle}` : d.chatTitle}</Text>
            <Badge variant="light" color={deliveryColors[d.state]}>{d.error || t('admin.feed.deliveries.state.failed')}</Badge>
          </Group>
        ))}
      </Stack>
    </Card>
  )
}

/** What an open poll may still change: the description, a later end, and switching things on. */
function OpenEdits({ poll }: { poll: AdminPoll }) {
  const { t } = useTranslation()
  const update = useUpdatePoll()
  const [description, setDescription] = useState(poll.description)
  const [endsAt, setEndsAt] = useState(toDateTimeLocal(poll.endsAt))
  const [liveResults, setLiveResults] = useState(poll.liveResults)
  const [openVote, setOpenVote] = useState(poll.openVote)
  const [showOnSite, setShowOnSite] = useState(poll.showOnSite)
  const { message, fields } = useApiErrors(update.error)
  const dirty = description !== poll.description || endsAt !== toDateTimeLocal(poll.endsAt) || liveResults !== poll.liveResults ||
    openVote !== poll.openVote || showOnSite !== poll.showOnSite
  return (
    <Card withBorder>
      <Stack gap="sm">
        <Title order={3} size="h5">{t('admin.polls.page.change')}</Title>
        <Text size="xs" c="dimmed">{t('admin.polls.page.frozenHint')}</Text>
        <Textarea label={t('admin.polls.form.description')} value={description} onChange={(e) => setDescription(e.currentTarget.value)} autosize minRows={2}
          error={fields.description} />
        <DateTimeInput label={t('admin.polls.page.extend')} description={t('admin.polls.page.extendHint')} value={endsAt} maw={280}
          onChange={setEndsAt} error={fields.endsAt} />
        <Switch label={t('admin.polls.form.liveResults')} checked={liveResults} disabled={poll.liveResults} onChange={(e) => setLiveResults(e.currentTarget.checked)} />
        {poll.count === 'apartment' && (
          <Switch label={t('admin.polls.form.openVote')} checked={openVote} disabled={poll.openVote} onChange={(e) => setOpenVote(e.currentTarget.checked)} />
        )}
        <Switch label={t('admin.polls.form.showOnSite')} checked={showOnSite} disabled={poll.showOnSite} onChange={(e) => setShowOnSite(e.currentTarget.checked)} />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button disabled={!dirty} loading={update.isPending}
            onClick={() => update.mutate({ id: poll.id, input: { description, endsAt: fromDateTimeLocal(endsAt) ?? undefined, liveResults, openVote, showOnSite } })}>
            {t('common.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

function CancelButton({ poll }: { poll: AdminPoll }) {
  const { t } = useTranslation()
  const [opened, { open, close }] = useDisclosure(false)
  const [reason, setReason] = useState('')
  const action = usePollAction()
  return (
    <>
      <Button color="red" variant="light" leftSection={<IconX size={16} />} onClick={open}>
        {t('admin.polls.page.cancel')}
      </Button>
      <Modal opened={opened} onClose={close} title={t('admin.polls.page.cancel')} centered>
        <Stack>
          <Text size="sm">{t('admin.polls.page.cancelText')}</Text>
          <Textarea label={t('admin.polls.page.cancelReason')} value={reason} onChange={(e) => setReason(e.currentTarget.value)} autosize minRows={2} maxLength={500} />
          {action.error && <Alert color="red">{errorText(t, action.error)}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>{t('common.cancel')}</Button>
            <Button color="red" disabled={reason.trim() === ''} loading={action.isPending}
              onClick={() => action.mutate({ id: poll.id, action: 'cancel', reason: reason.trim() }, { onSuccess: close })}>
              {t('admin.polls.page.cancelConfirm')}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  )
}

/** A published poll: rules, turnout, results, ballots, deliveries and what can still be done. */
function Dashboard({ poll }: { poll: AdminPoll }) {
  const { t, i18n } = useTranslation()
  const close = usePollAction()
  const mayManage = useCan('polls.manage') // close, cancel and edit; the results are polls.results.view
  const r = poll.result
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'report' ? 'report' : 'overview'
  const overview = (
    <Grid gap="lg">
      <Grid.Col span={{ base: 12, md: 7 }}>
        <Stack>
          <Card withBorder>
            <Stack gap="sm">
              <Group justify="space-between" align="flex-start">
                <Stack gap={2}>
                  <Text size="sm">{t(`admin.polls.page.countMode.${poll.count}`)}</Text>
                  <Text size="sm" c="dimmed">
                    {poll.state === 'open'
                      ? t('admin.polls.page.endsAt', { date: formatDateTime(poll.endsAt, i18n.language) })
                      : t('admin.polls.page.closedAt', { date: formatDateTime(poll.closedAt, i18n.language) })}
                  </Text>
                </Stack>
                {r && (
                  <Stack gap={0} align="flex-end" data-testid="poll-turnout">
                    <Text fw={700} size="xl">{`${r.cast} / ${r.eligible}`}</Text>
                    <Text size="xs" c="dimmed">{t(`admin.polls.page.turnout.${poll.count}`)}</Text>
                  </Stack>
                )}
              </Group>
              {r && <Progress value={percent(r.cast, r.eligible)} color="teal" aria-label={t(`admin.polls.page.turnout.${poll.count}`)} />}
              {(poll.houses ?? []).length > 1 && (
                <Stack gap={2}>
                  {poll.houses!.map((h) => (
                    <Text key={h.houseId ?? 'common'} size="xs" c="dimmed">{t('admin.polls.page.houseTurnout', { house: h.houseId === null ? t('admin.polls.page.common') : h.name, voted: h.voted, eligible: h.eligible })}</Text>
                  ))}
                </Stack>
              )}
            </Stack>
          </Card>
          {r && poll.state !== 'cancelled' && (
            <Card withBorder>
              <Stack gap="sm">
                <Title order={3} size="h5">{t('admin.polls.page.results')}</Title>
                {poll.state === 'open' && !poll.liveResults && <Text size="xs" c="dimmed">{t('admin.polls.page.adminsOnly')}</Text>}
                <PollResults options={poll.options} result={r} />
              </Stack>
            </Card>
          )}
          <Ballots poll={poll} />
        </Stack>
      </Grid.Col>
      <Grid.Col span={{ base: 12, md: 5 }}>
        <Stack>
          {mayManage && poll.state === 'open' && (
            <Card withBorder>
              <Group gap="sm">
                <ConfirmButton leftSection={<IconPlayerStop size={16} />} loading={close.isPending} message={t('admin.polls.page.closeConfirm')}
                  onConfirm={() => close.mutate({ id: poll.id, action: 'close' })}>
                  {t('admin.polls.page.close')}
                </ConfirmButton>
                <CancelButton poll={poll} />
              </Group>
              {close.error && <Alert color="red" mt="sm">{errorText(t, close.error)}</Alert>}
            </Card>
          )}
          {mayManage && poll.state === 'open' && <OpenEdits key={poll.updatedAt} poll={poll} />}
          {poll.labelIds.length > 0 && <Deliveries poll={poll} />}
        </Stack>
      </Grid.Col>
    </Grid>
  )
  return (
    <Stack>
      <PageHeader icon={IconChartBar} title={poll.question} actions={<Group gap="xs">{poll.state !== 'cancelled' && <PollShareLinks start={`poll_${poll.id}`} path={`/my/polls/${poll.id}`} />}<PollStateBadge state={poll.state} /></Group>}
        description={poll.description || undefined} />
      {poll.state === 'cancelled' && <Alert color="red">{t('admin.polls.page.cancelledNote', { reason: poll.cancelReason })}</Alert>}
      {poll.state === 'cancelled' ? overview : (
        <Tabs value={tab} onChange={(v) => setParams(v === 'report' ? { tab: 'report' } : {}, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            <Tabs.Tab value="overview">{t('admin.polls.page.tabs.overview')}</Tabs.Tab>
            <Tabs.Tab value="report" data-testid="poll-tab-report">{t('admin.polls.page.tabs.report')}</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="overview">{overview}</Tabs.Panel>
          <Tabs.Panel value="report"><AdminPollReport pollId={poll.id} canPost={poll.state === 'open' || poll.state === 'closed'} /></Tabs.Panel>
        </Tabs>
      )}
    </Stack>
  )
}

function Loaded({ id }: { id: number }) {
  const { t } = useTranslation()
  const poll = usePoll(id)
  const mayManage = useCan('polls.manage')
  if (poll.isError) return <Alert color="red">{errorText(t, poll.error)}</Alert>
  if (!poll.data) return <Loader />
  if (poll.data.state === 'draft') {
    return (
      <Stack>
        <PageHeader icon={IconChartBar} title={t('admin.polls.form.titleDraft')} actions={<PollStateBadge state="draft" />} />
        <ReadOnly readOnly={!mayManage}>
          <PollForm key={poll.data.id} poll={poll.data} />
        </ReadOnly>
      </Stack>
    )
  }
  return <Dashboard poll={poll.data} />
}

/** A new poll, a draft's settings, or a published poll's dashboard. */
export function PollPage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const n = id === undefined ? null : Number(id)
  return (
    <Stack>
      <BackLink to="/admin/modules/polls">{t('admin.polls.back')}</BackLink>
      <ModuleGate code="polls">
        {n === null ? (
          <Stack>
            <PageHeader icon={IconChartBar} title={t('admin.polls.form.titleNew')} />
            <PollForm />
          </Stack>
        ) : !Number.isInteger(n) ? <Alert color="red">{t('errors.not_found')}</Alert> : <Loaded id={n} />}
      </ModuleGate>
    </Stack>
  )
}
