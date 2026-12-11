import { Alert, Button, Card, Checkbox, Group, Loader, Select, Stack, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconLanguage, IconWorld } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useAdminSite, useSaveSite } from '../../api/admin'
import type { Locale, Site } from '../../api/types'
import { PageHeader } from '../../components/PageHeader'
import { supportedLocales } from '../../i18n'
import { errorText, useApiErrors } from '../../lib/errors'
import { enabledLocales, useLanguageName } from '../../lib/languages'
import { LanguagePacksCard } from './LanguagePacksCard'

/** Which languages the community uses and its default one: they apply to the whole system. */
function LanguagesCard({ site }: { site: Site }) {
  const { t } = useTranslation()
  const save = useSaveSite()
  const languageName = useLanguageName()
  const available = site.availableLanguages?.length ? site.availableLanguages : [...supportedLocales]
  const [languages, setLanguages] = useState<Locale[]>(enabledLocales(site.languages))
  const [defaultLocale, setDefaultLocale] = useState<Locale>(site.defaultLocale)
  const { message, fields } = useApiErrors(save.error)
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    // The site settings are saved as a whole: the texts and cards go back as they are.
    save.mutate(
      { communityName: site.communityName, welcomeText: site.welcomeText, defaultLocale, languages, homeItems: site.homeItems ?? [] },
      { onSuccess: () => notifications.show({ message: t('common.saved'), color: 'green' }) },
    )
  }
  return (
    <form onSubmit={onSubmit}>
      <Card withBorder radius="md">
        <Stack>
          <Group gap="xs"><IconWorld size={18} /><Title order={3} size="h5">{t('admin.languages.communityTitle')}</Title></Group>
          <Checkbox.Group label={t('admin.site.languages')} description={t('admin.site.languagesHint')} error={fields.languages}
            value={languages} onChange={(v) => setLanguages(available.filter((l) => v.includes(l) || l === defaultLocale))}>
            <Group mt="xs">
              {available.map((l) => (
                <Checkbox key={l} value={l} label={languageName(l)} disabled={l === defaultLocale} />
              ))}
            </Group>
          </Checkbox.Group>
          <Select label={t('admin.site.defaultLocale')} description={t('admin.languages.defaultHint')} value={defaultLocale}
            onChange={(v) => v && setDefaultLocale(v as Locale)} allowDeselect={false}
            data={languages.map((l) => ({ value: l, label: languageName(l) }))} error={fields.defaultLocale} w={260} />
          {message && <Alert color="red">{message}</Alert>}
          <Group>
            <Button type="submit" loading={save.isPending}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </Card>
    </form>
  )
}

/** Community → Languages: the community's languages and the language packs added to it. */
export function LanguagesPage() {
  const { t } = useTranslation()
  const site = useAdminSite()
  return (
    <Stack maw={760}>
      <PageHeader icon={IconLanguage} title={t('admin.languages.pageTitle')} description={t('admin.languages.pageDescription')} />
      {site.isPending ? (
        <Loader />
      ) : site.isError ? (
        <Alert color="red">{errorText(t, site.error)}</Alert>
      ) : (
        <>
          <LanguagesCard key={site.dataUpdatedAt} site={site.data} />
          <LanguagePacksCard enabled={site.data.languages ?? []} />
        </>
      )}
    </Stack>
  )
}
