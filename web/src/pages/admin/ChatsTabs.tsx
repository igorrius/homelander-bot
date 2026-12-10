import { Group, Tabs } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'
import { useSummary } from '../../api/admin'
import { CountBadge } from '../../components/CountBadge'
import { useIsAdmin } from '../../lib/roles'

/** Switches between the chats list and the labels list; the chats tab counts the new chats that wait for an admin. */
export function ChatsTabs() {
  const { t } = useTranslation()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const newChats = useSummary().data?.newChats ?? 0
  const value = pathname.startsWith('/admin/chats/labels') ? 'labels' : 'chats'
  const isAdmin = useIsAdmin() // labels are an admin's
  return (
    <Tabs value={value} onChange={(v) => void navigate(v === 'labels' ? '/admin/chats/labels' : '/admin/chats')}>
      <Tabs.List>
        <Tabs.Tab value="chats">
          <Group gap={6} wrap="nowrap">
            {t('admin.chats.tabs.chats')}
            {newChats > 0 && <CountBadge size="sm" color="yellow" variant="filled" n={newChats} data-testid="chats-new-count" />}
          </Group>
        </Tabs.Tab>
        {isAdmin && <Tabs.Tab value="labels">{t('admin.chats.tabs.labels')}</Tabs.Tab>}
      </Tabs.List>
    </Tabs>
  )
}
