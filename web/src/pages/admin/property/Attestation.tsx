import { Button, Checkbox, Collapse, Stack } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../../api/client'
import { RenderedPage } from '../../../components/RenderedPage'
import type { AdminAttestationState } from './adminAttestation'

/** The checkbox "I confirm I may hand over this person's data" with the text behind it, as residents see it. */
export function AdminAttestation({ state, error, tried }: { state: AdminAttestationState; error: unknown; tried: boolean }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  if (!state.shown) return null
  const reason = error instanceof ApiError ? error.fields.attestation : undefined
  const message = reason === 'outdated' || reason === 'invalid' ? t('cabinet.property.form.attestAgain')
    : (tried || reason === 'required') && !state.checked ? t('validation.required') : undefined
  return (
    <Stack gap={4} data-testid="admin-attestation">
      <Checkbox label={t('admin.property.attest')} checked={state.checked} onChange={(e) => state.setChecked(e.currentTarget.checked)} error={message} />
      <Button variant="subtle" size="compact-xs" w="fit-content" onClick={() => setOpen((v) => !v)}>
        {t(open ? 'cabinet.property.form.attestHide' : 'cabinet.property.form.attestShow')}
      </Button>
      <Collapse expanded={open}>
        <RenderedPage html={state.html} />
      </Collapse>
    </Stack>
  )
}
