import { Alert, Button, Card, Checkbox, Group, Loader, Modal, MultiSelect, Radio, SimpleGrid, Stack, Switch, Tabs, Text, Textarea, TextInput, Title } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconChartBar, IconClipboardList, IconCopy, IconEye, IconLayoutList, IconBell, IconPlayerStop, IconReportAnalytics, IconSend, IconSettings, IconTrash, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { useHouses, useStatuses } from '../../api/admin'
import { useMe } from '../../api/public'
import {
  useCreateQuestionnaire, useDeleteQuestionnaire, useQuestionnaire, useQuestionnaireAction, useRemindCount, useRemindQuestionnaire, useUpdateQuestionnaire,
  type AdminQuestionnaire, type QAnswers, type QAudience, type QSchema, type QuestionnaireInput,
} from '../../api/questionnaires'
import { useEntrances } from '../../api/stock'
import { premiseTypes } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { PollShareLinks } from '../../components/PollShareLinks'
import { QuestionnaireBuilder } from '../../components/questionnaire/QuestionnaireBuilder'
import { QuestionnaireFill } from '../../components/questionnaire/QuestionnaireFill'
import { AdminQuestionnaireReport } from '../../components/questionnaire/QuestionnaireReport'
import { QuestionnaireResults } from '../../components/questionnaire/QuestionnaireResults'
import { fromDateTimeLocal, toDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, fieldErrors, useApiErrors } from '../../lib/errors'
import { entranceLabel } from '../../lib/premises'
import { phoneAnswers } from '../../lib/questionnaire'
import { ModuleGate } from './ModuleOff'
import { pollsPath, QuestionnaireStateBadge, questionnairesPath } from './QuestionnairesAdminPage'

const audiences: QAudience[] = ['premise', 'person', 'labels']
const emptySchema: QSchema = { pages: [{ id: 'p1', title: '', questions: [] }] }

/** Reminds those who haven't answered; the dialog first says how many people will get it, since in big houses it
 * can be thousands; afterwards says how many it reached. */
function RemindButton({ q, disabled }: { q: AdminQuestionnaire; disabled: boolean }) {
  const { t } = useTranslation()
  const remind = useRemindQuestionnaire()
  const [confirming, setConfirming] = useState(false)
  const count = useRemindCount(q.id, confirming)
  const people = count.data?.people
  return (
    <ConfirmButton variant="default" leftSection={<IconBell size={16} />} disabled={disabled} loading={remind.isPending}
      color="orange" onOpenChange={setConfirming} confirmDisabled={people === undefined || people === 0}
      message={
        <Stack gap="xs" mb="lg">
          {people === undefined ? (
            count.isError ? <Text c="red">{errorText(t, count.error)}</Text> : <Group gap="xs"><Loader size="xs" /><Text>{t('admin.questionnaires.form.remindCounting')}</Text></Group>
          ) : (
            <Text fw={600} size="lg">{t('admin.questionnaires.form.remindPeople', { count: people })}</Text>
          )}
          <Text>{t('admin.questionnaires.form.remindConfirm')}</Text>
        </Stack>
      }
      onConfirm={() => remind.mutate(q.id, {
        onSuccess: (r) => notifications.show({ message: t('admin.questionnaires.form.reminded', { count: r.people }), color: 'green' }),
        onError: (err) => notifications.show({ message: fieldErrors(t, err).remind ?? errorText(t, err), color: 'red' }),
      })}>
      {t('admin.questionnaires.form.remind')}
    </ConfirmButton>
  )
}

function Editor({ q }: { q?: AdminQuestionnaire }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const statuses = useStatuses()
  const houses = useHouses()
  const entrances = useEntrances()
  const create = useCreateQuestionnaire()
  const update = useUpdateQuestionnaire()
  const action = useQuestionnaireAction()
  const del = useDeleteQuestionnaire()
  const [cancelOpen, cancelModal] = useDisclosure(false)
  const [reason, setReason] = useState('')
  const [title, setTitle] = useState(q?.title ?? '')
  const [description, setDescription] = useState(q?.description ?? '')
  const [schema, setSchema] = useState<QSchema>(q?.schema ?? emptySchema)
  const [audience, setAudience] = useState<QAudience>(q?.audience ?? 'premise')
  const [houseIds, setHouseIds] = useState<string[]>(q?.houseIds.map(String) ?? [])
  const [entranceIds, setEntranceIds] = useState<string[]>(q?.entranceIds.map(String) ?? [])
  const [statusIds, setStatusIds] = useState<string[]>(q?.statusIds.map(String) ?? [])
  const [types, setTypes] = useState<string[]>(q?.premiseTypes ?? ['apartment', 'nonresidential'])
  const [targets, setTargets] = useState<number[]>(q?.targetLabelIds ?? [])
  const [announce, setAnnounce] = useState<number[]>(q?.labelIds ?? [])
  const [allowEdit, setAllowEdit] = useState(q?.allowEdit ?? true)
  const [resultsVisible, setResultsVisible] = useState(q?.resultsVisible ?? false)
  const [announceOnly, setAnnounceOnly] = useState(q?.announceOnly ?? false)
  const [endsAt, setEndsAt] = useState(toDateTimeLocal(q?.endsAt ?? undefined))
  const [preview, setPreview] = useState<QAnswers>({})
  const me = useMe() // the preview fills phone questions with the admin's own phone, as residents get theirs
  const [tab, setTab] = useState<string | null>(q && q.state !== 'draft' ? 'results' : 'form')
  const lastError = create.error ?? update.error ?? action.error ?? del.error
  const { message, fields } = useApiErrors(lastError)
  const busy = create.isPending || update.isPending || action.isPending || del.isPending
  const draft = !q || q.state === 'draft'
  const open = q?.state === 'open'
  const editable = draft || open
  const frozen = open

  const input = (): QuestionnaireInput => {
    const end = fromDateTimeLocal(endsAt)
    const base: QuestionnaireInput = { title: title.trim(), description: description.trim(), schema, allowEdit, resultsVisible, announceOnly, labelIds: announce, ...(end ? { endsAt: end } : { clearEnd: true }) }
    if (frozen) return base
    return {
      ...base, audience, houseIds: houseIds.map(Number), entranceIds: entranceIds.map(Number), statusIds: statusIds.map(Number),
      premiseTypes: premiseTypes.filter((x) => types.includes(x)), targetLabelIds: targets,
    }
  }
  const save = async (): Promise<number> => {
    if (q) return (await update.mutateAsync({ id: q.id, input: input() })).id
    const x = await create.mutateAsync(input())
    navigate(`${questionnairesPath}/${x.id}`, { replace: true })
    return x.id
  }
  const run = async (f: () => Promise<unknown>) => {
    try {
      await f()
    } catch {
      // shown from the mutation's error
    }
  }
  const publish = () => run(async () => {
    const id = await save()
    await action.mutateAsync({ id, action: 'publish' })
  })
  const hasErrors = Object.keys(fields).some((k) => k.startsWith('pages'))

  return (
    <Stack>
      <Card withBorder>
        <Stack>
          <TextInput label={t('admin.questionnaires.form.title')} value={title} required maxLength={300} error={fields.title} disabled={!editable}
            onChange={(e) => setTitle(e.currentTarget.value)} />
          <Textarea label={t('admin.questionnaires.form.description')} description={t('admin.questionnaires.form.descriptionHint')} value={description}
            autosize minRows={2} maxRows={8} error={fields.description} disabled={!editable} onChange={(e) => setDescription(e.currentTarget.value)} />
        </Stack>
      </Card>
      <Tabs value={tab} onChange={setTab} keepMounted={false}>
        <Tabs.List mb="md">
          {q && q.state !== 'draft' && <Tabs.Tab value="results" leftSection={<IconChartBar size={16} />}>{t('admin.questionnaires.tabs.results')}</Tabs.Tab>}
          {q && (q.state === 'open' || q.state === 'closed') && (
            <Tabs.Tab value="report" leftSection={<IconReportAnalytics size={16} />} data-testid="questionnaire-tab-report">{t('admin.questionnaires.tabs.report')}</Tabs.Tab>
          )}
          <Tabs.Tab value="form" leftSection={<IconLayoutList size={16} />} color={hasErrors ? 'red' : undefined}>{t('admin.questionnaires.tabs.form')}</Tabs.Tab>
          <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.questionnaires.tabs.settings')}</Tabs.Tab>
          <Tabs.Tab value="preview" leftSection={<IconEye size={16} />}>{t('admin.questionnaires.tabs.preview')}</Tabs.Tab>
        </Tabs.List>
        {q && q.state !== 'draft' && <Tabs.Panel value="results"><QuestionnaireResults q={q} /></Tabs.Panel>}
        {q && (q.state === 'open' || q.state === 'closed') && (
          <Tabs.Panel value="report"><AdminQuestionnaireReport id={q.id} canPost={q.labelIds.length > 0} /></Tabs.Panel>
        )}
        <Tabs.Panel value="form">
          {frozen && <Alert color="blue" mb="md">{t('admin.questionnaires.form.frozen')}</Alert>}
          {editable
            ? <QuestionnaireBuilder schema={schema} onChange={setSchema} frozen={frozen} errors={fields} />
            : <Alert color="gray">{t('admin.questionnaires.form.finished')}</Alert>}
        </Tabs.Panel>
        <Tabs.Panel value="settings">
          <Card withBorder>
            <Stack>
              <Title order={3} size="h5">{t('admin.questionnaires.form.who')}</Title>
              <Radio.Group value={audience} onChange={(v) => setAudience(v as QAudience)} error={fields.audience}>
                <Stack gap="xs">
                  {audiences.map((a) => (
                    <Radio key={a} value={a} disabled={frozen || !editable} label={t(`admin.questionnaires.audience.${a}`)}
                      description={t(`admin.questionnaires.audienceHint.${a}`)} />
                  ))}
                </Stack>
              </Radio.Group>
              {audience === 'labels' ? (
                <LabelMultiSelect label={t('admin.questionnaires.form.targetLabels')} description={t('admin.questionnaires.form.targetLabelsHint')}
                  value={targets} onChange={setTargets} error={fields.targetLabelIds} disabled={frozen || !editable} />
              ) : (
                <>
                  <MultiSelect label={t('admin.questionnaires.form.houses')} description={t('admin.questionnaires.form.housesHint')}
                    placeholder={houseIds.length === 0 ? t('admin.questionnaires.form.allHouses') : undefined} disabled={frozen || !editable}
                    data={(houses.data ?? []).filter((h) => !h.archived).map((h) => ({ value: String(h.id), label: h.name }))} value={houseIds}
                    onChange={setHouseIds} clearable error={fields.houseIds} />
                  {((entrances.data ?? []).length > 0 || entranceIds.length > 0) && (
                    <MultiSelect label={t('admin.questionnaires.form.entrances')} description={t('admin.questionnaires.form.entrancesHint')} searchable
                      data={(entrances.data ?? []).map((e) => ({ value: String(e.id), label: `${e.houseName ?? ''} · ${entranceLabel(t, e, true)}` }))}
                      value={entranceIds} onChange={setEntranceIds} clearable error={fields.entranceIds} disabled={frozen || !editable} />
                  )}
                  <Checkbox.Group label={t('admin.questionnaires.form.statuses')} description={t('admin.questionnaires.form.statusesHint')}
                    value={statusIds} onChange={setStatusIds} error={fields.statusIds}>
                    <Group mt="xs">
                      {(statuses.data ?? []).filter((s) => !s.archived || statusIds.includes(String(s.id))).map((s) => (
                        <Checkbox key={s.id} value={String(s.id)} disabled={frozen || !editable}
                          label={s.names[i18n.language as 'uk' | 'en'] ?? s.names.uk ?? s.code} />
                      ))}
                    </Group>
                  </Checkbox.Group>
                  {audience === 'premise' && (
                    <Checkbox.Group label={t('admin.questionnaires.form.premiseTypes')} value={types} onChange={setTypes} error={fields.premiseTypes}>
                      <Group mt="xs">
                        {premiseTypes.map((x) => <Checkbox key={x} value={x} label={t(`premise.types.${x}`)} disabled={frozen || !editable} />)}
                      </Group>
                    </Checkbox.Group>
                  )}
                </>
              )}
              {q && <Text size="sm" c="dimmed">{t('admin.questionnaires.form.audienceNow', { n: q.stats.audience })}</Text>}
              <Title order={3} size="h5" mt="xs">{t('admin.questionnaires.form.rules')}</Title>
              <LabelMultiSelect label={t('admin.questionnaires.form.announce')} description={t('admin.questionnaires.form.announceHint')}
                value={announce} onChange={setAnnounce} error={fields.labelIds} disabled={!editable} />
              <Switch label={t('admin.questionnaires.form.announceOnly')} description={t('admin.questionnaires.form.announceOnlyHint')} checked={announceOnly}
                disabled={!editable} onChange={(e) => setAnnounceOnly(e.currentTarget.checked)} data-testid="announce-only" />
              <Switch label={t('admin.questionnaires.form.allowEdit')} description={t('admin.questionnaires.form.allowEditHint')} checked={allowEdit}
                disabled={!editable} onChange={(e) => setAllowEdit(e.currentTarget.checked)} />
              <Switch label={t('admin.questionnaires.form.resultsVisible')} description={t('admin.questionnaires.form.resultsVisibleHint')} checked={resultsVisible}
                disabled={!editable} onChange={(e) => setResultsVisible(e.currentTarget.checked)} />
              <DateTimeInput label={t('admin.questionnaires.form.endsAt')} description={t('admin.questionnaires.form.endsAtHint')} value={endsAt}
                maw={280} onChange={setEndsAt} error={fields.endsAt} disabled={!editable} />
            </Stack>
          </Card>
        </Tabs.Panel>
        <Tabs.Panel value="preview">
          <Stack maw={720}>
            <Alert color="blue" variant="light">{t('admin.questionnaires.form.previewHint')}</Alert>
            {title && <Title order={2} size="h3">{title}</Title>}
            {description && <Text style={{ whiteSpace: 'pre-wrap' }}>{description}</Text>}
            <QuestionnaireFill schema={schema} answers={{ ...phoneAnswers(schema, me.data?.phone), ...preview }} onChange={setPreview} premise={t('admin.questionnaires.form.previewPremise')}
              onSubmit={() => setPreview({})} submitLabel={t('admin.questionnaires.form.previewSubmit')} />
          </Stack>
        </Tabs.Panel>
      </Tabs>

      {message && <Alert color="red">{message}</Alert>}
      {hasErrors && <Alert color="red">{t('admin.questionnaires.form.formErrors')}</Alert>}
      {update.isSuccess && !busy && !lastError && <Text size="sm" c="teal">{t('common.saved')}</Text>}
      <Group justify="space-between" gap="sm">
        <Group gap="sm">
          {q && draft && (
            <ConfirmButton color="red" variant="subtle" leftSection={<IconTrash size={16} />} disabled={busy}
              message={t('admin.questionnaires.form.deleteConfirm')} onConfirm={() => del.mutate(q.id, { onSuccess: () => navigate(`${pollsPath}?tab=drafts`) })}>
              {t('admin.questionnaires.form.delete')}
            </ConfirmButton>
          )}
          {q && (
            <Button variant="subtle" leftSection={<IconCopy size={16} />} disabled={busy}
              onClick={() => void run(async () => {
                const x = await action.mutateAsync({ id: q.id, action: 'duplicate' })
                navigate(`${questionnairesPath}/${x.id}`)
              })}>
              {t('admin.questionnaires.form.duplicate')}
            </Button>
          )}
        </Group>
        <Group gap="sm">
          {open && q && (
            <>
              <Button variant="subtle" color="red" leftSection={<IconX size={16} />} disabled={busy} onClick={cancelModal.open}>
                {t('admin.questionnaires.form.cancel')}
              </Button>
              <RemindButton q={q} disabled={busy} />
              <ConfirmButton variant="default" leftSection={<IconPlayerStop size={16} />} disabled={busy}
                message={t('admin.questionnaires.form.closeConfirm')} onConfirm={() => void run(() => action.mutateAsync({ id: q.id, action: 'close' }))}>
                {t('admin.questionnaires.form.close')}
              </ConfirmButton>
            </>
          )}
          {editable && (
            <Button variant={draft ? 'default' : 'filled'} disabled={!title.trim() || busy} loading={create.isPending || update.isPending}
              onClick={() => void run(save)}>
              {draft ? t('admin.questionnaires.form.saveDraft') : t('admin.questionnaires.form.save')}
            </Button>
          )}
          {draft && (
            <ConfirmButton leftSection={<IconSend size={16} />} disabled={!title.trim() || busy} loading={action.isPending}
              message={t('admin.questionnaires.form.publishConfirm')} onConfirm={() => void publish()}>
              {t('admin.questionnaires.form.publish')}
            </ConfirmButton>
          )}
        </Group>
      </Group>
      <Modal opened={cancelOpen} onClose={cancelModal.close} title={t('admin.questionnaires.form.cancel')}>
        <Stack>
          <Textarea label={t('admin.questionnaires.form.cancelReason')} value={reason} maxLength={500} autosize minRows={2}
            onChange={(e) => setReason(e.currentTarget.value)} />
          <Group justify="flex-end">
            <Button color="red" disabled={!reason.trim() || busy} loading={action.isPending}
              onClick={() => q && void run(async () => {
                await action.mutateAsync({ id: q.id, action: 'cancel', reason: reason.trim() })
                cancelModal.close()
              })}>
              {t('admin.questionnaires.form.cancel')}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  )
}

function Stats({ q }: { q: AdminQuestionnaire }) {
  const { t } = useTranslation()
  if (q.state === 'draft') return null
  return (
    <SimpleGrid cols={{ base: 1, xs: 3 }}>
      {([['audience', q.stats.audience], ['submitted', q.stats.submitted], ['drafts', q.stats.drafts]] as const).map(([k, v]) => (
        <Card key={k} withBorder>
          <Text size="xs" c="dimmed">{t(`admin.questionnaires.stats.${k}`)}</Text>
          <Text fw={700} size="xl">{v}</Text>
        </Card>
      ))}
    </SimpleGrid>
  )
}

function Loaded({ id }: { id: number }) {
  const { t } = useTranslation()
  const q = useQuestionnaire(id)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{t('errors.not_found')}</Alert>
  return (
    <Stack>
      <PageHeader icon={IconClipboardList} title={q.data.title} actions={<Group gap="xs">{q.data.state === 'open' && <PollShareLinks start={`q_${q.data.id}`} path={`/my/questionnaires/${q.data.id}`} />}<QuestionnaireStateBadge state={q.data.state} /></Group>}
        description={q.data.cancelReason ? t('admin.questionnaires.form.cancelledBecause', { reason: q.data.cancelReason }) : undefined} />
      <Stats q={q.data} />
      <Editor key={`${q.data.id}-${q.data.state}`} q={q.data} />
    </Stack>
  )
}

/** A questionnaire: the form builder, who fills it in, a preview, and its state. */
export function QuestionnairePage() {
  const { t } = useTranslation()
  const { id } = useParams()
  const n = id === undefined ? null : Number(id)
  return (
    <Stack>
      <BackLink to={pollsPath}>{t('admin.questionnaires.back')}</BackLink>
      <ModuleGate code="polls">
        {n === null ? (
          <Stack>
            <PageHeader icon={IconClipboardList} title={t('admin.questionnaires.new')} />
            <Editor />
          </Stack>
        ) : !Number.isInteger(n) ? <Alert color="red">{t('errors.not_found')}</Alert> : <Loaded id={n} />}
      </ModuleGate>
    </Stack>
  )
}
