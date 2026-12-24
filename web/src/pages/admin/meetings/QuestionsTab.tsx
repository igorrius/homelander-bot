import { Accordion, ActionIcon, Anchor, Badge, Button, Card, Group, NumberInput, Select, SimpleGrid, Stack, Switch, Text, Textarea, Tooltip } from '@mantine/core'
import { IconArrowDown, IconArrowUp, IconFile, IconPlus, IconTrash } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { uploadMeetingFile, type MeetingQuestion } from '../../../api/meetings'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { FilesPicker } from '../../../components/FilesPicker'
import { emptyQuestion, type EditedQuestion } from './editedQuestion'
import { MarkdownArea } from './MarkdownArea'

/** The agenda: a question's number is its place in the list. */
export function QuestionsTab({ questions, onChange, opened, onOpened, errors, readOnly }: {
  questions: EditedQuestion[]; onChange(q: EditedQuestion[]): void; opened: string | null; onOpened(key: string | null): void
  errors: Record<string, string>; readOnly: boolean
}) {
  const { t } = useTranslation()
  const set = (i: number, v: Partial<EditedQuestion>) => onChange(questions.map((q, j) => (j === i ? { ...q, ...v } : q)))
  const move = (i: number, by: number) => {
    const out = [...questions]
    const [q] = out.splice(i, 1)
    out.splice(i + by, 0, q)
    onChange(out)
  }
  const add = () => {
    const q = emptyQuestion()
    onChange([...questions, q])
    onOpened(q.key)
  }
  return (
    <Stack>
      {questions.length === 0 && <Card withBorder><Text size="sm" c="dimmed">{t('meetings.question.none')}</Text></Card>}
      {questions.length > 0 && (
        <Card withBorder p={0}><Accordion value={opened} onChange={onOpened}>
          {questions.map((q, i) => {
            const at = `questions.${i}.`
            const bad = Object.keys(errors).some((k) => k.startsWith(at))
            return (
              <Accordion.Item key={q.key} value={q.key} data-testid={`question-${i + 1}`}>
                <Accordion.Control>
                  <Group gap="xs" wrap="nowrap" align="flex-start">
                    <Text fw={600} c={bad ? 'red' : undefined} style={{ flexShrink: 0, minWidth: 24 }}>{i + 1}.</Text>
                    <Stack gap={4} style={{ minWidth: 0 }}>
                      <Text fw={500} c={q.title ? undefined : 'dimmed'} lineClamp={2}>{q.title || t('meetings.question.untitled')}</Text>
                      {(!q.onSheet || q.withdrawn || q.files.length > 0) && (
                        <Group gap={6}>
                          {q.withdrawn && <Badge size="sm" color="orange" variant="light">{t('meetings.question.withdrawnBadge')}</Badge>}
                          {!q.onSheet && <Badge size="sm" color="gray" variant="light">{t('meetings.question.offSheetBadge')}</Badge>}
                          {q.files.length > 0 && <Badge size="sm" color="blue" variant="light">{t('meetings.question.filesBadge', { count: q.files.length })}</Badge>}
                        </Group>
                      )}
                    </Stack>
                  </Group>
                </Accordion.Control>
                <Accordion.Panel>
                  <Stack>
                    <Textarea label={t('meetings.question.title')} value={q.title} autosize minRows={1} maxLength={500} disabled={readOnly}
                      error={errors[`${at}title`]} onChange={(e) => set(i, { title: e.currentTarget.value.replace(/\n/g, ' ') })} />
                    <MarkdownArea label={t('meetings.question.resolution')} description={t('meetings.question.resolutionHint')} value={q.resolution}
                      minRows={4} maxRows={24} maxLength={20000} disabled={readOnly} error={errors[`${at}resolution`]} onChange={(v) => set(i, { resolution: v })} />
                    {readOnly ? (
                      q.files.length > 0 && (
                        <Group gap="md">
                          {q.files.map((f) => (
                            <Anchor key={f.id} href={f.url} target="_blank" rel="noopener" size="sm">
                              <Group gap={4} component="span"><IconFile size={14} />{f.name}</Group>
                            </Anchor>
                          ))}
                        </Group>
                      )
                    ) : (
                      <FilesPicker files={q.files} onChange={(files) => set(i, { files })} upload={uploadMeetingFile} max={10}
                        label={t('meetings.question.attach')} hint={t('meetings.question.attachHint')} error={errors[`${at}files`]} />
                    )}
                    <SimpleGrid cols={{ base: 1, sm: 2 }}>
                      <Select label={t('meetings.question.counting')} description={t('meetings.question.countingHint')} value={q.counting} allowDeselect={false} disabled={readOnly}
                        data={(['area', 'owner'] as const).map((v) => ({ value: v, label: t(`meetings.counting.${v}`) }))}
                        onChange={(v) => set(i, { counting: v as MeetingQuestion['counting'] })} error={errors[`${at}counting`]} />
                      <NumberInput label={t('meetings.question.majority')} description={t('meetings.question.majorityHint')} value={q.majority} min={50} max={75}
                        allowDecimal={false} suffix=" %" disabled={readOnly} error={errors[`${at}majority`]} onChange={(v) => set(i, { majority: Number(v) || 0 })} />
                    </SimpleGrid>
                    <SimpleGrid cols={{ base: 1, sm: 2 }}>
                      <Switch label={t('meetings.question.onSheet')} description={t('meetings.question.onSheetHint')} checked={q.onSheet} disabled={readOnly}
                        onChange={(e) => set(i, { onSheet: e.currentTarget.checked })} />
                      <Switch label={t('meetings.question.withdrawn')} description={t('meetings.question.withdrawnHint')} checked={q.withdrawn} disabled={readOnly || !q.onSheet}
                        onChange={(e) => set(i, { withdrawn: e.currentTarget.checked })} />
                    </SimpleGrid>
                    {!readOnly && (
                      <Group justify="space-between">
                        <Group gap="xs">
                          <Tooltip label={t('meetings.question.up')}>
                            <ActionIcon variant="default" size="lg" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('meetings.question.up')}><IconArrowUp size={16} /></ActionIcon>
                          </Tooltip>
                          <Tooltip label={t('meetings.question.down')}>
                            <ActionIcon variant="default" size="lg" disabled={i === questions.length - 1} onClick={() => move(i, 1)} aria-label={t('meetings.question.down')}><IconArrowDown size={16} /></ActionIcon>
                          </Tooltip>
                        </Group>
                        <ConfirmButton variant="subtle" color="red" leftSection={<IconTrash size={16} />} message={t('meetings.question.deleteConfirm')}
                          onConfirm={() => onChange(questions.filter((_, j) => j !== i))}>{t('meetings.question.delete')}</ConfirmButton>
                      </Group>
                    )}
                  </Stack>
                </Accordion.Panel>
              </Accordion.Item>
            )
          })}
        </Accordion></Card>
      )}
      {errors.questions && <Text size="sm" c="red">{errors.questions}</Text>}
      {!readOnly && <Group><Button variant="light" leftSection={<IconPlus size={16} />} onClick={add} data-testid="question-add">{t('meetings.question.add')}</Button></Group>}
    </Stack>
  )
}
