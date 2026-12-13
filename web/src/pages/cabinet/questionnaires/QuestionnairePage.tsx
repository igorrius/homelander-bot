import { ActionIcon, Alert, Anchor, Button, Card, FileButton, Group, Image, Radio, Skeleton, Stack, Text, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconCheck, IconDeviceFloppy, IconFile, IconPhotoPlus, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { ApiError } from '../../../api/client'
import { useMe } from '../../../api/public'
import {
  questionnaireFileUrl, useAnswerQuestionnaire, useMyQuestionnaire, useQuestionnaireSummary, useUploadQuestionnaireFile,
  type CabinetQuestionnaire, type QAnswer, type QAnswers, type QFile, type QQuestion, type QUnit,
} from '../../../api/questionnaires'
import { BackLink } from '../../../components/BackLink'
import { QuestionnaireFill } from '../../../components/questionnaire/QuestionnaireFill'
import { QuestionnaireSummary } from '../../../components/questionnaire/QuestionnaireResults'
import { errorText, fieldErrors } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'
import { entranceLabel, premiseLabel } from '../../../lib/premises'
import { phoneAnswers } from '../../../lib/questionnaire'
import { NotFoundPage } from '../../NotFoundPage'

/** How a unit's premise reads: "кв. 12, будинок 1, під'їзд 2, поверх 3"; null for a person. */
function useUnitLabel() {
  const { t } = useTranslation()
  return (u: QUnit): string | null => {
    if (!u.number) return null
    const parts = [premiseLabel(t, u)]
    if (u.houseName) parts.push(t('cabinet.questionnaires.house', { name: u.houseName }))
    if (u.entranceNumber || u.entranceName) parts.push(entranceLabel(t, { number: u.entranceNumber, name: u.entranceName }, true))
    if (u.floor !== null) parts.push(t('cabinet.questionnaires.floor', { n: u.floor }))
    return parts.join(', ')
  }
}

/** The photos and PDFs of one files question: what is attached, and a button to add more. */
function FilesField({ q, unit, question, answer, set, known, onUploaded, disabled }: {
  q: CabinetQuestionnaire
  unit: QUnit
  question: QQuestion
  answer: QAnswer | undefined
  set(a: QAnswer): void
  known: Record<string, QFile>
  onUploaded(f: QFile): void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const upload = useUploadQuestionnaireFile(q.id)
  const [error, setError] = useState<string | null>(null)
  const names = answer?.files ?? []
  const max = question.max ?? 5
  const add = async (files: File[]) => {
    setError(null)
    let next = [...names]
    for (const file of files.slice(0, Math.max(max - next.length, 0))) {
      try {
        const f = await upload.mutateAsync({ unit: unit.unit, question: question.id, file })
        onUploaded(f)
        next = [...next, f.name]
        set({ files: next })
      } catch (err) {
        const fields = fieldErrors(t, err)
        setError(fields.file ?? errorText(t, err))
        break
      }
    }
  }
  return (
    <Stack gap="xs">
      {names.length > 0 && (
        <Group gap="sm">
          {names.map((n) => {
            const f = known[n]
            const url = questionnaireFileUrl(q.id, n)
            return (
              <Card key={n} withBorder padding={4} pos="relative" w={96} data-testid={`file-${n}`}>
                <Anchor href={url} target="_blank" rel="noopener">
                  {f?.contentType.startsWith('image/') ? (
                    <Image src={url} h={80} w={86} fit="cover" radius="sm" alt={f.fileName} />
                  ) : (
                    <Stack h={80} align="center" justify="center" gap={2}>
                      <IconFile size={28} stroke={1.5} aria-hidden />
                      <Text size="xs" lineClamp={2} ta="center">{f?.fileName ?? 'PDF'}</Text>
                    </Stack>
                  )}
                </Anchor>
                {!disabled && (
                  <ActionIcon size="sm" variant="filled" color="gray" pos="absolute" top={2} right={2}
                    aria-label={t('cabinet.questionnaires.removeFile', { name: f?.fileName ?? n })}
                    onClick={() => set({ files: names.filter((x) => x !== n) })}>
                    <IconX size={14} />
                  </ActionIcon>
                )}
              </Card>
            )
          })}
        </Group>
      )}
      {!disabled && names.length < max && (
        <FileButton onChange={(f) => void add(f)} accept="image/jpeg,image/png,image/webp,application/pdf" multiple>
          {(props) => (
            <Button {...props} variant="light" leftSection={<IconPhotoPlus size={16} />} loading={upload.isPending} style={{ alignSelf: 'flex-start' }}>
              {t('cabinet.questionnaires.addFiles')}
            </Button>
          )}
        </FileButton>
      )}
      <Text size="xs" c="dimmed">{t('cabinet.questionnaires.filesHint', { n: max })}</Text>
      {error && <Text size="sm" c="red">{error}</Text>}
    </Stack>
  )
}

/**
 * A new response's starting answers: phone questions hold the person's own phone, as the premise question holds the
 * premise; they can change it. A saved response keeps what was saved.
 */
function startAnswers(q: CabinetQuestionnaire, unit: QUnit, phone: string | undefined): QAnswers {
  return unit.response ? unit.response.answers : phoneAnswers(q.schema, phone)
}

/** Answering for one unit: the form, a draft to come back to, and what was sent. */
function UnitForm({ q, unit }: { q: CabinetQuestionnaire; unit: QUnit }) {
  const { t, i18n } = useTranslation()
  const label = useUnitLabel()
  const answer = useAnswerQuestionnaire(q.id)
  const me = useMe()
  const [answers, setAnswers] = useState<QAnswers>(() => startAnswers(q, unit, me.data?.phone))
  // The account may load after the form: fill the phone then, unless the person has typed already.
  const [prefilled, setPrefilled] = useState(Boolean(me.data?.phone))
  if (!prefilled && me.data?.phone) {
    setPrefilled(true)
    if (!unit.response && Object.keys(answers).length === 0) setAnswers(startAnswers(q, unit, me.data.phone))
  }
  const [known, setKnown] = useState<Record<string, QFile>>(() => Object.fromEntries(unit.files.map((f) => [f.name, f])))
  const submitted = unit.response?.state === 'submitted'
  const open = q.state === 'open'
  const [editing, setEditing] = useState(!submitted)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [message, setMessage] = useState<string | null>(null)
  const schema = q.schema ?? { pages: [] }

  const save = (submit: boolean) => {
    setErrors({})
    setMessage(null)
    answer.mutate({ unit: unit.unit, answers, submit }, {
      onSuccess: () => {
        if (submit) setEditing(false)
        notifications.show({ message: t(submit ? 'cabinet.questionnaires.sent' : 'cabinet.questionnaires.saved'), color: 'green' })
      },
      onError: (err) => {
        const fields = fieldErrors(t, err)
        setErrors(fields)
        setMessage(Object.keys(fields).length > 0 ? t('cabinet.questionnaires.checkAnswers') : errorText(t, err))
      },
    })
  }

  const files = (question: QQuestion, a: QAnswer | undefined, set: (a: QAnswer) => void) => (
    <FilesField q={q} unit={unit} question={question} answer={a} set={set} known={known} disabled={!open || !editing}
      onUploaded={(f) => setKnown((k) => ({ ...k, [f.name]: f }))} />
  )

  if (submitted && !editing) {
    const r = unit.response!
    return (
      <Card withBorder data-testid={`unit-${unit.unit}`}>
        <Stack gap="sm">
          <Group gap="xs" wrap="nowrap">
            <IconCheck size={18} color="var(--mantine-color-teal-filled)" aria-hidden />
            <Text>
              {t('cabinet.questionnaires.answered', { date: formatDateTime(r.submittedAt ?? r.updatedAt, i18n.language) })}
              {r.byName && !r.byMe && ` ${t('cabinet.questionnaires.answeredBy', { name: r.byName })}`}
            </Text>
          </Group>
          <Button variant="light" size="xs" onClick={() => setEditing(true)} style={{ alignSelf: 'flex-start' }}>
            {t(open && q.allowEdit ? 'cabinet.questionnaires.change' : 'cabinet.questionnaires.view')}
          </Button>
          {open && !q.allowEdit && <Text size="xs" c="dimmed">{t('cabinet.questionnaires.noEdit')}</Text>}
        </Stack>
      </Card>
    )
  }

  const readOnly = !open || (submitted && !q.allowEdit)
  return (
    <Stack data-testid={`unit-${unit.unit}`}>
      {unit.response && !submitted && unit.response.byName && !unit.response.byMe && (
        <Alert color="blue">{t('cabinet.questionnaires.draftBy', { name: unit.response.byName })}</Alert>
      )}
      <QuestionnaireFill schema={schema} answers={answers} onChange={setAnswers} premise={label(unit)} files={files}
        errors={errors} disabled={readOnly || answer.isPending}
        onSubmit={readOnly ? undefined : () => save(true)} submitting={answer.isPending}
        actions={!readOnly && !submitted ? (
          <Button variant="subtle" leftSection={<IconDeviceFloppy size={16} />} onClick={() => save(false)} loading={answer.isPending}>
            {t('cabinet.questionnaires.saveDraft')}
          </Button>
        ) : undefined} />
      {message && <Alert color="red">{message}</Alert>}
    </Stack>
  )
}

/** The summary of a finished questionnaire that shows its results: counts and numbers, never others' texts. */
function Summary({ id }: { id: number }) {
  const { t } = useTranslation()
  const s = useQuestionnaireSummary(id)
  if (!s.data) return null
  return (
    <Stack gap="sm" data-testid="questionnaire-summary">
      <Title order={2} size="h4">{t('cabinet.questionnaires.results')}</Title>
      <QuestionnaireSummary summary={s.data.summary} />
    </Stack>
  )
}

/** One questionnaire in the cabinet: the form for each of the person's premises (or for the person). */
export function QuestionnairePage() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const q = useMyQuestionnaire(id)
  const label = useUnitLabel()
  const [picked, setPicked] = useState<string | null>(null)
  if (!(id > 0) || (q.error instanceof ApiError && q.error.status === 404)) return <NotFoundPage />
  if (q.isPending) return <Skeleton h={200} radius="md" />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const data = q.data
  const unit = data.units.find((u) => u.unit === picked) ?? data.units[0]
  return (
    <Stack gap="lg">
      <BackLink to="/my/polls">{t('cabinet.questionnaires.back')}</BackLink>
      <Stack gap={4}>
        <Title order={1} size="h2">{data.title}</Title>
        {data.description && <Text style={{ whiteSpace: 'pre-wrap' }}>{data.description}</Text>}
        {data.state === 'open' && data.endsAt && (
          <Text size="sm" c="dimmed">{t('cabinet.questionnaires.until', { date: formatDateTime(data.endsAt, i18n.language) })}</Text>
        )}
        {data.state !== 'open' && <Alert color="gray">{t('cabinet.questionnaires.closedNotice')}</Alert>}
      </Stack>
      {data.units.length > 1 && (
        // One premise per line, so every premise shows on a phone too (a one-row control clipped all but the first two).
        <Radio.Group value={unit?.unit ?? ''} onChange={setPicked} label={t('cabinet.questionnaires.pickUnit')}
          description={t('cabinet.questionnaires.unitsSent', {
            n: data.units.filter((u) => u.response?.state === 'submitted').length, of: data.units.length,
          })}>
          <Stack gap={6} mt="xs">
            {data.units.map((u) => {
              const sent = u.response?.state === 'submitted'
              return (
                <Radio.Card key={u.unit} value={u.unit} radius="md" p="sm" data-testid={`pick-${u.unit}`}>
                  <Group wrap="nowrap" gap="sm">
                    <Radio.Indicator />
                    <Text size="sm" style={{ flex: 1 }}>{label(u)}</Text>
                    {sent && <IconCheck size={18} color="var(--mantine-color-teal-filled)" aria-label={t('cabinet.questionnaires.done')} />}
                  </Group>
                </Radio.Card>
              )
            })}
          </Stack>
        </Radio.Group>
      )}
      {data.state === 'closed' && data.resultsVisible && <Summary id={data.id} />}
      {unit && <UnitForm key={unit.unit} q={data} unit={unit} />}
    </Stack>
  )
}
