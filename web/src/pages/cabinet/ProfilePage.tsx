import { Card, Group, NavLink, Stack, Title } from '@mantine/core'
import { IconChevronRight, IconKey, IconShieldLock, IconUserCircle } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ProfileDetails } from './ProfileCard'

/** The resident's Profile: their details, and the ways to their consents and API tokens. */
export function ProfilePage() {
  const { t } = useTranslation()
  const links = [
    { to: '/my/privacy', icon: IconShieldLock, label: t('myPrivacy.title'), hint: t('cabinet.profile.privacyHint'), testId: 'my-privacy-link' },
    { to: '/my/tokens', icon: IconKey, label: t('myTokens.title'), hint: t('cabinet.profile.tokensHint'), testId: 'my-tokens-link' },
  ]
  return (
    <Stack gap="lg">
      <Group gap="sm">
        <IconUserCircle size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
        <Title order={1} size="h2">{t('cabinet.profile.title')}</Title>
      </Group>
      <ProfileDetails />
      <Card p={0}>
        {links.map((l) => (
          <NavLink key={l.to} component={Link} to={l.to} label={l.label} description={l.hint} data-testid={l.testId} py="sm"
            leftSection={<l.icon size={20} stroke={1.6} color="var(--mantine-color-teal-filled)" />}
            rightSection={<IconChevronRight size={16} color="var(--mantine-color-dimmed)" />} />
        ))}
      </Card>
    </Stack>
  )
}
