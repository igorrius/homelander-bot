import { ActionIcon, Tooltip } from '@mantine/core'
import { IconHelp } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import { helpTarget, helpUrl } from '../lib/help'

/**
 * The "?" in the header of the panel and the cabinet: opens, in a new tab, the
 * part of the documentation about the current screen, in the interface's
 * language. Nothing on a screen without one.
 */
export function HelpButton() {
  const { t, i18n } = useTranslation()
  const { pathname, search } = useLocation()
  const target = helpTarget(pathname, search)
  if (!target) return null
  const label = t('help.open')
  return (
    <Tooltip label={label}>
      <ActionIcon component="a" href={helpUrl(target, i18n.language)} target="_blank" rel="noopener"
        variant="default" size={30} aria-label={label} data-testid="help-button">
        <IconHelp size={18} stroke={1.6} />
      </ActionIcon>
    </Tooltip>
  )
}
