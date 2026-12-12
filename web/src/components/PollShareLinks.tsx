import { Button, CopyButton, Menu } from '@mantine/core'
import { IconBrandTelegram, IconCheck, IconLink, IconWorld } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSite } from '../api/public'

/**
 * "Copy link" for a published poll of either kind: the bot's deep link (it opens the poll in Telegram; for an
 * advanced poll, a one-time sign-in link to the cabinet) and the cabinet address.
 */
export function PollShareLinks({ start, path }: { start: string; path: string }) {
  const { t } = useTranslation()
  const bot = useSite().data?.botUrl
  const cabinet = window.location.origin + path
  const item = (value: string, icon: React.ReactNode, label: string) => (
    <CopyButton value={value} timeout={1500}>
      {({ copied, copy }) => (
        <Menu.Item leftSection={copied ? <IconCheck size={16} /> : icon} onClick={copy} closeMenuOnClick={false}>
          {copied ? t('common.copied') : label}
        </Menu.Item>
      )}
    </CopyButton>
  )
  return (
    <Menu position="bottom-end" width={260}>
      <Menu.Target>
        <Button variant="light" size="xs" leftSection={<IconLink size={16} />}>{t('admin.polls.share.button')}</Button>
      </Menu.Target>
      <Menu.Dropdown>
        {bot && item(`${bot}?start=${start}`, <IconBrandTelegram size={16} />, t('admin.polls.share.bot'))}
        {item(cabinet, <IconWorld size={16} />, t('admin.polls.share.cabinet'))}
      </Menu.Dropdown>
    </Menu>
  )
}
