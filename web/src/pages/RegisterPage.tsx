import { ActionIcon, Alert, Anchor, Button, Checkbox, Divider, Group, List, Loader, Modal, Paper, ScrollArea, Select, Stack, Text, Textarea, TextInput, Title } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconPlus, IconX } from '@tabler/icons-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'
import { ApiError } from '../api/client'
import { searchPublicPremises, usePrefill, type PhoneProof, useRegister, useRegisterOptions, useRegistrationConsent, useSite } from '../api/public'
import { PageShell } from '../components/PageShell'
import { QrLink } from '../components/QrLink'
import { PremisePicker } from '../components/PremisePicker'
import { RenderedPage } from '../components/RenderedPage'
import { useApiErrors } from '../lib/errors'
import { useLocalized } from '../lib/localized'
import { onTelegramEvent, telegramLaunch, telegramPost } from '../lib/telegram'
import { useOnce } from '../lib/useOnce'

/** How long the optional "additional information" may be, as the server allows. */
const maxNote = 500

function Done({ botUrl, inTelegram, joining }: { botUrl: string; inTelegram: boolean; joining: boolean }) {
  const { t } = useTranslation()
  if (inTelegram)
    return (
      <Stack maw={520}>
        <Title order={2}>{t('register.doneTitle')}</Title>
        <Text>{t('register.doneTelegram')}</Text>
        {joining && <Text>{t('register.doneJoin')}</Text>}
        <Button onClick={() => telegramPost('web_app_close')} w="fit-content">
          {t('register.backToChat')}
        </Button>
      </Stack>
    )
  return (
    <Stack maw={520}>
      <Title order={2}>{t('register.doneTitle')}</Title>
      <Text>{t('register.doneText')}</Text>
      <Button component="a" href={botUrl} target="_blank" rel="noopener noreferrer" w="fit-content">
        {t('register.openBot')}
      </Button>
      <Text size="sm" c="dimmed">
        {t('register.qrHint')}
      </Text>
      <QrLink url={botUrl} />
    </Stack>
  )
}

/** The token of a registration link from the bot ("#t=…"), or null. */
function tokenFromHash(hash: string): string | null {
  const v = new URLSearchParams(hash.replace(/^#/, '')).get('t')
  return v ? v : null
}

/** One premise row of the form; key keeps each picker's own state when a row above is removed. */
interface PremiseRow {
  key: number
  premiseId: number | null
  statusId: string | null
}

/** How many premises one application may list (the server's limit). */
const maxPremises = 20

const isTokenInvalid = (err: unknown) => err instanceof ApiError && err.code === 'token_invalid'

/** How long the form waits for the number a stranger shares with the bot from inside the form. */
const shareWait = 3 * 60 * 1000
const sharePoll = 2000

/**
 * Opened inside Telegram with no number proven (from a join request, from the bot's menu, or the bot's link
 * outlived its hour): Telegram asks them to share it, the bot gets it and proves the phone, and the form picks it
 * up, so the application carries the Telegram account and approval lets the person in at once.
 */
function SharePhone({ waiting, cancelled, onShare }: { waiting: boolean; cancelled: boolean; onShare(): void }) {
  const { t } = useTranslation()
  return (
    <Alert color="blue" data-testid="share-phone">
      <Stack gap="xs">
        <Text size="sm">{t('register.sharePhoneTelegram')}</Text>
        <Button onClick={onShare} size="xs" w="fit-content" loading={waiting}>
          {t('register.sharePhone')}
        </Button>
        {waiting && <Text size="xs" c="dimmed">{t('register.sharePhoneWaiting')}</Text>}
        {cancelled && <Text size="xs" c="orange">{t('register.sharePhoneCancelled')}</Text>}
      </Stack>
    </Alert>
  )
}

/**
 * Asked before the form opens without Telegram: many who press that link came from Telegram and do have it. Says
 * what they lose, offers the bot again, and lets them on only after they tick that they understand.
 */
function WithoutTelegram({ opened, botUrl, onClose, onManual }: { opened: boolean; botUrl: string; onClose(): void; onManual(): void }) {
  const { t } = useTranslation()
  const [understood, setUnderstood] = useState(false)
  const close = () => {
    setUnderstood(false)
    onClose()
  }
  return (
    <Modal opened={opened} onClose={close} title={t('register.without.title')} centered>
      <Stack>
        <Text size="sm">{t('register.without.why')}</Text>
        <List size="sm" spacing={6}>
          <List.Item>{t('register.without.approval')}</List.Item>
          <List.Item>{t('register.without.login')}</List.Item>
          <List.Item>{t('register.without.notices')}</List.Item>
        </List>
        <Text size="sm" fw={500}>{t('register.without.haveIt')}</Text>
        <Button component="a" href={botUrl} target="_blank" rel="noopener noreferrer" onClick={close} fullWidth>
          {t('register.openBot')}
        </Button>
        <Divider />
        <Checkbox label={t('register.without.understand')} checked={understood} onChange={(e) => setUnderstood(e.currentTarget.checked)} />
        <Button variant="default" disabled={!understood} onClick={onManual} fullWidth>
          {t('register.without.continue')}
        </Button>
      </Stack>
    </Modal>
  )
}

/**
 * The form opened on the web, with no phone proven by the bot: the first step is the bot, which confirms the number
 * and gives the same form back with it filled in, so approval then lets the person in at once. People without
 * Telegram can still fill the form here, once they confirm they understand what they lose.
 */
function StartInBot({ botUrl, onManual }: { botUrl: string; onManual(): void }) {
  const { t } = useTranslation()
  const [asking, { open, close }] = useDisclosure(false)
  return (
    <Stack maw={520} data-testid="start-in-bot">
      <Text>{t('register.startInBot')}</Text>
      <Button component="a" href={botUrl} target="_blank" rel="noopener noreferrer" w="fit-content">
        {t('register.openBot')}
      </Button>
      <Text size="sm" c="dimmed">
        {t('register.qrHint')}
      </Text>
      <QrLink url={botUrl} />
      <Anchor component="button" type="button" size="sm" onClick={open} w="fit-content">
        {t('register.noTelegram')}
      </Anchor>
      <WithoutTelegram opened={asking} botUrl={botUrl} onClose={close} onManual={onManual} />
    </Stack>
  )
}

function LinkExpired({ botUrl, inTelegram }: { botUrl: string; inTelegram: boolean }) {
  const { t } = useTranslation()
  if (inTelegram)
    return (
      <Alert color="orange">
        <Stack gap="xs">
          <Text size="sm">{t('register.linkExpiredTelegram')}</Text>
          <Button onClick={() => telegramPost('web_app_close')} size="xs" w="fit-content">
            {t('register.backToChat')}
          </Button>
        </Stack>
      </Alert>
    )
  return (
    <Alert color="orange">
      <Stack gap="xs">
        <Text size="sm">{t('register.linkExpired')}</Text>
        <Button component="a" href={botUrl} target="_blank" rel="noopener noreferrer" size="xs" w="fit-content">
          {t('register.openBot')}
        </Button>
      </Stack>
    </Alert>
  )
}

export function RegisterPage() {
  const { t, i18n } = useTranslation()
  const location = useLocation()
  const navigate = useNavigate()
  const options = useRegisterOptions()
  const site = useSite()
  const register = useRegister()
  const text = useLocalized()
  // The token is read once and taken out of the address bar, so it is not
  // kept in history or shared by copying the URL.
  const [token] = useState(() => tokenFromHash(location.hash))
  // Opened from the bot's button as a Telegram Mini App: Telegram's signed
  // launch data names the account the bot gave the proven phone to.
  const [tg] = useState(() => telegramLaunch())
  const [proof] = useState<PhoneProof | null>(() => (token !== null ? { token } : tg ? { initData: tg.initData } : null))
  const prefill = usePrefill(proof)
  // When the server refused the token on submit (it expired meanwhile); a proof fetched later replaces it.
  const [refusedAt, setRefusedAt] = useState<number | null>(null)
  const dropped = refusedAt !== null && !(prefill.isSuccess && prefill.dataUpdatedAt > refusedAt)
  // Chose to fill the form here instead of starting in the bot: a step of its own, so back returns to the bot's.
  const manual = (location.state as { manual?: boolean } | null)?.manual === true
  const fillHere = () => void navigate(location.pathname + location.search, { state: { manual: true } })
  // What the person typed; null while they have not touched the field.
  const [ownPhone, setOwnPhone] = useState<string | null>(null)
  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [note, setNote] = useState('')
  const [rows, setRows] = useState<PremiseRow[]>([{ key: 0, premiseId: null, statusId: null }])
  const [nextKey, setNextKey] = useState(1)
  const setRow = (key: number, patch: Partial<PremiseRow>) =>
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)))
  const addRow = () => {
    setRows((rs) => [...rs, { key: nextKey, premiseId: null, statusId: null }])
    setNextKey((k) => k + 1)
  }
  const removeRow = (key: number) => setRows((rs) => rs.filter((r) => r.key !== key))
  const [consent, setConsent] = useState(false)
  const [age, setAge] = useState(false)
  const terms = useRegistrationConsent(i18n.language)
  const needed = terms.data?.needed === true
  const minAge = needed ? (terms.data?.minAge ?? 0) : 0
  const { message, fields } = useApiErrors(isTokenInvalid(register.error) ? null : register.error)

  useEffect(() => {
    if (tg) {
      telegramPost('web_app_ready')
      telegramPost('web_app_expand')
    }
  }, [tg])
  useEffect(() => {
    if (location.hash) void navigate({ pathname: location.pathname, search: location.search }, { replace: true })
  }, [location.hash, location.pathname, location.search, navigate])
  const expired = prefill.isError || dropped
  // A form opened from a join request (Guard Mode).
  const joining = tg !== null && token === null && new URLSearchParams(tg.initData).has('chat_join_request_query_id')
  // Inside Telegram, a number typed by hand proves nothing and leaves the account unlinked: whoever has no proven
  // number (none yet, or the bot's link expired) shares it from here instead.
  const inTelegram = tg !== null && token === null
  const [sharingSince, setSharingSince] = useState<number | null>(null)
  const [shareTimedOut, setShareTimedOut] = useState(false)
  const canShare = inTelegram && (prefill.isError || dropped) && !shareTimedOut
  const { refetch } = prefill
  // The number came once the prefill answered after the share began (an earlier answer may be a link that expired).
  const shared = sharingSince !== null && prefill.isSuccess && prefill.dataUpdatedAt > sharingSince
  useEffect(() => {
    if (sharingSince === null || shared || shareTimedOut) return
    const id = setInterval(() => {
      if (Date.now() - sharingSince > shareWait) setShareTimedOut(true)
      else void refetch()
    }, sharePoll)
    return () => clearInterval(id)
  }, [sharingSince, shared, shareTimedOut, refetch])
  // Telegram answers the request with phone_requested: "sent" (the contact went to the bot) or "cancelled".
  const [shareCancelled, setShareCancelled] = useState(false)
  useEffect(() => {
    if (!inTelegram) return
    return onTelegramEvent('phone_requested', (data) => {
      const status = (data as { status?: string } | null)?.status
      if (status === 'cancelled') {
        setSharingSince(null)
        setShareCancelled(true)
      } else if (status === 'sent') void refetch()
    })
  }, [inTelegram, refetch])
  const share = () => {
    telegramPost('web_app_request_phone')
    setShareCancelled(false)
    setSharingSince(Date.now())
  }
  const locked = proof !== null && prefill.isSuccess && !dropped
  const phone = locked ? prefill.data.phone : (ownPhone ?? prefill.data?.phone ?? '')
  const setPhone = setOwnPhone

  const submit = useOnce(() =>
    register.mutateAsync({
      phone: phone.trim(),
      firstName: firstName.trim(),
      lastName: lastName.trim(),
      ...(note.trim() ? { note: note.trim() } : {}),
      premises: rows.map((r) => ({ premiseId: r.premiseId ?? 0, statusId: Number(r.statusId) })),
      consent,
      ...(needed && terms.data?.documentId ? { consentDocumentId: terms.data.documentId } : {}),
      ...(minAge > 0 ? { ageConfirmed: age } : {}),
      locale: i18n.language,
      ...(locked && proof !== null ? proof : {}),
    }).catch((err: unknown) => {
      if (isTokenInvalid(err)) setRefusedAt(Date.now())
      // The consent text changed while the form was open: show the new one, ask again.
      if (err instanceof ApiError && err.fields.consent === 'outdated') {
        setConsent(false)
        void terms.refetch()
      }
      throw err
    }),
  )

  const body = () => {
    if (options.isPending || terms.isPending || (proof !== null && prefill.isPending) || (proof === null && site.isPending)) return <Loader />
    if (options.isError || terms.isError) return <Alert color="red">{t('errors.unknown')}</Alert>
    const { houses, statuses } = options.data
    if (houses.length === 0 || statuses.length === 0) return <Alert>{t('register.unavailable')}</Alert>
    if (proof === null && !manual && site.data?.botUrl) return <StartInBot botUrl={site.data.botUrl} onManual={fillHere} />
    if (register.isSuccess) return <Done botUrl={site.data?.botUrl ?? ''} inTelegram={tg !== null && locked} joining={joining} />
    const chosen = rows.map((r) => r.premiseId)
    const rowsComplete = rows.every((r, i) => r.premiseId && r.statusId && chosen.indexOf(r.premiseId) === i)
    const complete = phone.trim() && firstName.trim() && lastName.trim() && rowsComplete && consent && (minAge === 0 || age)
    const statusData = statuses.map((s) => ({ value: String(s.id), label: text(s.names) || s.code }))
    const onSubmit = (e: FormEvent) => {
      e.preventDefault()
      if (complete) submit()
    }
    return (
      <form onSubmit={onSubmit}>
        <Stack maw={520}>
          <Text c="dimmed">{t('register.intro')}</Text>
          {canShare && <SharePhone waiting={sharingSince !== null} cancelled={shareCancelled} onShare={share} />}
          {expired && !canShare && <LinkExpired botUrl={site.data?.botUrl ?? ''} inTelegram={tg !== null && token === null} />}
          <TextInput label={t('register.phone')} placeholder={t('login.phonePlaceholder')} type="tel" autoComplete="tel"
            value={phone} onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone}
            readOnly={locked || inTelegram} description={locked ? t('register.phoneConfirmed') : undefined} />
          <TextInput label={t('register.firstName')} autoComplete="given-name" value={firstName}
            onChange={(e) => setFirstName(e.currentTarget.value)} error={fields.firstName} />
          <TextInput label={t('register.lastName')} autoComplete="family-name" value={lastName}
            onChange={(e) => setLastName(e.currentTarget.value)} error={fields.lastName} />
          {rows.map((r, i) => {
            const n = i + 1
            // A premise already on an earlier row is flagged here, before the server would.
            const repeated = r.premiseId !== null && chosen.indexOf(r.premiseId) !== i
            return (
              <Stack key={r.key} gap="xs">
                <Group align="flex-end" gap="xs" wrap="nowrap">
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <PremisePicker label={i === 0 ? t('register.apartment') : t('register.premiseN', { n })}
                      placeholder={t('register.apartmentPlaceholder')} description={i === 0 ? t('register.apartmentHint') : undefined}
                      value={r.premiseId} onChange={(id) => setRow(r.key, { premiseId: id })} search={searchPublicPremises}
                      error={repeated ? t('register.duplicatePremise') : (fields[`premises.${i}.premiseId`] ?? (i === 0 ? fields.premises : undefined))} />
                  </div>
                  {i > 0 && (
                    <ActionIcon variant="subtle" color="gray" size="lg" mb={4} onClick={() => removeRow(r.key)}
                      aria-label={t('register.removePremise', { n })}>
                      <IconX size={18} />
                    </ActionIcon>
                  )}
                </Group>
                <Select label={i === 0 ? t('register.status') : t('register.statusN', { n })} data={statusData}
                  value={r.statusId} onChange={(v) => setRow(r.key, { statusId: v })} error={fields[`premises.${i}.statusId`]}
                  allowDeselect={false} />
              </Stack>
            )
          })}
          {rows.length < maxPremises && (
            <Stack gap={4}>
              <Button variant="light" leftSection={<IconPlus size={16} />} onClick={addRow} w="fit-content">
                {t('register.addPremise')}
              </Button>
              <Text size="xs" c="dimmed">{t('register.addPremiseHint')}</Text>
            </Stack>
          )}
          <Textarea label={t('register.note')} description={t('register.noteHint', { max: maxNote })} autosize minRows={2} maxRows={6}
            maxLength={maxNote} value={note} onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} />
          {needed && terms.data?.html ? (
            <>
              <Text fw={500} size="sm">{t('register.consentTitle')}</Text>
              <Paper withBorder p="sm">
                <ScrollArea.Autosize mah={220} type="auto">
                  <RenderedPage html={terms.data.html} />
                </ScrollArea.Autosize>
              </Paper>
              <Checkbox label={t('register.consentAgree')} checked={consent} onChange={(e) => setConsent(e.currentTarget.checked)}
                error={fields.consent} />
              {minAge > 0 && (
                <Checkbox label={t('register.age', { age: minAge })} checked={age} onChange={(e) => setAge(e.currentTarget.checked)}
                  error={fields.age} />
              )}
              <Anchor href={terms.data.policyUrl} target="_blank" rel="noopener noreferrer" size="sm" w="fit-content">
                {t('register.policy')}
              </Anchor>
            </>
          ) : (
            <Checkbox label={t('register.consent')} checked={consent} onChange={(e) => setConsent(e.currentTarget.checked)} error={fields.consent} />
          )}
          {message && <Alert color="red">{message}</Alert>}
          <Button type="submit" loading={register.isPending} disabled={!complete}>
            {t('register.submit')}
          </Button>
        </Stack>
      </form>
    )
  }

  return <PageShell title={t('register.title')}>{body()}</PageShell>
}
