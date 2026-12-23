import {
  Alert, Anchor, Box, Breadcrumbs, Button, Card, Checkbox, Grid, Group, Loader, MultiSelect, NumberInput, Paper, SegmentedControl, Select,
  SimpleGrid, Stack, Text, Textarea, Title,
} from '@mantine/core'
import { useDebouncedValue, useMediaQuery } from '@mantine/hooks'
import { IconAlertTriangle, IconGavel } from '@tabler/icons-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { ApiError } from '../../api/client'
import {
  useIssuePenalty, usePeopleSearch, usePenaltyPerson, usePenaltyPreview, usePenaltySettings, usePersonChats, useRulePages,
  type IssueInput, type PersonHit, type RulePage,
} from '../../api/penalties'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { validDuration } from '../../lib/durations'
import { DurationPicker } from './DurationPicker'
import { ModuleGate } from './ModuleOff'
import { premiseLabel } from '../../lib/premises'

type Kind = IssueInput['kind']
const kinds: Kind[] = ['mute', 'no_media', 'warning', 'kick', 'ban']
const timed = (k: Kind) => k === 'mute' || k === 'no_media' || k === 'ban'
const hitKey = (h: Pick<PersonHit, 'messenger' | 'externalId'>) => `${h.messenger}:${h.externalId}`
const ruleKey = (r: { pageId: number; edition: number; anchor: string }) => `${r.pageId}:${r.edition}:${r.anchor}`
const pageKey = (k: string) => k.slice(0, k.lastIndexOf(':'))

/** The person field: a searchable select over registered users and members seen in chats. */
function PersonPicker({ value, onChange, error }: { value: PersonHit | null; onChange: (h: PersonHit | null) => void; error?: string }) {
  const { t } = useTranslation()
  const [search, setSearch] = useState(value ? value.name : '')
  const [debounced] = useDebouncedValue(search, 250)
  const found = usePeopleSearch(value && search === value.name ? '' : debounced)
  const hits = useMemo(() => {
    const list = found.data?.items ?? []
    return value && !list.some((h) => hitKey(h) === hitKey(value)) ? [value, ...list] : list
  }, [found.data, value])
  const byKey = new Map(hits.map((h) => [hitKey(h), h]))
  const sub = (h: PersonHit) => [
    h.username && `@${h.username}`,
    h.userId ? h.premise && t('admin.penalties.issue.flat', { house: h.house || t('premise.common'), premise: premiseLabel(t, { number: h.premise, type: h.premiseType || 'apartment' }) }) : t('admin.penalties.issue.notRegistered'),
  ].filter(Boolean).join(' · ')
  return (
    <Select label={t('admin.penalties.issue.person')} placeholder={t('admin.penalties.issue.personPlaceholder')} searchable required
      data={hits.map((h) => ({ value: hitKey(h), label: h.name || `@${h.username}` }))} value={value ? hitKey(value) : null}
      searchValue={search} onSearchChange={setSearch} filter={({ options }) => options}
      nothingFoundMessage={debounced.trim().length >= 2 && !found.isFetching ? t('admin.penalties.issue.personNothing') : undefined}
      onChange={(k) => onChange(k ? byKey.get(k) ?? null : null)} error={error} clearable
      renderOption={({ option }) => {
        const h = byKey.get(option.value)
        return (
          <Stack gap={0}>
            <Text size="sm">{option.label}</Text>
            {h && <Text size="xs" c="dimmed">{sub(h)}</Text>}
          </Stack>
        )
      }} />
  )
}

/** What the person will receive, rendered by the server. */
function Preview({ input }: { input: IssueInput | null }) {
  const { t } = useTranslation()
  const [debounced] = useDebouncedValue(input, 400)
  const q = usePenaltyPreview(debounced)
  let body
  if (!input) body = <Text size="sm" c="dimmed">{t('admin.penalties.issue.preview.empty')}</Text>
  else if (q.isPending) body = <Loader size="sm" />
  else if (q.isError) body = <Alert color="red" p="xs">{errorText(t, q.error)}</Alert>
  else {
    body = (
      <Stack gap="sm">
        {q.data.notice === null ? (
          <Text size="sm" c="dimmed">{t('admin.penalties.issue.preview.off')}</Text>
        ) : (
          <>
            <Paper withBorder radius="md" p="sm" bg="var(--mantine-color-default-hover)">
              <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{q.data.notice}</Text>
            </Paper>
            <Text size="xs" c="dimmed">{t('admin.penalties.issue.preview.hint')}</Text>
          </>
        )}
        <Text size="sm">{t('admin.penalties.issue.preview.recent', q.data.recent)}</Text>
      </Stack>
    )
  }
  return (
    <Card withBorder padding="md" data-testid="penalty-preview">
      <Stack gap="sm">
        <Title order={3} size="h5">{t('admin.penalties.issue.preview.title')}</Title>
        {body}
      </Stack>
    </Card>
  )
}

/** The person given in the address (from a person page or a user card), as a picked person. */
function usePrefill(): PersonHit | null | undefined {
  const [params] = useSearchParams()
  const messenger = params.get('messenger') ?? ''
  const externalId = params.get('externalId') ?? ''
  const q = usePenaltyPerson(messenger || 'telegram', externalId)
  if (!externalId) return null
  if (q.isPending) return undefined
  if (q.isError) return null
  const p = q.data.person
  return { messenger: p.messenger, externalId: p.externalId, name: p.name, username: p.username, userId: p.userId, house: '',
    premise: '', premiseType: '', chatIds: p.chats.map((c) => c.chatId) }
}

function IssueForm({ initial }: { initial: PersonHit | null }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const narrow = useMediaQuery('(max-width: 48em)')
  const settings = usePenaltySettings()
  const quick = settings.data?.quickDurations ?? ['1h', '1d', '7d']
  const [person, setPerson] = useState<PersonHit | null>(initial)
  const [kind, setKind] = useState<Kind>('mute')
  const [picked, setDuration] = useState<string | null>(null)
  const duration = picked ?? quick[0] ?? '1d'
  // null until the admin touches the chats: then the chats the person was seen in.
  const [chatIds, setChatIds] = useState<number[] | null>(null)
  const [ruleKeys, setRuleKeys] = useState<string[]>([])
  const [note, setNote] = useState('')
  const [purge, setPurge] = useState(false)
  const [purgeHours, setPurgeHours] = useState<number | string>(6)
  const issue = useIssuePenalty()
  const chats = usePersonChats(person?.messenger ?? 'telegram', person?.externalId ?? '', kind)
  const offered = chats.data?.items ?? []
  const usable = offered.filter((c) => !c.disabledReason).map((c) => c.chatId)
  const chosen = (chatIds ?? offered.filter((c) => c.seen).map((c) => c.chatId)).filter((id) => usable.includes(id))
  const rules = useRulePages(chosen)
  const pages = rules.data?.pages ?? []

  // Items still offered, in page order; all from one page (the first one picked).
  const offeredRules = pages.flatMap((p) => p.items.map((it) => ({ pageId: p.pageId, edition: p.edition, anchor: it.anchor })))
  const valid = offeredRules.filter((r) => ruleKeys.includes(ruleKey(r)))
  const onPage = valid.length > 0 ? valid.filter((r) => pageKey(ruleKey(r)) === pageKey(ruleKey(valid[0]))) : []
  const ruleRef = onPage.length > 0
    ? { pageId: onPage[0].pageId, edition: onPage[0].edition, anchors: onPage.map((r) => r.anchor) }
    : null

  const durationOK = !timed(kind) || duration === 'forever' || validDuration(duration)
  const hours = typeof purgeHours === 'number' ? purgeHours : Number(purgeHours)
  const purging = purge && kind !== 'ban' // a ban deletes the last 48 hours anyway
  const purgeOK = !purging || (Number.isInteger(hours) && hours >= 1 && hours <= 48)
  const input: IssueInput | null = person && chosen.length > 0 ? {
    kind, messenger: person.messenger, externalId: person.externalId, name: person.name, username: person.username, chatIds: chosen,
    duration: timed(kind) ? duration : '', rule: ruleRef, note: note.trim(), purgeHours: purging ? hours : 0,
  } : null
  const ready = input !== null && durationOK && purgeOK

  const err = issue.error instanceof ApiError ? issue.error : null
  const fieldError = (f: string) => err?.fields?.[f]
  const personError = fieldError('person') === 'self' || fieldError('person') === 'chat_admin'
    ? t(`admin.penalties.issue.error.${fieldError('person')}`) : undefined
  // Fields the form shows next to an input; any other refusal gets a message of its own.
  const shown = new Set(['chats', 'duration', 'rule', ...(personError ? ['person'] : [])])
  const unshown = Object.keys(err?.fields ?? {}).filter((f) => !shown.has(f))
  const generalError = !issue.error ? null
    : !err || Object.keys(err.fields ?? {}).length === 0 ? errorText(t, issue.error)
    : unshown.length > 0 ? t('admin.penalties.issue.error.other') : null

  const submit = () => {
    if (!input) return
    issue.mutate(input, {
      onSuccess: (p) => navigate(`/admin/modules/penalties/${p.id}`),
      onError: (e) => {
        if (e instanceof ApiError && e.fields?.rule) {
          setRuleKeys([])
          void rules.refetch()
        }
      },
    })
  }

  // A numbered heading's text already starts with its number ("3. Повага").
  const itemLabel = (it: RulePage['items'][number]) => (it.text.startsWith(`${it.anchor}.`) ? it.text : `${it.anchor}  ${it.text}`)
  const ruleData = pages.length === 1
    ? pages[0].items.map((it) => ({ value: ruleKey({ ...pages[0], anchor: it.anchor }), label: itemLabel(it) }))
    : pages.map((p) => ({ group: p.title, items: p.items.map((it) => ({ value: ruleKey({ ...p, anchor: it.anchor }), label: itemLabel(it) })) }))
  const levelOf = new Map(pages.flatMap((p) => p.items.map((it) => [ruleKey({ ...p, anchor: it.anchor }), it] as const)))

  return (
    <Grid gap="lg" align="flex-start">
      <Grid.Col span={{ base: 12, md: 7 }}>
        <Card withBorder padding="lg">
          <Stack gap="md">
            <PersonPicker value={person} error={personError} onChange={(h) => { setPerson(h); setChatIds(null) }} />

            <Checkbox.Group label={t('admin.penalties.issue.chats')} required error={fieldError('chats') ? t('admin.penalties.issue.error.chats') : undefined}
              description={!person ? t('admin.penalties.issue.chatsPickPerson') : chats.data && !offered.some((c) => c.seen)
                ? t('admin.penalties.issue.chatsNone') : t('admin.penalties.issue.chatsHint')}
              value={chosen.map(String)} onChange={(v) => setChatIds(v.map(Number))}>
              {person && chats.isPending && <Loader size="sm" mt="xs" />}
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xs" verticalSpacing="xs" mt="xs">
                {offered.map((c) => (
                  <Checkbox key={c.chatId} value={String(c.chatId)} label={c.title} disabled={!!c.disabledReason}
                    description={c.disabledReason ? t(`admin.penalties.issue.disabled.${c.disabledReason}`) : undefined} />
                ))}
              </SimpleGrid>
            </Checkbox.Group>

            <Stack gap="xs">
              <Text size="sm" fw={500}>{t('admin.penalties.issue.kind')}</Text>
              {narrow ? (
                <Select aria-label={t('admin.penalties.issue.kind')} value={kind} allowDeselect={false}
                  data={kinds.map((k) => ({ value: k, label: t(`admin.penalties.kind.${k}`) }))} onChange={(v) => v && setKind(v as Kind)} />
              ) : (
                <SegmentedControl fullWidth value={kind} onChange={(v) => setKind(v as Kind)}
                  data={kinds.map((k) => ({ value: k, label: t(`admin.penalties.kind.${k}`) }))} />
              )}
              {kind === 'ban' && (
                <Alert color="red" variant="light" icon={<IconAlertTriangle size={18} />} p="sm">
                  {t('admin.penalties.issue.banWarning')}
                </Alert>
              )}
            </Stack>

            {timed(kind) && (
              <DurationPicker label={t('admin.penalties.issue.duration')} quick={quick} value={duration} onChange={setDuration}
                error={fieldError('duration') ? t('admin.penalties.duration.invalid') : undefined} />
            )}

            <MultiSelect label={t('admin.penalties.issue.rule')} placeholder={ruleRef ? undefined : t('admin.penalties.issue.rulePlaceholder')}
              clearable searchable hidePickedOptions={false} data={ruleData} value={onPage.map(ruleKey)}
              onChange={(v) => {
                // Items of one page only: picking from another page starts over there.
                const last = v.find((k) => !ruleKeys.includes(k))
                setRuleKeys(last && v.some((k) => pageKey(k) !== pageKey(last)) ? v.filter((k) => pageKey(k) === pageKey(last)) : v)
              }}
              disabled={rules.isSuccess && pages.length === 0}
              description={rules.isSuccess && pages.length === 0 ? t('admin.penalties.issue.noRules') : t('admin.penalties.issue.ruleHint')}
              nothingFoundMessage={t('admin.penalties.issue.ruleNothing')}
              error={fieldError('rule') ? t('admin.penalties.issue.error.rule') : undefined} maxDropdownHeight={320}
              renderOption={({ option }) => (
                <Text size="sm" pl={levelOf.get(option.value)?.kind === 'heading' ? 0 : 'md'}
                  fw={levelOf.get(option.value)?.kind === 'heading' ? 600 : undefined}>{option.label}</Text>
              )} />

            <Textarea label={t('admin.penalties.issue.note')} description={t('admin.penalties.issue.noteHint')} value={note}
              onChange={(e) => setNote(e.currentTarget.value)} autosize minRows={2} maxRows={6} maxLength={500} />

            {kind !== 'ban' && <Stack gap="xs">
              <Checkbox label={t('admin.penalties.issue.purge')} description={t('admin.penalties.issue.purgeHint')} checked={purge}
                onChange={(e) => setPurge(e.currentTarget.checked)} />
              {purge && (
                <NumberInput label={t('admin.penalties.issue.purgeHours')} value={purgeHours} onChange={setPurgeHours} min={1} max={48}
                  w={160} ml={32} allowDecimal={false} error={!purgeOK ? t('admin.penalties.issue.purgeHint') : undefined} />
              )}
            </Stack>}

            {generalError && <Alert color="red">{generalError}</Alert>}
            <Group justify="flex-end" gap="sm" grow={narrow ?? false}>
              <Button variant="default" component={Link} to="/admin/modules/penalties">{t('admin.penalties.issue.cancel')}</Button>
              <Button color={kind === 'ban' ? 'red' : undefined} leftSection={<IconGavel size={16} />} onClick={submit}
                disabled={!ready} loading={issue.isPending}>
                {t('admin.penalties.issue.submit')}
              </Button>
            </Group>
          </Stack>
        </Card>
      </Grid.Col>
      <Grid.Col span={{ base: 12, md: 5 }}>
        <Box style={narrow ? undefined : { position: 'sticky', top: 'var(--mantine-spacing-md)' }}>
          <Preview input={ready ? input : null} />
        </Box>
      </Grid.Col>
    </Grid>
  )
}

function Issue() {
  const initial = usePrefill()
  if (initial === undefined) return <Loader />
  return <IssueForm initial={initial} />
}

/** Gives a penalty from the panel, with a preview of the bot's notice to the person. */
export function PenaltyIssuePage() {
  const { t } = useTranslation()
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/modules/penalties" size="sm">{t('admin.penalties.title')}</Anchor>
        <Text size="sm" c="dimmed">{t('admin.penalties.issue.new')}</Text>
      </Breadcrumbs>
      <PageHeader icon={IconGavel} title={t('admin.penalties.issue.title')} description={t('admin.penalties.issue.description')} />
      <ModuleGate code="penalties">
        <Issue />
      </ModuleGate>
    </Stack>
  )
}
