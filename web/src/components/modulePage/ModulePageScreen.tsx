import { Alert, Anchor, Button, Group, Loader, Modal, Stack, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { pickText } from '../../api/installedModules'
import { type PageBlock, type PageButton, type PageCrumb, type PageReply, useCallPage, useModulePage, useMyPages } from '../../api/modulePages'
import { errorText } from '../../lib/errors'
import { ModuleForm } from './ModuleForm'
import { ModuleSource } from './ModuleSource'
import { PageBody, PageHead, type NodeActions, type PageNode } from './PageNodes'
import { pagePath } from './pageKit'

type FormOpen = { form: string; values?: Record<string, unknown>; arg: string; title: string }

/** What a call or a form answered, as a line over the page. */
function replyAlert(t: (k: string) => string, r: PageReply): { color: string; text: string } | null {
  if (r.error === 'limited') return { color: 'yellow', text: t('errors.page_limited') }
  if (r.error) return { color: 'red', text: t('errors.page_failed') }
  if (!r.text) return r.ok ? { color: 'teal', text: t('modulePage.done') } : null
  return { color: r.ok ? 'teal' : 'orange', text: r.text }
}

/**
 * A module's page in the panel (/admin/m/:module/:page) or the cabinet (/my/m/:module/:page): the blocks the module
 * answered, and what its buttons do. The arg is in the address, so a tab or a page of a table can be linked to.
 */
export function ModulePageScreen({ surface }: { surface: 'admin' | 'cabinet' }) {
  const { t, i18n } = useTranslation()
  const { module = '', page = '' } = useParams()
  const [params] = useSearchParams()
  const arg = params.get('arg') ?? ''
  const navigate = useNavigate()
  const q = useModulePage(module, page, arg, surface, i18n.language)
  const mine = useMyPages().data
  const meta = mine?.find((p) => p.module === module && p.name === page)
  const parent = meta?.parent ? mine?.find((p) => p.module === module && p.name === meta.parent) : undefined
  const call = useCallPage()
  const [asking, setAsking] = useState<PageButton | null>(null)
  const [form, setForm] = useState<FormOpen | null>(null)
  const [last, setLast] = useState<{ color: string; text: string } | null>(null)
  const [pressed, setPressed] = useState<PageButton | null>(null)
  const go = (p: string, a: string) => {
    setLast(null)
    navigate(pagePath(surface, module, p, a))
  }
  const after = (r: PageReply) => {
    setLast(replyAlert(t, r))
    if (r.goto) navigate(pagePath(surface, module, r.goto.page || page, r.goto.arg))
  }
  const run = (b: PageButton) => {
    setAsking(null)
    if (b.page) go(b.page, b.arg ?? '')
    else if (b.url) {
      if (b.url.startsWith('/')) navigate(b.url)
      else window.open(b.url, '_blank', 'noopener')
    } else if (b.form) setForm({ form: b.form, values: b.values, arg: b.arg ?? arg, title: b.label })
    else if (b.call) {
      setLast(null)
      setPressed(b)
      call.mutate({ module, page, call: b.call, arg: b.arg ?? '', surface, lang: i18n.language }, {
        onSuccess: after,
        onError: (e) => setLast({ color: 'red', text: errorText(t, e) }),
      })
    }
  }
  const title = q.data?.title || pickText(meta?.title, i18n.language) || page
  const inline = (b: PageBlock) => (
    <ModuleForm key={`${b.form}:${b.arg ?? arg}`} module={module} form={b.form ?? ''} values={b.values} arg={b.arg ?? arg}
      surface={surface} onDone={after} />
  )
  const acts: NodeActions = { arg, busy: call.isPending ? pressed : null, press: (b) => (b.confirm ? setAsking(b) : run(b)),
    go: (a) => go(page, a), form: inline, open: (l) => (l.url ? run({ label: '', url: l.url }) : go(l.page || page, l.arg ?? '')) }
  // Without crumbs of the module's own, they lead from the module through the parent page (of a sub-page).
  const auto: PageCrumb[] | undefined = meta
    ? [{ label: pickText(meta.moduleName, i18n.language) || module },
        ...(parent ? [{ label: pickText(parent.title, i18n.language) || parent.name, page: parent.name }] : [])]
    : undefined
  const crumbs = q.data?.crumbs ?? (auto?.length === 1 && auto[0].label === title ? undefined : auto)
  return (
    <Stack gap="lg" data-testid="module-page">
      <PageHead title={title} subtitle={q.data?.subtitle} badge={q.data?.badge} actions={q.data?.actions} menu={q.data?.menu}
        crumbs={crumbs} a={acts} />
      {last && <Alert color={last.color} variant="light" withCloseButton onClose={() => setLast(null)} data-testid="page-reply">{last.text}</Alert>}
      {q.isPending && <Loader />}
      {q.error && (
        <Alert color={q.error.status === 403 || q.error.status === 404 ? 'gray' : 'red'} variant="light">
          <Stack gap="xs">
            <Text>{errorText(t, q.error)}</Text>
            <Anchor component={Link} to={surface === 'admin' ? '/admin' : '/my'}>{t('modulePage.back')}</Anchor>
          </Stack>
        </Alert>
      )}
      {q.data && (
        <PageBody blocks={q.data.blocks as PageNode[]} icons={q.data.icons} a={acts} />
      )}
      {meta && <ModuleSource code={module} name={meta.moduleName} version={meta.moduleVersion} />}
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
          <ModuleForm module={module} form={form.form} values={form.values} arg={form.arg} surface={surface}
            onCancel={() => setForm(null)}
            onDone={(r) => {
              setForm(null)
              after(r)
            }} />
        )}
      </Modal>
    </Stack>
  )
}
