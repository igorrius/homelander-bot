import { Alert, Badge, Box, Button, Card, Divider, Grid, Group, List, Loader, Stack, Text, ThemeIcon, UnstyledButton } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconAffiliate, IconAlertTriangle, IconRobot, IconRoute } from '@tabler/icons-react'
import { lazy, Suspense, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useModuleMap, type ModuleMap, type ModuleMapLink, type ModuleMapModule } from '../../api/installedModules'
import { BackLink } from '../../components/BackLink'
import { EmptyState } from '../../components/EmptyState'
import { ends, graphOf, moduleId, nameOf, type LinkLook } from '../../components/moduleMap/graph'
import { linkLook } from '../../components/moduleMap/look'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { loadFresh } from '../../lib/staleBuild'

// The canvas brings a library of its own, which a phone never needs.
const ModuleMapCanvas = lazy(() => loadFresh(() => import('../../components/moduleMap/ModuleMapCanvas')).then((m) => ({ default: m.ModuleMapCanvas })))

const height = 560
const key = (l: ModuleMapLink) => `${l.kind} ${l.from} ${l.to} ${l.on}`

function Row({ look, name, about }: { look: LinkLook; name: string; about: string }) {
  const { color, icon: Icon } = linkLook[look]
  return (
    <Group gap="sm" wrap="nowrap" align="flex-start">
      <ThemeIcon variant="light" color={color} size={28} aria-hidden><Icon size={16} stroke={1.6} /></ThemeIcon>
      <Box style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
        <Text size="sm" fw={600} lh={1.35}>{name}</Text>
        <Text size="xs" c="dimmed">{about}</Text>
      </Box>
    </Group>
  )
}

function ModuleHead({ map, module: m }: { map: ModuleMap; module: ModuleMapModule }) {
  const { t, i18n } = useTranslation()
  return (
    <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
      <ThemeIcon variant="light" color={m.state === 'on' ? undefined : 'gray'} size={36} aria-hidden><IconRobot size={20} stroke={1.6} /></ThemeIcon>
      <Box style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
        <Text fw={600} size="sm">{nameOf(map, m.code, t, i18n.language)}</Text>
        <Text size="xs" c="dimmed">{m.state === 'on' ? t('admin.map.version', { v: m.version }) : t(`admin.map.${m.state}`)}</Text>
      </Box>
    </Group>
  )
}

/** What a module depends on, who depends on it, and what stops when it is turned off. */
function Details({ map, module: m }: { map: ModuleMap; module: ModuleMapModule }) {
  const { t, i18n } = useTranslation()
  const name = (end: string) => nameOf(map, end, t, i18n.language)
  const needs = map.links.filter((l) => ends(l).by === m.code)
  const feeds = map.links.filter((l) => ends(l).needed === m.code && l.problem !== 'missing')
  const about = (l: ModuleMapLink) => `${t(`admin.map.kind.${l.kind}`)}: ${l.on}`
  return (
    <Stack gap="md">
      <Stack gap="xs">
        <Text size="sm" c="dimmed">{t('admin.map.needs')}</Text>
        {needs.length === 0 && <Text size="sm">{t('admin.map.needsNone')}</Text>}
        {needs.map((l) => (
          <Row key={key(l)} look={l.problem ? 'broken' : l.kind} about={about(l)}
            name={l.problem === 'missing' ? t(`admin.map.none.${l.kind}`) : name(ends(l).needed)} />
        ))}
      </Stack>
      <Divider />
      <Stack gap="xs">
        <Text size="sm" c="dimmed">{t('admin.map.feeds')}</Text>
        {feeds.length === 0 && <Text size="sm">{t('admin.map.feedsNone')}</Text>}
        {feeds.map((l) => <Row key={key(l)} look={l.problem ? 'broken' : l.kind} name={name(ends(l).by)} about={about(l)} />)}
      </Stack>
      {m.webhooks.length + m.http.length > 0 && (
        <>
          <Divider />
          <Stack gap="xs">
            <Text size="sm" c="dimmed">{t('admin.map.outside')}</Text>
            {m.webhooks.length > 0 && <Row look="http" name={t('admin.map.kind.http')} about={t('admin.map.outsideKind.in', { on: m.webhooks.join(', ') })} />}
            {m.http.map((h) => <Row key={h} look="http" name={h} about={t('admin.map.outsideKind.out')} />)}
          </Stack>
        </>
      )}
      {m.state === 'on' && feeds.length > 0 && (
        <Alert color="orange" title={t('admin.map.ifOff')} p="sm" data-testid="if-off">
          <Stack gap={4}>
            {feeds.map((l) => (
              <Text key={key(l)} size="sm">{t(`admin.map.impact.${l.to.startsWith('rule:') ? 'rule' : l.kind}`, { who: name(ends(l).by), on: l.on })}</Text>
            ))}
          </Stack>
        </Alert>
      )}
      <Group gap="xs" grow>
        <Button component={Link} to={`/admin/modules/trace?module=${m.code}`} variant="default" size="xs" leftSection={<IconRoute size={14} />}>{t('admin.trace.title')}</Button>
        <Button component={Link} to={`/admin/modules/installed/${m.code}`} variant="default" size="xs">{t('admin.map.open')}</Button>
      </Group>
    </Stack>
  )
}

function Broken({ map }: { map: ModuleMap }) {
  const { t, i18n } = useTranslation()
  const broken = map.links.filter((l) => l.problem)
  if (broken.length === 0) return null
  const name = (end: string) => nameOf(map, end, t, i18n.language)
  return (
    <Alert color="orange" icon={<IconAlertTriangle size={18} />} title={t('admin.map.broken', { n: broken.length })} data-testid="map-broken">
      <List size="sm" spacing={4}>
        {broken.map((l) => (
          <List.Item key={key(l)}>
            {t(`admin.map.problem.${l.kind}_${l.problem!}`, { who: name(ends(l).by), from: name(ends(l).needed), on: l.kind === 'call' && !l.to.startsWith('core:') ? `${l.to}.${l.on}` : l.on })}
          </List.Item>
        ))}
      </List>
    </Alert>
  )
}

/** The map of links: which installed module depends on which. A canvas on a wide screen, a list on a narrow one. */
export function ModuleMapPage() {
  const { t } = useTranslation()
  const q = useModuleMap()
  return (
    <Stack>
      <BackLink to="/admin/modules">{t('admin.modules.title')}</BackLink>
      <PageHeader icon={IconAffiliate} title={t('admin.map.title')} description={t('admin.map.description')} />
      {q.isPending ? <Loader /> : q.isError ? <Alert color="red">{errorText(t, q.error)}</Alert>
        : q.data.modules.length === 0 ? <EmptyState icon={IconAffiliate} title={t('admin.map.empty')} />
          : <><Broken map={q.data} /><MapView map={q.data} /></>}
    </Stack>
  )
}

function MapView({ map }: { map: ModuleMap }) {
  const { t, i18n } = useTranslation()
  const narrow = useMediaQuery('(max-width: 75em)', undefined, { getInitialValueInEffect: false })
  const [params, setParams] = useSearchParams()
  const { nodes, arrows } = useMemo(() => graphOf(map, t, i18n.language), [map, t, i18n.language])
  const linksOf = (code: string) => map.links.filter((l) => ends(l).by === code || (ends(l).needed === code && l.problem !== 'missing'))
  const asked = params.get('module')
  const select = (code: string) => setParams(code ? { module: code } : {}, { replace: true })
  if (narrow) {
    return (
      <Stack gap="sm">
        {map.modules.map((m) => {
          const open = m.code === asked
          const links = linksOf(m.code)
          return (
            <Card key={m.code} withBorder padding="md" data-testid="map-module">
              <UnstyledButton onClick={() => select(open ? '' : m.code)} w="100%" aria-expanded={open}>
                <Group justify="space-between" wrap="nowrap">
                  <ModuleHead map={map} module={m} />
                  <Badge variant="light" tt="none" color={links.some((l) => l.problem) ? 'orange' : 'gray'} style={{ flexShrink: 0 }}>{t('admin.map.links', { n: links.length })}</Badge>
                </Group>
              </UnstyledButton>
              {open && <Box mt="md"><Details map={map} module={m} /></Box>}
            </Card>
          )
        })}
      </Stack>
    )
  }
  // Without a choice, the module with the most links: it says the most about the map.
  const selected = map.modules.find((m) => m.code === asked)
    ?? map.modules.reduce((a, b) => (linksOf(b.code).length > linksOf(a.code).length ? b : a))
  return (
    <Grid gap="md">
      <Grid.Col span={8}>
        <Card withBorder padding={0} h={height}>
          <Box flex={1} style={{ minHeight: 0 }}>
            <Suspense fallback={<Loader m="md" />}>
              <ModuleMapCanvas nodes={nodes} arrows={arrows} selected={moduleId(selected.code)} onSelect={(id) => select(id.slice(moduleId('').length))} />
            </Suspense>
          </Box>
          <Divider />
          <Group gap="lg" px="md" py="xs">
            {(Object.keys(linkLook) as LinkLook[]).map((k) => {
              const { icon: Icon, color } = linkLook[k]
              return (
                <Group key={k} gap={6} wrap="nowrap">
                  <Icon size={14} color={`var(--mantine-color-${color}-6)`} aria-hidden />
                  <Text size="xs" c="dimmed">{t(`admin.map.kind.${k}`)}</Text>
                </Group>
              )
            })}
          </Group>
        </Card>
      </Grid.Col>
      <Grid.Col span={4}>
        <Card withBorder padding="md" h={height} style={{ overflowY: 'auto' }} data-testid="map-details">
          <Box mb="md"><ModuleHead map={map} module={selected} /></Box>
          <Details map={map} module={selected} />
        </Card>
      </Grid.Col>
    </Grid>
  )
}
