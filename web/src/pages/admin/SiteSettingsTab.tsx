import { Alert, Code, Loader, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { useSaveSiteSettings, useSiteSettings } from '../../api/admin'
import { errorText } from '../../lib/errors'
import { SettingsForm } from './ModuleSettingsForm'

/** The published site's own settings: the form its homelander.json describes. */
export function SiteSettingsTab() {
  const { t } = useTranslation()
  const q = useSiteSettings()
  const save = useSaveSiteSettings()
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const v = q.data
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('admin.site.settings.hint')}</Text>
      {!v.published || v.fields.length === 0 ? (
        <Alert color="gray" variant="light">
          {t(v.published ? 'admin.site.settings.none' : 'admin.site.settings.notPublished')} <Code>homelander.json</Code>
        </Alert>
      ) : (
        <SettingsForm key={JSON.stringify(v.fields)} fields={v.fields} saved={v.values} pending={save.isPending} error={save.error}
          onSave={(values, done) => save.mutate({ values }, { onSuccess: (next) => done(next.values) })} />
      )}
    </Stack>
  )
}
