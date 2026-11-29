import { Alert, Button, Card, Group, Loader, Stack, Switch, TagsInput, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../api/client'
import { usePenaltySettings, useSavePenaltySettings, type PenaltySettings } from '../../api/penalties'
import { errorText } from '../../lib/errors'

function Form({ initial }: { initial: PenaltySettings }) {
  const { t } = useTranslation()
  const save = useSavePenaltySettings()
  const [notify, setNotify] = useState(initial.notifyPerson)
  const [quick, setQuick] = useState(initial.quickDurations)
  const err = save.error instanceof ApiError ? save.error : null
  const quickError = err?.fields?.quickDurations ? t('admin.penalties.settings.quickInvalid') : undefined
  const dirty = notify !== initial.notifyPerson || quick.join() !== initial.quickDurations.join()
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack gap="lg">
        <Switch label={t('admin.penalties.settings.notify')} description={t('admin.penalties.settings.notifyHint')} checked={notify}
          onChange={(e) => setNotify(e.currentTarget.checked)} />
        <TagsInput label={t('admin.penalties.settings.quick')} description={t('admin.penalties.settings.quickHint')} value={quick}
          onChange={setQuick} maxTags={6} error={quickError} clearable />
        {save.isError && !quickError && <Alert color="red" p="xs">{errorText(t, save.error)}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !dirty && <Text size="sm" c="teal">{t('admin.penalties.settings.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate({ notifyPerson: notify, quickDurations: quick })}>
            {t('admin.penalties.settings.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** The penalties module's settings: the notice to the person and the quick durations. */
export function PenaltiesSettings() {
  const { t } = useTranslation()
  const q = usePenaltySettings()
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return <Form initial={q.data} />
}
