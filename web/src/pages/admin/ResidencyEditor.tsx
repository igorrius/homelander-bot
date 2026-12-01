import { Alert, Button, Group, Select } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { ResidencyInput } from '../../api/admin'
import { searchAdminPremises } from '../../api/stock'
import type { PremiseHit, ResidencyStatus } from '../../api/types'
import { PremisePicker } from '../../components/PremisePicker'
import { useApiErrors } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'

/** The premise (found by its number, any type) and residency status of one residency. */
export function ResidencyEditor({ initial, statuses, busy, error, onSave, onCancel }: {
  initial?: ResidencyInput & { premise: PremiseHit }
  statuses: ResidencyStatus[]
  busy: boolean
  error: unknown
  onSave(v: ResidencyInput): void
  onCancel(): void
}) {
  const { t } = useTranslation()
  const text = useLocalized()
  const [premiseId, setPremiseId] = useState<number | null>(initial?.premiseId ?? null)
  const [statusId, setStatusId] = useState(initial ? String(initial.statusId) : null)
  const { message, fields } = useApiErrors(error)
  const complete = premiseId && statusId
  return (
    <Group align="flex-end" wrap="wrap">
      <PremisePicker label={t('admin.user.premise')} placeholder={t('register.apartmentPlaceholder')} value={premiseId}
        initial={initial?.premise} onChange={(id) => setPremiseId(id)} search={searchAdminPremises} error={fields.premiseId} w={260} />
      <Select label={t('admin.user.residencyStatus')} data={statuses.map((s) => ({ value: String(s.id), label: text(s.names) || s.code }))}
        value={statusId} onChange={setStatusId} error={fields.statusId} allowDeselect={false} w={180} />
      <Button loading={busy} disabled={!complete} onClick={() => onSave({ premiseId: Number(premiseId), statusId: Number(statusId) })}>
        {t('admin.user.saveResidency')}
      </Button>
      <Button variant="default" onClick={onCancel}>
        {t('common.cancel')}
      </Button>
      {message && <Alert color="red" w="100%">{message}</Alert>}
    </Group>
  )
}
