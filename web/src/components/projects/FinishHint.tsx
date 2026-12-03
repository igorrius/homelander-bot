import { Alert, Button, Group, Text } from '@mantine/core'
import { IconFlag } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useUpdateProject, type Project } from '../../api/projects'
import { errorText } from '../../lib/errors'

/**
 * Every stage not cancelled is Done but the project is not (owner, 2026-12-03): a gentle hint with a button that
 * sets the status to Done, the same change as the status select. Only for those who may change the status.
 */
export function FinishHint({ p }: { p: Project }) {
  const { t } = useTranslation()
  const update = useUpdateProject(p.id)
  if (!p.readyToFinish || !p.can.edit) return null
  return (
    <Alert color="teal" icon={<IconFlag size={18} />} data-testid="finish-hint">
      <Group justify="space-between" gap="sm">
        <Text size="sm">{t('manage.finish.hint')}</Text>
        <Button size="xs" loading={update.isPending} onClick={() => update.mutate({ status: 'done' })} data-testid="finish-project">
          {t('manage.finish.button')}
        </Button>
      </Group>
      {update.error && <Text size="sm" c="red" mt="xs">{errorText(t, update.error)}</Text>}
    </Alert>
  )
}
