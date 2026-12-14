import { Stack, Text, Title } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { useTranslation } from 'react-i18next'
import { useMyModules } from '../../api/modules'
import { useMe } from '../../api/public'
import { visibleCards } from '../../cabinet/homeCards'
import { InstallReminder } from './InstallCard'

/** The cabinet's index page: a greeting, then the registered home cards in order. */
export function CabinetHome() {
  const { t } = useTranslation()
  const me = useMe().data
  const name = me?.firstName.trim()
  const modules = useMyModules().data?.map((m) => m.code) ?? []
  const cards = visibleCards({ modules, resident: !!me?.resident })
  // Wide screens have the sidebar entry instead (CabinetLayout).
  const wide = useMediaQuery('(min-width: 48em)', false, { getInitialValueInEffect: false })
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">
          {name ? t('cabinet.home.greeting', { name }) : t('cabinet.home.greetingNoName')}
        </Title>
        <Text c="dimmed">{t('cabinet.home.subtitle')}</Text>
      </Stack>
      {cards.map(({ key, Component }) => (
        <Component key={key} />
      ))}
      {!wide && <InstallReminder />}
    </Stack>
  )
}
