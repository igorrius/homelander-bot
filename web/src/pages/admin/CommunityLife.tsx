import { Alert, Anchor, Badge, Box, Button, Card, Group, List, Loader, Modal, Progress, SimpleGrid, Stack, Text, ThemeIcon, Title } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconCar, IconMessages, IconTool, IconUserPlus, type Icon } from '@tabler/icons-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useChats } from '../../api/chats'
import { useCommunityLife, useUnregisteredWriters, type CommunityLife as Life } from '../../api/communityLife'
import { useMe } from '../../api/public'
import { DayChart } from '../../components/DayChart'
import { dayLabel } from '../../lib/dayChart'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { can, canOpen } from '../../lib/permissions'

/** A card of "Community life": its icon and title, a link to its page, the headline number and what it counts. */
function LifeCard({ icon: IconC, title, to, link, value, text, children, testId }: {
  icon: Icon; title: string; to: string; link: string; value: string; text: string; children: ReactNode; testId: string
}) {
  const me = useMe().data
  return (
    <Card data-testid={testId}>
      <Stack gap="sm">
        <Group justify="space-between" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <ThemeIcon variant="light" size={30} radius="md" aria-hidden>
              <IconC size={18} stroke={1.6} />
            </ThemeIcon>
            <Title order={4}>{title}</Title>
          </Group>
          {canOpen(me, to) && <Anchor component={Link} to={to} size="sm">{link}</Anchor>}
        </Group>
        <Group gap={8} align="baseline">
          <Text fz={28} fw={700} lh={1}>{value}</Text>
          <Text size="sm" c="dimmed">{text}</Text>
        </Group>
        {children}
      </Stack>
    </Card>
  )
}

/** Rows of a name, a bar and a number, the bars on one scale. */
function Bars({ title, rows }: { title: string; rows: { key: string; name: string; share: number; value: string }[] }) {
  return (
    <Stack gap={6}>
      <Text size="sm" fw={600}>{title}</Text>
      {rows.map((r) => (
        <Group key={r.key} gap="sm" wrap="nowrap">
          <Text size="sm" w="42%" lineClamp={2} title={r.name} style={{ flexShrink: 0 }}>{r.name}</Text>
          <Progress value={r.share * 100} size={8} style={{ flex: 1 }} aria-hidden />
          <Text size="sm" c="dimmed" miw={40} ta="right" style={{ fontVariantNumeric: 'tabular-nums' }}>{r.value}</Text>
        </Group>
      ))}
    </Stack>
  )
}

/** One whole split into named parts: a thin bar and its legend with the numbers; empty parts are left out. */
function Split({ parts }: { parts: { name: string; n: number; color: string }[] }) {
  const some = parts.filter((p) => p.n > 0)
  return (
    <Stack gap={6}>
      <Group gap={2} wrap="nowrap" aria-hidden>
        {some.map((p) => <Box key={p.name} h={8} bg={p.color} style={{ flex: p.n, borderRadius: 4 }} />)}
      </Group>
      {some.map((p) => (
        <Group key={p.name} gap={8} wrap="nowrap">
          <Box w={8} h={8} bg={p.color} style={{ borderRadius: 8, flexShrink: 0 }} aria-hidden />
          <Text size="sm" style={{ flex: 1 }}>{p.name}</Text>
          <Text size="sm" fw={600}>{p.n}</Text>
        </Group>
      ))}
    </Stack>
  )
}

function RegistrationCard({ r }: { r: NonNullable<Life['registration']> }) {
  const { t, i18n } = useTranslation()
  const what = r.apartments ? 'apartments' : 'premises'
  return (
    <LifeCard icon={IconUserPlus} title={t('admin.overview.life.registration.title')} to="/admin/stock/reports" link={t('admin.overview.life.report')}
      value={r.week > 0 ? `+${r.week}` : '0'} text={t('admin.overview.life.registration.week', { covered: r.covered, premises: r.premises })} testId="life-registration">
      <DayChart kind="line" days={r.days} lang={i18n.language} label={t(`admin.overview.life.registration.chart.${what}`)}
        tip={(d) => t('admin.overview.life.registration.tip', { day: dayLabel(d.day, i18n.language), n: d.n, of: r.premises })} />
      {r.sections.length > 0 && (
        <Bars title={t(r.sectionsTotal > r.sections.length ? 'admin.overview.life.registration.fewest' : 'admin.overview.life.registration.sections')}
          rows={r.sections.map((s, i) => ({ key: `${i}`, name: s.name, share: s.of ? s.done / s.of : 0, value: `${s.of ? Math.round((s.done * 100) / s.of) : 0}%` }))} />
      )}
    </LifeCard>
  )
}

/** Who writes in the chats without being registered: names as the messenger shows them, and where they write. */
function UnregisteredModal({ opened, onClose }: { opened: boolean; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const q = useUnregisteredWriters(opened)
  const chats = useChats(opened)
  const title = (id: number) => chats.data?.find((c) => c.id === id)?.title
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.overview.life.chats.unregistered')} centered size="lg">
      <Stack gap="sm">
        <Text size="sm" c="dimmed">{t('admin.overview.life.chats.unregisteredHint')}</Text>
        {q.isPending ? <Loader size="sm" /> : q.isError ? <Alert color="red">{errorText(t, q.error)}</Alert> : (
          <List size="sm" spacing="xs" listStyleType="none">
            {q.data.map((p, i) => (
              <List.Item key={i}>
                <Group gap={8}>
                  <Text size="sm" fw={600}>{p.name || t('admin.overview.life.chats.noName')}</Text>
                  {p.username && <Anchor size="sm" href={`https://t.me/${p.username}`} target="_blank" rel="noreferrer">@{p.username}</Anchor>}
                </Group>
                <Text size="xs" c="dimmed">
                  {[p.chatIds.map(title).filter(Boolean).join(', '), t('admin.overview.life.chats.lastWrote', { at: formatDateTime(p.lastSeenAt, i18n.language) })].filter(Boolean).join(' · ')}
                </Text>
              </List.Item>
            ))}
          </List>
        )}
      </Stack>
    </Modal>
  )
}

function ChatsCard({ c }: { c: NonNullable<Life['chats']> }) {
  const { t, i18n } = useTranslation()
  const me = useMe().data
  const [opened, { open, close }] = useDisclosure(false)
  const rows = [...c.topics.map((x, i) => ({ key: `${i}`, name: x.name, n: x.n })), ...(c.other > 0 ? [{ key: 'other', name: t('admin.overview.life.chats.other'), n: c.other }] : [])]
  const most = Math.max(...rows.map((r) => r.n), 1)
  const text = [t('admin.overview.life.chats.week'), c.writers !== null && c.writers > 0 && t('admin.overview.life.chats.writers', { n: c.writers })]
  return (
    <LifeCard icon={IconMessages} title={t('admin.overview.life.chats.title')} to="/admin/chats" link={t('admin.overview.running.all')}
      value={`${c.week}`} text={text.filter(Boolean).join(' · ')} testId="life-chats">
      <DayChart kind="columns" days={c.days} lang={i18n.language} label={t('admin.overview.life.chats.chart')}
        tip={(d) => t('admin.overview.life.tip', { day: dayLabel(d.day, i18n.language), n: d.n })} />
      {rows.length > 0 && <Bars title={t('admin.overview.life.chats.topics')} rows={rows.map((r) => ({ key: r.key, name: r.name, share: r.n / most, value: `${r.n}` }))} />}
      {c.unregistered !== null && c.unregistered > 0 && (
        <Group justify="space-between" wrap="nowrap" p="xs" bg="var(--mantine-color-default-hover)" style={{ borderRadius: 'var(--mantine-radius-md)' }}>
          <Text size="sm">{t('admin.overview.life.chats.unregistered')}</Text>
          <Group gap="xs" wrap="nowrap">
            <Badge size="lg" color="orange" tt="none">{c.unregistered}</Badge>
            {can(me, 'people.view') && <Button size="compact-sm" variant="subtle" onClick={open}>{t('admin.overview.life.chats.who')}</Button>}
          </Group>
        </Group>
      )}
      <UnregisteredModal opened={opened} onClose={close} />
    </LifeCard>
  )
}

function VehiclesCard({ v }: { v: NonNullable<Life['vehicles']> }) {
  const { t, i18n } = useTranslation()
  return (
    <LifeCard icon={IconCar} title={t('admin.overview.life.vehicles.title')} to="/admin/modules/vehicles" link={t('admin.overview.running.all')}
      value={`${v.cars}`} text={t('admin.overview.life.vehicles.cars', { n: v.owners })} testId="life-vehicles">
      <DayChart kind="line" axis={false} height={80} days={v.days} lang={i18n.language} label={t('admin.overview.life.vehicles.chart')}
        tip={(d) => t('admin.overview.life.tip', { day: dayLabel(d.day, i18n.language), n: d.n })} />
      {v.calls > 0 && (
        <>
          <Text size="sm" fw={600}>{t('admin.overview.life.vehicles.calls', { n: v.calls })}</Text>
          <Split parts={[
            { name: t('admin.overview.life.vehicles.answered'), n: v.answered, color: 'var(--mantine-primary-color-filled)' },
            { name: t('admin.overview.life.vehicles.declined'), n: v.declined, color: 'var(--mantine-color-yellow-6)' },
            { name: t('admin.overview.life.vehicles.expired'), n: v.expired, color: 'var(--mantine-color-red-6)' },
          ]} />
        </>
      )}
    </LifeCard>
  )
}

function RequestsCard({ r }: { r: NonNullable<Life['requests']> }) {
  const { t, i18n } = useTranslation()
  const h = r.medianCloseHours
  return (
    <LifeCard icon={IconTool} title={t('admin.overview.life.requests.title')} to="/admin/requests" link={t('admin.overview.running.all')}
      value={`${r.open}`} text={t('admin.overview.life.requests.open')} testId="life-requests">
      <DayChart kind="columns" axis={false} height={80} days={r.weeks} lang={i18n.language} label={t('admin.overview.life.requests.chart')}
        tip={(d) => t('admin.overview.life.requests.tip', { day: dayLabel(d.day, i18n.language), n: d.n })} />
      <Text size="xs" c="dimmed">{t('admin.overview.life.requests.chart')}</Text>
      {r.open > 0 && (
        <Split parts={[
          { name: t('admin.overview.life.requests.unassigned'), n: r.unassigned, color: 'var(--mantine-color-yellow-6)' },
          { name: t('admin.overview.life.requests.assigned'), n: r.open - r.unassigned, color: 'var(--mantine-primary-color-filled)' },
        ]} />
      )}
      {r.overdue > 0 && <Text size="sm" c="red" fw={500}>{t('admin.overview.life.requests.overdue', { n: r.overdue })}</Text>}
      {h !== null && (
        <Text size="sm" c="dimmed">
          {h < 48 ? t('admin.overview.life.requests.hours', { n: Math.max(1, Math.round(h)) }) : t('admin.overview.life.requests.days', { n: Math.round(h / 24) })}
        </Text>
      )}
    </LifeCard>
  )
}

/** How the registration, the chats, the cars and the requests go. A card shows only when there is something in it. */
export function CommunityLife() {
  const { t } = useTranslation()
  const q = useCommunityLife()
  if (q.isError) return <Alert color="red" title={t('admin.overview.life.title')}>{errorText(t, q.error)}</Alert>
  const d = q.data
  if (!d || !(d.registration || d.chats || d.vehicles || d.requests)) return null
  return (
    <Stack gap="xs">
      <Group justify="space-between" align="baseline">
        <Title order={3} size="h4">{t('admin.overview.life.title')}</Title>
        <Text size="sm" c="dimmed">{t('admin.overview.life.period')}</Text>
      </Group>
      <SimpleGrid cols={{ base: 1, lg: 2 }}>
        {d.registration && <RegistrationCard r={d.registration} />}
        {d.chats && <ChatsCard c={d.chats} />}
        {d.vehicles && <VehiclesCard v={d.vehicles} />}
        {d.requests && <RequestsCard r={d.requests} />}
      </SimpleGrid>
    </Stack>
  )
}
