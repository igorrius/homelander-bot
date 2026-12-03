import { Alert, Anchor, Button, Checkbox, Loader, Paper, ScrollArea, Select, Stack, Text, TextInput, Title } from '@mantine/core'
import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'
import { ApiError } from '../api/client'
import { searchPublicPremises, usePrefill, useRegister, useRegisterOptions, useRegistrationConsent, useSite } from '../api/public'
import { PageShell } from '../components/PageShell'
import { QrLink } from '../components/QrLink'
import { PremisePicker } from '../components/PremisePicker'
import { RenderedPage } from '../components/RenderedPage'
import { useApiErrors } from '../lib/errors'
import { useLocalized } from '../lib/localized'
import { useOnce } from '../lib/useOnce'

function Done({ botUrl }: { botUrl: string }) {
  const { t } = useTranslation()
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

const isTokenInvalid = (err: unknown) => err instanceof ApiError && err.code === 'token_invalid'

function LinkExpired({ botUrl }: { botUrl: string }) {
  const { t } = useTranslation()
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
  const prefill = usePrefill(token)
  // Set when the server refused the token on submit (it expired meanwhile).
  const [dropped, setDropped] = useState(false)
  // What the person typed; null while they have not touched the field.
  const [ownPhone, setOwnPhone] = useState<string | null>(null)
  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [premiseId, setPremiseId] = useState<number | null>(null)
  const [statusId, setStatusId] = useState<string | null>(null)
  const [consent, setConsent] = useState(false)
  const [age, setAge] = useState(false)
  const terms = useRegistrationConsent(i18n.language)
  const needed = terms.data?.needed === true
  const minAge = needed ? (terms.data?.minAge ?? 0) : 0
  const { message, fields } = useApiErrors(isTokenInvalid(register.error) ? null : register.error)

  useEffect(() => {
    if (location.hash) void navigate({ pathname: location.pathname, search: location.search }, { replace: true })
  }, [location.hash, location.pathname, location.search, navigate])
  const expired = prefill.isError || dropped
  const locked = token !== null && prefill.isSuccess && !dropped
  const phone = locked ? prefill.data.phone : (ownPhone ?? prefill.data?.phone ?? '')
  const setPhone = setOwnPhone

  const submit = useOnce(() =>
    register.mutateAsync({
      phone: phone.trim(),
      firstName: firstName.trim(),
      lastName: lastName.trim(),
      premiseId: premiseId ?? 0,
      statusId: Number(statusId),
      consent,
      ...(needed && terms.data?.documentId ? { consentDocumentId: terms.data.documentId } : {}),
      ...(minAge > 0 ? { ageConfirmed: age } : {}),
      locale: i18n.language,
      ...(locked && token !== null ? { token } : {}),
    }).catch((err: unknown) => {
      if (isTokenInvalid(err)) setDropped(true)
      // The consent text changed while the form was open: show the new one, ask again.
      if (err instanceof ApiError && err.fields.consent === 'outdated') {
        setConsent(false)
        void terms.refetch()
      }
      throw err
    }),
  )

  const body = () => {
    if (options.isPending || terms.isPending || (token !== null && prefill.isPending)) return <Loader />
    if (options.isError || terms.isError) return <Alert color="red">{t('errors.unknown')}</Alert>
    const { houses, statuses } = options.data
    if (houses.length === 0 || statuses.length === 0) return <Alert>{t('register.unavailable')}</Alert>
    if (register.isSuccess) return <Done botUrl={site.data?.botUrl ?? ''} />
    const complete = phone.trim() && firstName.trim() && lastName.trim() && premiseId && statusId && consent && (minAge === 0 || age)
    const onSubmit = (e: FormEvent) => {
      e.preventDefault()
      if (complete) submit()
    }
    return (
      <form onSubmit={onSubmit}>
        <Stack maw={520}>
          <Text c="dimmed">{t('register.intro')}</Text>
          {expired && <LinkExpired botUrl={site.data?.botUrl ?? ''} />}
          <TextInput label={t('register.phone')} placeholder={t('login.phonePlaceholder')} type="tel" autoComplete="tel"
            value={phone} onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone}
            readOnly={locked} description={locked ? t('register.phoneConfirmed') : undefined} />
          <TextInput label={t('register.firstName')} autoComplete="given-name" value={firstName}
            onChange={(e) => setFirstName(e.currentTarget.value)} error={fields.firstName} />
          <TextInput label={t('register.lastName')} autoComplete="family-name" value={lastName}
            onChange={(e) => setLastName(e.currentTarget.value)} error={fields.lastName} />
          <PremisePicker label={t('register.apartment')} placeholder={t('register.apartmentPlaceholder')}
            description={t('register.apartmentHint')} value={premiseId} onChange={(id) => setPremiseId(id)}
            search={searchPublicPremises} error={fields.premiseId} />
          <Select label={t('register.status')} data={statuses.map((s) => ({ value: String(s.id), label: text(s.names) || s.code }))}
            value={statusId} onChange={setStatusId} error={fields.statusId} allowDeselect={false} />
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
