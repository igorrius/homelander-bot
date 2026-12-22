import { Alert, Anchor, Badge, Button, Card, Group, Loader, Modal, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { pickText } from '../../api/installedModules'
import { type MyPage, type PageButton, type PageReply, type PanelSurface, type RecordSurface, useCallPage, useModulePage, useRecordPages } from '../../api/modulePages'
import { errorText } from '../../lib/errors'
import { ModuleForm } from './ModuleForm'
import { ModuleSource } from './ModuleSource'
import { PageBody, type NodeActions, type PageNode } from './PageNodes'
import { pageIcon, pagePath, toneColor } from './pageKit'

/**
 * One module page drawn as a section of a record's card: the module gets the record ({kind, id}) and answers blocks;
 * tabs and pages of a table stay in the section, calls and forms run here, other pages open in the panel. On the
 * Overview it is a card of its own, with no record and a link to the whole page when the panel has it.
 */
export function RecordSection({ p, surface, record, bare }: { p: MyPage; surface: PanelSurface; record: number; bare?: boolean }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const [arg, setArg] = useState('')
  const q = useModulePage(p.module, p.name, arg, surface, i18n.language, record)
  const call = useCallPage()
  const [pressed, setPressed] = useState<PageButton | null>(null)
  const [asking, setAsking] = useState<PageButton | null>(null)
  const [form, setForm] = useState<{ form: string; values?: Record<string, unknown>; arg: string; title: string } | null>(null)
  const [last, setLast] = useState<{ color: string; text: string } | null>(null)
  const after = (r: PageReply) => {
    if (r.error) setLast({ color: r.error === 'limited' ? 'yellow' : 'red', text: t(r.error === 'limited' ? 'errors.page_limited' : 'errors.page_failed') })
    else if (r.text) setLast({ color: r.ok ? 'teal' : 'orange', text: r.text })
    else setLast(r.ok ? { color: 'teal', text: t('modulePage.done') } : null)
    if (r.goto) {
      if (!r.goto.page || r.goto.page === p.name) setArg(r.goto.arg ?? '')
      else navigate(pagePath('admin', p.module, r.goto.page, r.goto.arg))
    }
  }
  const run = (b: PageButton) => {
    setAsking(null)
    if (b.page) {
      if (b.page === p.name) setArg(b.arg ?? '')
      else navigate(pagePath('admin', p.module, b.page, b.arg ?? ''))
    } else if (b.url) {
      if (b.url.startsWith('/')) navigate(b.url)
      else window.open(b.url, '_blank', 'noopener')
    } else if (b.form) setForm({ form: b.form, values: b.values, arg: b.arg ?? arg, title: b.label })
    else if (b.call) {
      setLast(null)
      setPressed(b)
      call.mutate({ module: p.module, page: p.name, call: b.call, arg: b.arg ?? '', surface, record, lang: i18n.language }, {
        onSuccess: after,
        onError: (e) => setLast({ color: 'red', text: errorText(t, e) }),
      })
    }
  }
  const acts: NodeActions = {
    arg, busy: call.isPending ? pressed : null, press: (b) => (b.confirm ? setAsking(b) : run(b)), go: setArg,
    form: (b) => (
      <ModuleForm key={`${b.form}:${b.arg ?? arg}`} module={p.module} form={b.form ?? ''} values={b.values} arg={b.arg ?? arg}
        surface={surface} record={record} onDone={after} />
    ),
    open: (l) => (l.url ? run({ label: '', url: l.url }) : run({ label: '', page: l.page || p.name, arg: l.arg })),
  }
  const icon = { C: pageIcon(p.icon, p.iconNodes) }
  const title = q.data?.title || pickText(p.title, i18n.language) || p.name
  const body = (
    <Stack gap="sm">
      {last && <Alert color={last.color} variant="light" withCloseButton onClose={() => setLast(null)}>{last.text}</Alert>}
      {q.isPending && <Loader size="sm" />}
      {q.error && <Text size="sm" c="dimmed">{errorText(t, q.error)}</Text>}
      {q.data && <PageBody blocks={q.data.blocks as PageNode[]} icons={q.data.icons} a={acts} />}
      <ModuleSource code={p.module} name={p.moduleName} version={p.moduleVersion} />
      <Modal opened={asking !== null} onClose={() => setAsking(null)} title={asking?.label} centered>
        <Stack>
          <Text>{asking?.confirm}</Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setAsking(null)}>{t('common.cancel')}</Button>
            <Button color={asking?.style === 'danger' ? 'red' : undefined} onClick={() => asking && run(asking)}>{t('modulePage.yes')}</Button>
          </Group>
        </Stack>
      </Modal>
      <Modal opened={form !== null} onClose={() => setForm(null)} title={form?.title} size="lg" centered>
        {form && (
          <ModuleForm module={p.module} form={form.form} values={form.values} arg={form.arg} surface={surface} record={record}
            onCancel={() => setForm(null)}
            onDone={(r) => {
              setForm(null)
              after(r)
            }} />
        )}
      </Modal>
    </Stack>
  )
  if (bare) return body
  return (
    <Card withBorder data-testid={`record-section-${p.module}-${p.name}`}>
      <Stack gap="sm">
        <Group gap="xs" wrap="wrap" align="center">
          <icon.C size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
          <Title order={3} size="h4">{title}</Title>
          {q.data?.badge && <Badge variant="light" tt="none" maw="100%" style={{ flexShrink: 0 }} color={toneColor(q.data.badge.tone)}>{q.data.badge.text}</Badge>}
          {surface === 'overview' && p.surfaces.includes('admin') && (
            <Anchor component={Link} to={pagePath('admin', p.module, p.name)} size="sm" ml="auto">{t('modulePage.open')}</Anchor>
          )}
        </Group>
        {body}
      </Stack>
    </Card>
  )
}

/** Every module section of a record's card, one card each; nothing when no module adds one. */
export function RecordSections({ surface, record }: { surface: RecordSurface; record: number }) {
  const pages = useRecordPages(surface)
  if (pages.length === 0) return null
  return (
    <Stack gap="md" data-testid={`record-sections-${surface}`}>
      {pages.map((p) => <RecordSection key={`${p.module}:${p.name}`} p={p} surface={surface} record={record} />)}
    </Stack>
  )
}

/** The cards installed modules draw on the Overview, in the modules' order; nothing when no module draws one. */
export function OverviewModuleCards() {
  const { t } = useTranslation()
  const pages = useRecordPages('overview')
  if (pages.length === 0) return null
  return (
    <Stack gap="xs" data-testid="overview-module-cards">
      <Title order={3} size="h4">{t('admin.overview.modules')}</Title>
      <SimpleGrid cols={{ base: 1, lg: 2 }}>
        {pages.map((p) => <RecordSection key={`${p.module}:${p.name}`} p={p} surface="overview" record={0} />)}
      </SimpleGrid>
    </Stack>
  )
}
