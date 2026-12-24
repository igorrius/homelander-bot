import { Group, Stack, Title } from '@mantine/core'
import { IconBuildingBank } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useMyMeetings, voteWaits } from '../../../api/meetings'
import { MeetingListCard } from './MyMeetingsPage'

/** General meetings still waiting for the person's vote, on the cabinet home; nothing otherwise. */
export function MeetingsHomeCard() {
  const { t } = useTranslation()
  const waiting = (useMyMeetings().data ?? []).filter((m) => m.votes.some(voteWaits))
  if (waiting.length === 0) return null
  return (
    <Stack gap="sm" data-testid="cabinet-meetings">
      <Group gap="xs" wrap="nowrap">
        <IconBuildingBank size={20} stroke={1.7} color="var(--mantine-color-orange-filled)" aria-hidden />
        <Title order={2} size="h4">{t('meetings.title')}</Title>
      </Group>
      {waiting.map((m) => <MeetingListCard key={m.id} m={m} />)}
    </Stack>
  )
}
