import { Alert, Button, Card, Group, Loader, Select, Stack, Switch, Text } from '@mantine/core'
import { IconSettings } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type ProjectSettings, useProjectSettings, useSaveProjectSettings } from '../../../api/projects'
import { BackLink } from '../../../components/BackLink'
import { PageHeader } from '../../../components/PageHeader'
import { errorText, useApiErrors } from '../../../lib/errors'
import { formatMoney } from '../../../lib/money'
import { ModuleGate } from '../ModuleOff'

/** Currencies offered first; any other three-letter code can be typed. */
const common = ['UAH', 'EUR', 'USD', 'PLN', 'GBP', 'CZK', 'MDL', 'GEL']

function Form({ settings }: { settings: ProjectSettings }) {
  const { t, i18n } = useTranslation()
  const save = useSaveProjectSettings()
  const saved = settings.currency
  const [currency, setCurrency] = useState(saved)
  const [balanceAllowed, setBalanceAllowed] = useState(settings.balanceAllowed)
  const [search, setSearch] = useState('')
  const { message, fields } = useApiErrors(save.error)
  const typed = search.trim().toUpperCase()
  const data = [...new Set([...common, saved, ...(/^[A-Z]{3}$/.test(typed) ? [typed] : [])])]
  return (
    <Card withBorder maw={560}>
      <Stack gap="sm">
        <Select label={t('admin.projects.currency')} description={t('admin.projects.currencyHint')} data={data} value={currency} searchable
          searchValue={search} onSearchChange={setSearch} allowDeselect={false} maw={240} error={fields.currency}
          onChange={(v) => {
            save.reset()
            setCurrency(v ?? saved)
          }} />
        <Text size="sm" c="dimmed">{t('admin.projects.currencyExample', { amount: formatMoney(1250050, currency, i18n.language) })}</Text>
        <Switch label={t('admin.projects.balanceAllowed')} description={t('admin.projects.balanceAllowedHint')} checked={balanceAllowed}
          onChange={(e) => {
            save.reset()
            setBalanceAllowed(e.currentTarget.checked)
          }} data-testid="balance-allowed" />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !save.isPending && <Text size="sm" c="teal">{t('common.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate({ currency, balanceAllowed })}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** The projects module's settings: the currency amounts are shown in, and whether projects may show their balance. */
export function ProjectsSettings() {
  const { t } = useTranslation()
  const settings = useProjectSettings()
  return (
    <Stack>
      <BackLink to="/admin/modules/projects">{t('admin.projects.back')}</BackLink>
      <PageHeader icon={IconSettings} title={t('admin.projects.settingsTitle')} />
      <ModuleGate code="projects">
        {settings.isPending ? <Loader /> : settings.isError ? <Alert color="red">{errorText(t, settings.error)}</Alert> : <Form settings={settings.data} />}
      </ModuleGate>
    </Stack>
  )
}
