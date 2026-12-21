import { Alert, Button, Container, Group, Loader, Modal, Stack, Text } from '@mantine/core'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { ApiError } from '../api/client'
import { type FormOpen, miniAppPage, miniAppUpload, type MiniAppPageOpen, type PageBlock, type PageButton, type PageReply } from '../api/modulePages'
import { ModuleFormBody } from '../components/modulePage/ModuleForm'
import { PageBody, PageHead, type NodeActions, type PageNode } from '../components/modulePage/PageNodes'
import { errorText } from '../lib/errors'
import { telegramLaunch, telegramPost } from '../lib/telegram'
import type { FormFileRef } from './admin/settingsValues'

type Where = { page?: string; arg?: string }

/** A form inside the full page: opened and sent through the Mini App's key. */
function MiniForm({ ask, upload, form, values, arg, onDone, onCancel }: {
  ask: <T>(body: object) => Promise<T>; upload: (form: string, field: string, file: File) => Promise<FormFileRef>
  form: string; values?: Record<string, unknown>; arg: string
  onDone: (r: PageReply) => void; onCancel?: () => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState<FormOpen | null>(null)
  const [reply, setReply] = useState<PageReply | null>(null)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    ask<FormOpen>({ op: 'form_open', form, values }).then(setOpen).catch((e: unknown) => setError(errorText(t, e instanceof ApiError ? e : null)))
  }, [ask, form, values, t])
  if (error) return <Alert color="red" variant="light">{error}</Alert>
  if (!open) return <Loader size="sm" />
  return (
    <ModuleFormBody open={open} pending={pending} reply={reply} onCancel={onCancel}
      upload={(field, file) => upload(form, field, file)}
      failure={reply?.error === 'limited' ? t('errors.page_limited') : reply?.error ? t('errors.page_failed') : null}
      onSubmit={(v) => {
        setPending(true)
        ask<PageReply>({ op: 'form_submit', form, values: v, arg })
          .then((r) => {
            setReply(r)
            if (r.ok && !r.error) onDone(r)
          })
          .catch((e: unknown) => setError(errorText(t, e instanceof ApiError ? e : null)))
          .finally(() => setPending(false))
      }} />
  )
}

/**
 * A bot page shown in full (/tg/page/<key>) as a Telegram Mini App: what a chat message can't hold (ticking table
 * rows, pictures, long documents). Telegram's signed launch data proves who looks at it; the key names the module and
 * the page to start at. Pages, calls and forms of that module are checked again on every request.
 */
export function MiniAppPagePage() {
  const { t, i18n } = useTranslation()
  const { key = '' } = useParams()
  const [tg] = useState(() => telegramLaunch())
  const [where, setWhere] = useState<Where>({})
  const [open, setOpen] = useState<MiniAppPageOpen | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [last, setLast] = useState<{ color: string; text: string } | null>(null)
  const [busy, setBusy] = useState<PageButton | null>(null)
  const [asking, setAsking] = useState<PageButton | null>(null)
  const [form, setForm] = useState<{ form: string; values?: Record<string, unknown>; arg: string; title: string } | null>(null)
  const ask = useCallback(<T,>(body: object) =>
    miniAppPage<T>(key, { initData: tg?.initData ?? '', lang: i18n.language, op: 'open', ...body }), [key, tg, i18n.language])
  const upload = useCallback((formName: string, field: string, file: File) =>
    miniAppUpload('pages', key, tg?.initData ?? '', field, file, formName), [key, tg])
  useEffect(() => {
    if (!tg) return
    telegramPost('web_app_ready')
    telegramPost('web_app_expand')
  }, [tg])
  useEffect(() => {
    if (!tg) return
    ask<MiniAppPageOpen>({ op: 'open', page: where.page, arg: where.arg })
      .then((o) => {
        setOpen(o)
        setError(null)
      })
      .catch((e: unknown) => setError(errorText(t, e instanceof ApiError ? e : null)))
  }, [tg, ask, where, t])
  if (!tg) return <Container size="xs" py="xl"><Alert color="gray">{t('modulePage.onlyTelegram')}</Alert></Container>
  const page = open?.page ?? ''
  const arg = open?.arg ?? ''
  const after = (r: PageReply) => {
    if (r.error === 'limited') setLast({ color: 'yellow', text: t('errors.page_limited') })
    else if (r.error) setLast({ color: 'red', text: t('errors.page_failed') })
    else setLast({ color: r.ok ? 'teal' : 'orange', text: r.text || t('modulePage.done') })
    setWhere(r.goto ? { page: r.goto.page || page, arg: r.goto.arg } : { page, arg })
  }
  const run = (b: PageButton) => {
    setAsking(null)
    if (b.page) {
      setLast(null)
      setWhere({ page: b.page, arg: b.arg ?? '' })
    } else if (b.url) {
      telegramPost('web_app_open_link', { url: b.url.startsWith('/') ? window.location.origin + b.url : b.url })
    } else if (b.form) setForm({ form: b.form, values: b.values, arg: b.arg ?? arg, title: b.label })
    else if (b.call) {
      setBusy(b)
      ask<PageReply>({ op: 'call', page, call: b.call, arg: b.arg ?? '' })
        .then(after)
        .catch((e: unknown) => setLast({ color: 'red', text: errorText(t, e instanceof ApiError ? e : null) }))
        .finally(() => setBusy(null))
    }
  }
  const acts: NodeActions = {
    arg, busy,
    press: (b) => (b.confirm ? setAsking(b) : run(b)),
    go: (a) => setWhere({ page, arg: a }),
    form: (b: PageBlock) => <MiniForm key={`${b.form}:${b.arg ?? arg}`} ask={ask} upload={upload} form={b.form ?? ''} values={b.values} arg={b.arg ?? arg} onDone={after} />,
    open: (l) => (l.url ? run({ label: '', url: l.url }) : setWhere({ page: l.page || page, arg: l.arg ?? '' })),
  }
  const c = open?.content
  return (
    <Container size="sm" py="md">
      <Stack gap="lg" data-testid="miniapp-page">
        {c && <PageHead title={c.title || page} subtitle={c.subtitle} badge={c.badge} crumbs={c.crumbs} actions={c.actions} menu={c.menu} a={acts} />}
        {last && <Alert color={last.color} variant="light" withCloseButton onClose={() => setLast(null)}>{last.text}</Alert>}
        {error && <Alert color="red" variant="light">{error}</Alert>}
        {!c && !error && <Loader />}
        {c && <PageBody blocks={c.blocks as PageNode[]} icons={c.icons} a={acts} />}
        <Button variant="default" onClick={() => telegramPost('web_app_close')} w="fit-content">{t('modulePage.close')}</Button>
      </Stack>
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
          <MiniForm ask={ask} upload={upload} form={form.form} values={form.values} arg={form.arg} onCancel={() => setForm(null)}
            onDone={(r) => {
              setForm(null)
              after(r)
            }} />
        )}
      </Modal>
    </Container>
  )
}
