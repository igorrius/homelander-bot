import { Alert, Button, Container, Loader, Stack, Title } from '@mantine/core'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { ApiError } from '../api/client'
import { pickText } from '../api/installedModules'
import { type FormOpen, miniAppForm, miniAppUpload, type PageReply } from '../api/modulePages'
import { ModuleFormBody } from '../components/modulePage/ModuleForm'
import { errorText } from '../lib/errors'
import { telegramLaunch, telegramPost } from '../lib/telegram'

/**
 * A module's form opened from a page in the bot (/tg/form/<key>) as a Telegram Mini App. Telegram's signed launch data
 * proves who fills it in; the key says which form, for whom, with which prefilled values. After an accepted submit
 * the bot sends the page the form returns to, and the Mini App closes.
 */
export function MiniAppFormPage() {
  const { t, i18n } = useTranslation()
  const { key = '' } = useParams()
  const [tg] = useState(() => telegramLaunch())
  const [open, setOpen] = useState<FormOpen | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [reply, setReply] = useState<PageReply | null>(null)
  const [pending, setPending] = useState(false)
  const [done, setDone] = useState(false)
  useEffect(() => {
    if (!tg) return
    telegramPost('web_app_ready')
    telegramPost('web_app_expand')
    miniAppForm<FormOpen>(key, { initData: tg.initData, op: 'open', lang: i18n.language })
      .then(setOpen)
      .catch((e: unknown) => setError(errorText(t, e instanceof ApiError ? e : null)))
  }, [tg, key, i18n.language, t])
  if (!tg) return <Container size="xs" py="xl"><Alert color="gray">{t('modulePage.onlyTelegram')}</Alert></Container>
  if (done) {
    return (
      <Container size="xs" py="xl">
        <Stack>
          <Alert color="teal" variant="light">{reply?.text || t('modulePage.sent')}</Alert>
          <Button onClick={() => telegramPost('web_app_close')} w="fit-content">{t('modulePage.close')}</Button>
        </Stack>
      </Container>
    )
  }
  return (
    <Container size="xs" py="md">
      <Stack>
        {open && <Title order={1} size="h3">{pickText(open.form.title, i18n.language)}</Title>}
        {error && <Alert color="red" variant="light">{error}</Alert>}
        {!open && !error && <Loader />}
        {open && (
          <ModuleFormBody open={open} pending={pending} reply={reply}
            upload={(field, file) => miniAppUpload('forms', key, tg.initData, field, file)}
            failure={reply?.error === 'limited' ? t('errors.page_limited') : reply?.error ? t('errors.page_failed') : null}
            onSubmit={(values) => {
              setPending(true)
              miniAppForm<PageReply>(key, { initData: tg.initData, op: 'submit', values, lang: i18n.language })
                .then((r) => {
                  setReply(r)
                  if (r.ok && !r.error) {
                    setDone(true)
                    telegramPost('web_app_close')
                  }
                })
                .catch((e: unknown) => setError(errorText(t, e instanceof ApiError ? e : null)))
                .finally(() => setPending(false))
            }} />
        )}
      </Stack>
    </Container>
  )
}
