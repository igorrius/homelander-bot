import { ActionIcon, Alert, Button, Card, Checkbox, Group, MultiSelect, NumberInput, Radio, Select, Stack, Switch, Text, Textarea, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconPlus, IconSend, IconTrash, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useHouses, useStatuses } from '../../api/admin'
import { useChats, useLabels } from '../../api/chats'
import { useEntrances } from '../../api/stock'
import { entranceLabel } from '../../lib/premises'
import { useCreatePoll, useDeletePoll, usePollAction, useUpdatePoll, type AdminPoll, type CountMode, type PollInput, type RuleBase } from '../../api/polls'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { reachesSomeone } from '../../lib/chats'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { premiseTypes } from '../../api/types'

const maxOptions = 10
const pollPath = (id: number) => `/admin/modules/polls/${id}`

/** The settings of a new or draft poll, with Save draft and Publish. */
export function PollForm({ poll }: { poll?: AdminPoll }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const statuses = useStatuses()
  const houses = useHouses()
  const labels = useLabels()
  const chats = useChats()
  const create = useCreatePoll()
  const update = useUpdatePoll()
  const action = usePollAction()
  const del = useDeletePoll()
  const [question, setQuestion] = useState(poll?.question ?? '')
  const [description, setDescription] = useState(poll?.description ?? '')
  const [standard, setStandard] = useState(poll?.standard ?? true)
  const [options, setOptions] = useState<string[]>(poll && !poll.standard ? poll.options.map((o) => o.text) : ['', ''])
  const [multiple, setMultiple] = useState(poll?.multiple ?? false)
  const [maxChoices, setMaxChoices] = useState<number>(poll?.maxChoices ?? 0)
  const [statusIds, setStatusIds] = useState<string[] | null>(poll ? poll.statusIds.map(String) : null)
  const [houseIds, setHouseIds] = useState<string[]>(poll?.houseIds.map(String) ?? [])
  const [entranceIds, setEntranceIds] = useState<string[]>(poll?.entranceIds?.map(String) ?? [])
  const entrances = useEntrances()
  const [labelIds, setLabelIds] = useState<string[]>(poll?.labelIds.map(String) ?? [])
  const [count, setCount] = useState<CountMode>(poll?.count ?? 'apartment')
  const [types, setTypes] = useState<string[]>(poll?.premiseTypes ?? ['apartment', 'nonresidential'])
  const [endsAt, setEndsAt] = useState(toDateTimeLocal(poll?.endsAt))
  const [liveResults, setLiveResults] = useState(poll?.liveResults ?? false)
  const [openVote, setOpenVote] = useState(poll?.openVote ?? false)
  const [showOnSite, setShowOnSite] = useState(poll?.showOnSite ?? true)
  const [rule, setRule] = useState(poll?.ruleOption !== null && poll?.ruleOption !== undefined)
  const [ruleOption, setRuleOption] = useState(String(poll?.ruleOption ?? 0))
  const [rulePercent, setRulePercent] = useState<number>(poll?.rulePercent || 50)
  const [ruleBase, setRuleBase] = useState<RuleBase>(poll?.ruleBase ?? 'eligible')
  const lastError = create.error ?? update.error ?? action.error ?? del.error
  const { message, fields } = useApiErrors(lastError)
  const busy = create.isPending || update.isPending || action.isPending || del.isPending

  const allStatuses = (statuses.data ?? []).filter((s) => !s.archived || poll?.statusIds.includes(s.id))
  const ticked = statusIds ?? allStatuses.map((s) => String(s.id))
  const offeredLabels = (labels.data ?? []).filter((l) => (chats.data ? reachesSomeone(l, chats.data) : false) || labelIds.includes(String(l.id)))
  const answerTexts = standard ? [t('admin.polls.form.for'), t('admin.polls.form.against')] : options
  const personMode = count === 'person'

  const input = (): PollInput => ({
    question: question.trim(), description: description.trim(), standard, ...(standard ? {} : { options: options.map((o) => o.trim()) }),
    multiple, maxChoices: multiple ? maxChoices : 0, statusIds: ticked.map(Number), houseIds: houseIds.map(Number), entranceIds: entranceIds.map(Number), labelIds: labelIds.map(Number),
    ...(personMode ? {} : { premiseTypes: premiseTypes.filter((x) => types.includes(x)) }),
    count, endsAt: fromDateTimeLocal(endsAt) ?? undefined, liveResults, openVote: personMode ? false : openVote, showOnSite,
    ...(rule && !multiple ? { ruleOption: Number(ruleOption), rulePercent, ruleBase } : { ruleOption: -1 }),
  })
  const save = async (): Promise<number | undefined> => {
    if (poll) return (await update.mutateAsync({ id: poll.id, input: input() })).id
    const p = await create.mutateAsync(input())
    navigate(pollPath(p.id), { replace: true })
    return p.id
  }
  const publish = async () => {
    try {
      const id = await save()
      if (id !== undefined) await action.mutateAsync({ id, action: 'publish' })
    } catch (err) {
      if (!(err instanceof Error)) notifications.show({ color: 'red', message: errorText(t, err) })
    }
  }
  const labelNames = labelIds.map((id) => offeredLabels.find((l) => String(l.id) === id)?.name ?? `#${id}`)
  const valid = question.trim() !== '' && endsAt !== '' && ticked.length > 0 && (standard || options.every((o) => o.trim() !== ''))

  return (
    <Card withBorder maw={760}>
      <Stack>
        <TextInput label={t('admin.polls.form.question')} value={question} onChange={(e) => setQuestion(e.currentTarget.value)} required
          maxLength={300} error={fields.question} />
        <Textarea label={t('admin.polls.form.description')} description={t('admin.polls.form.descriptionHint')} value={description}
          onChange={(e) => setDescription(e.currentTarget.value)} autosize minRows={2} maxRows={8} error={fields.description} />

        <Title order={3} size="h5" mt="xs">{t('admin.polls.form.answers')}</Title>
        <Radio.Group value={standard ? 'standard' : 'own'} onChange={(v) => setStandard(v === 'standard')}>
          <Stack gap="xs">
            <Radio value="standard" label={t('admin.polls.form.standardAnswers')} />
            <Radio value="own" label={t('admin.polls.form.ownAnswers')} />
          </Stack>
        </Radio.Group>
        {!standard && (
          <Stack gap="xs">
            {options.map((o, i) => (
              <Group key={i} gap="xs" wrap="nowrap">
                <TextInput aria-label={t('admin.polls.form.answer', { n: i + 1 })} placeholder={t('admin.polls.form.answer', { n: i + 1 })} value={o}
                  maxLength={100} style={{ flex: 1 }} onChange={(e) => setOptions(options.map((x, j) => (j === i ? e.currentTarget.value : x)))} />
                <ActionIcon variant="subtle" color="gray" disabled={options.length <= 2} aria-label={t('admin.polls.form.removeAnswer')}
                  onClick={() => setOptions(options.filter((_, j) => j !== i))}>
                  <IconX size={16} />
                </ActionIcon>
              </Group>
            ))}
            {fields.options && <Text size="xs" c="red">{fields.options}</Text>}
            <Group>
              <Button variant="subtle" size="xs" leftSection={<IconPlus size={14} />} disabled={options.length >= maxOptions}
                onClick={() => setOptions([...options, ''])}>
                {t('admin.polls.form.addAnswer')}
              </Button>
            </Group>
            <Switch label={t('admin.polls.form.multiple')} checked={multiple} onChange={(e) => setMultiple(e.currentTarget.checked)} />
            {multiple && (
              <NumberInput label={t('admin.polls.form.maxChoices')} description={t('admin.polls.form.maxChoicesHint')} value={maxChoices} min={0}
                max={options.length} maw={220} onChange={(v) => setMaxChoices(Number(v) || 0)} error={fields.maxChoices} />
            )}
          </Stack>
        )}

        <Title order={3} size="h5" mt="xs">{t('admin.polls.form.whoVotes')}</Title>
        <Checkbox.Group label={t('admin.polls.form.statuses')} description={t('admin.polls.form.statusesHint')} value={ticked}
          onChange={setStatusIds} error={fields.statusIds}>
          <Group mt="xs">
            {allStatuses.map((s) => (
              <Checkbox key={s.id} value={String(s.id)} label={s.names[i18n.language as 'uk' | 'en'] ?? s.names.uk ?? s.code} />
            ))}
          </Group>
        </Checkbox.Group>
        <MultiSelect label={t('admin.polls.form.houses')} description={t('admin.polls.form.housesHint')}
          placeholder={houseIds.length === 0 ? t('admin.polls.form.allHouses') : undefined}
          data={(houses.data ?? []).filter((h) => !h.archived).map((h) => ({ value: String(h.id), label: h.name }))} value={houseIds}
          onChange={setHouseIds} clearable error={fields.houseIds} />
        {((entrances.data ?? []).length > 0 || entranceIds.length > 0) && (
          <MultiSelect label={t('admin.polls.form.entrances')} description={t('admin.polls.form.entrancesHint')} searchable
            data={(entrances.data ?? []).map((e) => ({ value: String(e.id), label: `${e.houseName ?? ''} · ${entranceLabel(t, e, true)}` }))}
            value={entranceIds} onChange={setEntranceIds} clearable error={fields.entranceIds} />
        )}
        <Radio.Group label={t('admin.polls.form.count')} value={count} onChange={(v) => setCount(v as CountMode)}>
          <Stack gap="xs" mt="xs">
            <Radio value="apartment" label={t('admin.polls.form.countApartment')} description={t('admin.polls.form.countApartmentHint')} />
            <Radio value="person" label={t('admin.polls.form.countPerson')} />
          </Stack>
        </Radio.Group>
        {!personMode && (
          <Checkbox.Group label={t('admin.polls.form.premiseTypes')} description={t('admin.polls.form.premiseTypesHint')} value={types}
            onChange={setTypes} error={fields.premiseTypes}>
            <Group mt="xs">
              {premiseTypes.map((x) => (
                <Checkbox key={x} value={x} label={t(`premise.types.${x}`)} />
              ))}
            </Group>
          </Checkbox.Group>
        )}

        <Title order={3} size="h5" mt="xs">{t('admin.polls.form.when')}</Title>
        <DateTimeInput label={t('admin.polls.form.endsAt')} description={t('admin.polls.form.endsAtHint')} value={endsAt} required
          maw={280} onChange={setEndsAt} error={fields.endsAt} />
        <MultiSelect label={t('admin.polls.form.labels')} description={t('admin.polls.form.labelsHint')}
          placeholder={labelIds.length === 0 ? t('admin.polls.form.labelsPlaceholder') : undefined}
          data={offeredLabels.map((l) => ({ value: String(l.id), label: l.name }))} value={labelIds} onChange={setLabelIds} clearable error={fields.labelIds} />

        <Title order={3} size="h5" mt="xs">{t('admin.polls.form.results')}</Title>
        <Switch label={t('admin.polls.form.liveResults')} description={t('admin.polls.form.liveResultsHint')} checked={liveResults}
          onChange={(e) => setLiveResults(e.currentTarget.checked)} />
        <Switch label={t('admin.polls.form.openVote')} description={t(personMode ? 'admin.polls.form.openVotePerson' : 'admin.polls.form.openVoteHint')}
          checked={openVote && !personMode} disabled={personMode} onChange={(e) => setOpenVote(e.currentTarget.checked)} error={fields.openVote} />
        <Switch label={t('admin.polls.form.showOnSite')} description={t('admin.polls.form.showOnSiteHint')} checked={showOnSite}
          onChange={(e) => setShowOnSite(e.currentTarget.checked)} />
        <Switch label={t('admin.polls.form.rule')} description={t('admin.polls.form.ruleHint')} checked={rule && !multiple} disabled={multiple}
          onChange={(e) => setRule(e.currentTarget.checked)} />
        {rule && !multiple && (
          <Group align="flex-end" gap="sm">
            <Select label={t('admin.polls.form.ruleOption')} data={answerTexts.map((a, i) => ({ value: String(i), label: a || `#${i + 1}` }))}
              value={ruleOption} onChange={(v) => setRuleOption(v ?? '0')} maw={200} allowDeselect={false} error={fields.ruleOption} />
            <NumberInput label={t('admin.polls.form.rulePercent')} value={rulePercent} min={1} max={100} suffix="%" maw={120}
              onChange={(v) => setRulePercent(Number(v) || 50)} error={fields.rulePercent} />
            <Select label={t('admin.polls.form.ruleBase')} value={ruleBase} onChange={(v) => setRuleBase((v as RuleBase) ?? 'eligible')} maw={260}
              allowDeselect={false} data={[{ value: 'eligible', label: t('admin.polls.form.ruleOfEligible') }, { value: 'cast', label: t('admin.polls.form.ruleOfCast') }]} />
          </Group>
        )}

        {message && <Alert color="red">{message}</Alert>}
        {update.isSuccess && !busy && <Text size="sm" c="teal">{t('common.saved')}</Text>}
        <Group justify="space-between" gap="sm">
          <Group>
            {poll && (
              <ConfirmButton color="red" variant="subtle" leftSection={<IconTrash size={16} />} disabled={busy}
                message={t('admin.polls.form.deleteConfirm')} onConfirm={() => del.mutate(poll.id, { onSuccess: () => navigate('/admin/modules/polls?tab=drafts') })}>
                {t('admin.polls.form.delete')}
              </ConfirmButton>
            )}
          </Group>
          <Group gap="sm">
            <Button variant="default" disabled={!valid || busy} loading={create.isPending || update.isPending} onClick={() => void save().catch(() => {})}>
              {t('admin.polls.form.saveDraft')}
            </Button>
            <ConfirmButton leftSection={<IconSend size={16} />} disabled={!valid || busy} loading={action.isPending}
              message={labelIds.length > 0 ? t('admin.polls.form.publishConfirm', { labels: labelNames.join(', ') }) : t('admin.polls.form.publishConfirmNoChats')}
              onConfirm={() => void publish()}>
              {t('admin.polls.form.publish')}
            </ConfirmButton>
          </Group>
        </Group>
      </Stack>
    </Card>
  )
}
