import { Button, Card, Divider, Group, NavLink, Stack, Text, ThemeIcon } from '@mantine/core'
import { IconDeviceMobileDown, IconShare2 } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'
import { useInstall, type Install } from '../../lib/pwa'

/** Suggests installing the cabinet as an app; hidden when it cannot be, already is, or was dismissed. */
export function InstallCard() {
  const { t } = useTranslation()
  const { mode, dismissed, install, dismiss } = useInstall()
  if (!mode || dismissed) return null
  const Icon = mode === 'ios' ? IconShare2 : IconDeviceMobileDown
  return (
    <Card bg="var(--mantine-primary-color-light)" style={{ borderColor: 'transparent' }}>
      <Group wrap="nowrap" align="flex-start" gap="md">
        <ThemeIcon size={44} radius="md" variant="filled">
          <Icon size={24} stroke={1.7} />
        </ThemeIcon>
        <Stack gap={4} style={{ flex: 1, minWidth: 0 }}>
          <Text fw={650}>{t('cabinet.install.title')}</Text>
          <Text size="sm">{mode === 'ios' ? t('cabinet.install.iosText') : t('cabinet.install.text')}</Text>
          <Group gap="xs" mt={8}>
            {mode === 'prompt' && (
              <Button size="xs" onClick={() => void install()}>
                {t('cabinet.install.button')}
              </Button>
            )}
            <Button size="xs" variant="subtle" color="gray" onClick={dismiss}>
              {t('cabinet.install.later')}
            </Button>
          </Group>
        </Stack>
      </Group>
    </Card>
  )
}

/** Installs at once where the browser can; on iOS brings the card with the steps back on the home page. */
function useReinstall(i: Install) {
  const navigate = useNavigate()
  const { pathname } = useLocation()
  return () => {
    if (i.mode === 'prompt') {
      void i.install()
      return
    }
    i.restore()
    if (pathname !== '/my') void navigate('/my')
  }
}

/**
 * The way back to the install offer once its card was closed: the last entry
 * of the cabinet sidebar, set apart by a line.
 */
export function InstallNavLink() {
  const { t } = useTranslation()
  const i = useInstall()
  const reinstall = useReinstall(i)
  if (!i.mode || !i.dismissed) return null
  return (
    <>
      <Divider my="sm" />
      <NavLink label={t('cabinet.install.title')} leftSection={<IconDeviceMobileDown size={18} stroke={1.6} />} onClick={reinstall} />
    </>
  )
}

/** The same way back on phones, which have no sidebar: a quiet button at the end of the home page. */
export function InstallReminder() {
  const { t } = useTranslation()
  const i = useInstall()
  const reinstall = useReinstall(i)
  if (!i.mode || !i.dismissed) return null
  return (
    <Group justify="center">
      <Button variant="subtle" size="sm" leftSection={<IconDeviceMobileDown size={18} stroke={1.6} />} onClick={reinstall}>
        {t('cabinet.install.title')}
      </Button>
    </Group>
  )
}
