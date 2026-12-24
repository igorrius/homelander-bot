import { Alert, Badge, Card, Group, Loader, Pagination, SegmentedControl, Stack, Text, TextInput } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconSearch } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMeetingTurnout, votersPage, type PremiseTurnout, type TurnoutState } from '../../api/meetings'
import { PageLink } from '../PageLink'
import { formatArea } from '../../lib/area'
import { errorText } from '../../lib/errors'
import { premiseLabel } from '../../lib/premises'

const color: Record<TurnoutState, string> = { full: 'teal', part: 'yellow', none: 'gray' }

/** Which premises took part, never how they voted. mine: for a resident in the cabinet, where the voting's settings decide who sees it.
 * plain: without links to the premises, which a resident can't open and a trial's do not exist. */
export function Turnout({ id, mine = false, plain = mine }: { id: number; mine?: boolean; plain?: boolean }) {
  const { t, i18n } = useTranslation()
  const [q, setQ] = useState('')
  const [state, setState] = useState<TurnoutState | ''>('')
  const [page, setPage] = useState(1)
  const [search] = useDebouncedValue(q.trim(), 300)
  const list = useMeetingTurnout(id, search, state, page, mine)
  const items = list.data?.items ?? []
  const houses = new Set(items.map((p) => p.house)).size > 1
  const label = (p: PremiseTurnout) => `${houses && p.house ? `${p.house}, ` : ''}${premiseLabel(t, p)}`
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('meetings.turnout.hint')}</Text>
      <Group gap="sm">
        <TextInput value={q} onChange={(e) => { setQ(e.currentTarget.value); setPage(1) }} leftSection={<IconSearch size={16} />} w={{ base: '100%', sm: 240 }}
          placeholder={t('meetings.turnout.search')} aria-label={t('meetings.turnout.search')} />
        <SegmentedControl value={state} onChange={(v) => { setState(v as TurnoutState | ''); setPage(1) }} w={{ base: '100%', sm: 'auto' }}
          data={(['', 'full', 'part', 'none'] as const).map((v) => ({ value: v, label: t(`meetings.turnout.${v || 'all'}`) }))} />
      </Group>
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data && items.length === 0 && <Card withBorder><Text size="sm" c="dimmed">{t('meetings.voters.notFound')}</Text></Card>}
      {items.length > 0 && (
        <Card withBorder p={0}>
          {items.map((p, i) => (
            <Group key={p.premiseId} justify="space-between" wrap="nowrap" px="md" py="xs" data-testid={`turnout-${p.number}`}
              style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
              {plain ? <Text size="sm">{label(p)}</Text> : <PageLink to={`/admin/premises/${p.premiseId}`} size="sm">{label(p)}</PageLink>}
              <Group gap="sm" wrap="nowrap">
                <Text size="sm" c="dimmed" style={{ whiteSpace: 'nowrap' }}>
                  {p.state === 'part' ? t('meetings.turnout.partOf', { voted: formatArea(p.voted, i18n.language), area: formatArea(p.area, i18n.language) })
                    : formatArea(p.area || null, i18n.language)}
                </Text>
                <Badge color={color[p.state]} variant="light" tt="none" w={110} style={{ flexShrink: 0 }}>{t(`meetings.turnout.state.${p.state}`)}</Badge>
              </Group>
            </Group>
          ))}
        </Card>
      )}
      {list.data && list.data.total > votersPage && (
        <Group justify="center"><Pagination value={page} onChange={setPage} total={Math.ceil(list.data.total / votersPage)} /></Group>
      )}
    </Stack>
  )
}
