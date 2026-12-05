import { Alert, Button, Card, Divider, Group, Input, Loader, SegmentedControl, Stack, Switch, TagsInput, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../api/client'
import { usePenaltySettings, useSavePenaltySettings, type PenaltySettings } from '../../api/penalties'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { errorText } from '../../lib/errors'

function Form({ initial }: { initial: PenaltySettings }) {
  const { t } = useTranslation()
  const save = useSavePenaltySettings()
  const [notify, setNotify] = useState(initial.notifyPerson)
  const [quick, setQuick] = useState(initial.quickDurations)
  const [appealsTo, setAppealsTo] = useState(initial.appealsTo)
  const [labelIds, setLabelIds] = useState(initial.appealLabelIds)
  const err = save.error instanceof ApiError ? save.error : null
  const quickError = err?.fields?.quickDurations ? t('admin.penalties.settings.quickInvalid') : undefined
  const labelsField = err?.fields?.appealLabelIds
  const labelsError = labelsField
    ? t(labelsField === 'required' ? 'admin.penalties.settings.appealLabelsRequired' : 'admin.penalties.settings.appealLabelsInvalid')
    : undefined
  const fieldError = quickError ?? labelsError
  const dirty = notify !== initial.notifyPerson || quick.join() !== initial.quickDurations.join() ||
    appealsTo !== initial.appealsTo || labelIds.join() !== initial.appealLabelIds.join()
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack gap="lg">
        <Switch label={t('admin.penalties.settings.notify')} description={t('admin.penalties.settings.notifyHint')} checked={notify}
          onChange={(e) => setNotify(e.currentTarget.checked)} />
        <TagsInput label={t('admin.penalties.settings.quick')} description={t('admin.penalties.settings.quickHint')} value={quick}
          onChange={setQuick} maxTags={6} error={quickError} clearable />
        <Divider />
        <Input.Wrapper label={t('admin.penalties.settings.appealsTo')} description={t('admin.penalties.settings.appealsToHint')}
          inputWrapperOrder={['label', 'input', 'description']}>
          <div>
            <SegmentedControl mt={4} mb={4} value={appealsTo} onChange={(v) => setAppealsTo(v as PenaltySettings['appealsTo'])}
              data={[
                { value: 'admins', label: t('admin.penalties.settings.appealsAdmins') },
                { value: 'labels', label: t('admin.penalties.settings.appealsLabels') },
              ]} />
          </div>
        </Input.Wrapper>
        {appealsTo === 'labels' && (
          <LabelMultiSelect label={t('admin.penalties.settings.appealLabels')} description={t('admin.penalties.settings.appealLabelsHint')}
            value={labelIds} onChange={setLabelIds} error={labelsError} />
        )}
        {save.isError && !fieldError && <Alert color="red" p="xs">{errorText(t, save.error)}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !dirty && <Text size="sm" c="teal">{t('admin.penalties.settings.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate({ notifyPerson: notify, quickDurations: quick, appealsTo,
            appealLabelIds: appealsTo === 'labels' ? labelIds : initial.appealLabelIds })}>
            {t('admin.penalties.settings.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** The penalties module's settings: the notice to the person, the quick durations and where appeals go. */
export function PenaltiesSettings() {
  const { t } = useTranslation()
  const q = usePenaltySettings()
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return <Form initial={q.data} />
}
