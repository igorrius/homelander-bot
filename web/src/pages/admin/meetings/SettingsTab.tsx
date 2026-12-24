import { Card, Checkbox, MultiSelect, Radio, SegmentedControl, SimpleGrid, Stack, Switch, Text, TextInput, Title } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { useTranslation } from 'react-i18next'
import { useHouses } from '../../../api/admin'
import { useOwnershipFields } from '../../../api/fields'
import type { MeetingSettings } from '../../../api/meetings'
import { LabelMultiSelect } from '../../../components/LabelPicker'
import { premiseTypes } from '../../../api/types'
import { useLocalized } from '../../../lib/localized'

const presets = ['for', 'support'] as const

/** The rules of this voting; the community sets them for each. */
export function SettingsTab({ value: s, onChange, errors, readOnly }: { value: MeetingSettings; onChange(s: MeetingSettings): void; errors: Record<string, string>; readOnly: boolean }) {
  const { t } = useTranslation()
  const narrow = useMediaQuery('(max-width: 48em)')
  const houses = (useHouses().data ?? []).filter((h) => !h.archived || s.houseIds.includes(h.id))
  const fields = useOwnershipFields().filter((f) => !f.sensitive)
  const label = useLocalized()
  const set = (v: Partial<MeetingSettings>) => onChange({ ...s, ...v })
  const words = (v: Partial<MeetingSettings['answers']>) => set({ answers: { ...s.answers, ...v } })
  const preset = presets.find((p) => s.answers.for === t(`meetings.answers.${p}.for`) && s.answers.against === t(`meetings.answers.${p}.against`)) ?? 'own'
  const seen = (key: 'results' | 'turnout') => (
    <Radio.Group label={t(`meetings.settings.${key}`)} description={t(`meetings.settings.${key}Hint`)} value={s[key]} error={errors[`settings.${key}`]}
      onChange={(v) => set({ [key]: v })}>
      <Stack gap="xs" mt="xs">
        {(['residents', 'staff'] as const).map((v) => <Radio key={v} value={v} label={t(`meetings.seen.${v}`)} disabled={readOnly} />)}
      </Stack>
    </Radio.Group>
  )
  return (
    <Stack>
      <Card withBorder data-testid="meeting-people">
        <Stack>
          <Title order={3} size="h5">{t('meetings.trial.title')}</Title>
          <Switch label={t('meetings.trial.on')} description={t('meetings.trial.hint')} checked={s.trial} disabled={readOnly} data-testid="meeting-trial"
            onChange={(e) => set({ trial: e.currentTarget.checked })} />
          {!s.trial && (
            <Radio.Group label={t('meetings.tell.title')} description={t('meetings.tell.hint')} value={s.tell} error={errors['settings.tell']}
              onChange={(v) => set({ tell: v as MeetingSettings['tell'] })}>
              <Stack gap="xs" mt="xs">
                {(['voters', 'labels', 'nobody'] as const).map((v) => <Radio key={v} value={v} label={t(`meetings.tell.${v}`)} disabled={readOnly} />)}
              </Stack>
            </Radio.Group>
          )}
          {(s.trial || s.tell === 'labels') && (
            <LabelMultiSelect label={t(s.trial ? 'meetings.trial.labels' : 'meetings.tell.pick')} description={t('meetings.trial.labelsHint')} value={s.labelIds}
              onChange={(labelIds) => set({ labelIds })} error={errors['settings.labelIds']} disabled={readOnly} />
          )}
        </Stack>
      </Card>
      <Card withBorder>
        <Stack>
          <Title order={3} size="h5">{t('meetings.settings.answers')}</Title>
          <Text size="sm" c="dimmed">{t('meetings.settings.answersHint')}</Text>
          <SegmentedControl fullWidth value={preset} disabled={readOnly} orientation={narrow ? 'vertical' : 'horizontal'}
            onChange={(p) => (p === 'own' ? words({ for: '', against: '' }) : words({ for: t(`meetings.answers.${p}.for`), against: t(`meetings.answers.${p}.against`) }))}
            data={[...presets.map((p) => ({ value: p, label: `${t(`meetings.answers.${p}.for`)} / ${t(`meetings.answers.${p}.against`)}` })), { value: 'own', label: t('meetings.answers.own') }]} />
          <SimpleGrid cols={{ base: 1, sm: 3 }}>
            <TextInput label={t('meetings.settings.for')} value={s.answers.for} maxLength={30} required disabled={readOnly} error={errors['settings.answers.for']}
              onChange={(e) => words({ for: e.currentTarget.value })} />
            <TextInput label={t('meetings.settings.against')} value={s.answers.against} maxLength={30} required disabled={readOnly} error={errors['settings.answers.against']}
              onChange={(e) => words({ against: e.currentTarget.value })} />
            <TextInput label={t('meetings.settings.abstain')} value={s.answers.abstain} maxLength={30} disabled={readOnly} error={errors['settings.answers.abstain']}
              placeholder={t('meetings.settings.abstainNone')} onChange={(e) => words({ abstain: e.currentTarget.value })} />
          </SimpleGrid>
          <Text size="xs" c="dimmed">{t('meetings.settings.abstainHint')}</Text>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack>
          <Title order={3} size="h5">{t('meetings.settings.who')}</Title>
          {!s.trial && <Checkbox.Group label={t('meetings.settings.types')} description={t('meetings.settings.typesHint')} value={s.types} error={errors['settings.types']}
            onChange={(v) => set({ types: premiseTypes.filter((x) => v.includes(x)) })}>
            <SimpleGrid cols={{ base: 2, sm: 5 }} spacing="sm" mt="xs">
              {premiseTypes.map((x) => <Checkbox key={x} value={x} label={t(`premise.types.${x}`)} disabled={readOnly} />)}
            </SimpleGrid>
          </Checkbox.Group>}
          {!s.trial && houses.length > 1 && (
            <MultiSelect label={t('meetings.settings.houses')} placeholder={s.houseIds.length === 0 ? t('meetings.settings.allHouses') : undefined} disabled={readOnly}
              data={houses.map((h) => ({ value: String(h.id), label: h.name }))} value={s.houseIds.map(String)} clearable error={errors['settings.houseIds']}
              onChange={(v) => set({ houseIds: v.map(Number) })} />
          )}
          {fields.length > 0 && (
            <MultiSelect label={t('meetings.settings.fields')} description={t('meetings.settings.fieldsHint')} disabled={readOnly} error={errors['settings.fieldIds']}
              data={fields.map((f) => ({ value: String(f.id), label: label(f.names) }))} value={s.fieldIds.map(String)} clearable maxValues={5}
              onChange={(v) => set({ fieldIds: v.map(Number) })} />
          )}
          <Radio.Group label={t('meetings.settings.sheet')} value={s.sheet} onChange={(v) => set({ sheet: v as MeetingSettings['sheet'] })} error={errors['settings.sheet']}>
            <Stack gap="xs" mt="xs">
              {(['each', 'one'] as const).map((v) => (
                <Radio key={v} value={v} label={t(`meetings.sheets.${v}`)} description={t(`meetings.sheets.${v}Hint`)} disabled={readOnly} />
              ))}
            </Stack>
          </Radio.Group>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack>
          <Title order={3} size="h5">{t('meetings.settings.during')}</Title>
          <Switch label={t('meetings.settings.revote')} description={t('meetings.settings.revoteHint')} checked={s.revote} disabled={readOnly}
            onChange={(e) => set({ revote: e.currentTarget.checked })} />
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            {seen('results')}
            {seen('turnout')}
          </SimpleGrid>
        </Stack>
      </Card>
    </Stack>
  )
}
