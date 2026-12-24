import { ActionIcon, Alert, Card, Group, Loader, Pagination, Stack, Table, Text, TextInput, Tooltip } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconPrinter, IconSearch } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { sheetURL, useMeetingVoters, votersPage, type Meeting, type MeetingVoter } from '../../../api/meetings'
import { PageLink } from '../../../components/PageLink'
import { formatArea } from '../../../lib/area'
import { premiseLabel } from '../../../lib/premises'
import { errorText } from '../../../lib/errors'

/** Who votes, with the weight of each vote and a filled-in sheet to print. */
export function VotersTab({ m }: { m: Meeting }) {
  const { t, i18n } = useTranslation()
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const [search] = useDebouncedValue(q.trim(), 300)
  const list = useMeetingVoters(m.id, search, page)
  const lang = i18n.language
  const items = list.data?.items ?? []
  const houses = new Set(items.map((v) => v.house)).size > 1
  const place = (v: MeetingVoter) => `${houses && v.house ? `${v.house}, ` : ''}${premiseLabel(t, v)}`
  const print = (v: MeetingVoter) => (
    <Tooltip label={t('meetings.voters.sheet')}>
      <ActionIcon variant="subtle" component="a" href={sheetURL(m.id, lang, v.ownershipId)} target="_blank" rel="noopener" aria-label={t('meetings.voters.sheet')}>
        <IconPrinter size={16} />
      </ActionIcon>
    </Tooltip>
  )
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t(m.trial ? 'meetings.trial.voters' : m.state === 'draft' ? 'meetings.voters.live' : 'meetings.voters.frozen')}</Text>
      <TextInput value={q} onChange={(e) => { setQ(e.currentTarget.value); setPage(1) }} leftSection={<IconSearch size={16} />} maw={360}
        placeholder={t('meetings.voters.search')} aria-label={t('meetings.voters.search')} />
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data && items.length === 0 && <Card withBorder><Text size="sm" c="dimmed">{t(search ? 'meetings.voters.notFound' : m.trial ? 'meetings.issue.trial_nobody' : 'meetings.voters.none')}</Text></Card>}
      {items.length > 0 && (
        <Card withBorder p={0} hiddenFrom="sm">
          <Stack gap={0}>
            {items.map((v, i) => (
              <Group key={v.ownershipId} justify="space-between" wrap="nowrap" px="md" py="sm"
                style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
                <Stack gap={2} style={{ minWidth: 0 }}>
                  {m.trial ? <Text size="sm">{place(v)}</Text> : <PageLink to={`/admin/premises/${v.premiseId}`} size="sm">{place(v)}</PageLink>}
                  <Text size="sm">{v.owner}</Text>
                  {v.rep && <Text size="xs" c="dimmed">{t('meetings.voters.rep', { name: v.rep })}</Text>}
                </Stack>
                <Group gap="xs" wrap="nowrap">
                  <Stack gap={2} align="flex-end">
                    <Text size="sm" fw={500} style={{ whiteSpace: 'nowrap' }}>{formatArea(v.weight || null, lang)}</Text>
                    <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }}>{t('meetings.voters.share')} {v.share}</Text>
                  </Stack>
                  {print(v)}
                </Group>
              </Group>
            ))}
          </Stack>
        </Card>
      )}
      {items.length > 0 && (
        <Card withBorder p={0} visibleFrom="sm">
          <Table.ScrollContainer minWidth={620}>
            <Table verticalSpacing="xs">
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('meetings.voters.premise')}</Table.Th>
                  <Table.Th>{t('meetings.voters.owner')}</Table.Th>
                  <Table.Th ta="right">{t('meetings.voters.area')}</Table.Th>
                  <Table.Th ta="right">{t('meetings.voters.share')}</Table.Th>
                  <Table.Th ta="right">{t('meetings.voters.weight')}</Table.Th>
                  <Table.Th w={52} />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {items.map((v) => (
                  <Table.Tr key={v.ownershipId}>
                    <Table.Td style={{ whiteSpace: 'nowrap' }}>
                      {m.trial ? <Text size="sm">{place(v)}</Text> : <PageLink to={`/admin/premises/${v.premiseId}`} size="sm">{place(v)}</PageLink>}
                    </Table.Td>
                    <Table.Td>
                      <Text size="sm">{v.owner}</Text>
                      {v.rep && <Text size="xs" c="dimmed">{t('meetings.voters.rep', { name: v.rep })}</Text>}
                    </Table.Td>
                    <Table.Td ta="right"><Text size="sm">{formatArea(v.area || null, lang)}</Text></Table.Td>
                    <Table.Td ta="right"><Text size="sm">{v.share}</Text></Table.Td>
                    <Table.Td ta="right"><Text size="sm" fw={500}>{formatArea(v.weight || null, lang)}</Text></Table.Td>
                    <Table.Td>
                      {print(v)}
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      {list.data && list.data.total > votersPage && (
        <Group justify="center"><Pagination value={page} onChange={setPage} total={Math.ceil(list.data.total / votersPage)} /></Group>
      )}
    </Stack>
  )
}
