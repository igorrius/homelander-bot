import { Button, Group, Modal, Stack, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconEye, IconEyeOff, IconPencil } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useRevealOwnerTaxId, useSetOwnerTaxId, type Owner } from '../../../api/property'
import { ApiError } from '../../../api/client'
import { errorText } from '../../../lib/errors'
import { useCan } from '../../../lib/permissions'

/**
 * The owner's taxpayer number (ІПН). The card never carries it: without property.sensitive only "set / not set" shows;
 * with it, «Показати» asks the server for the number (the server writes that look to the audit log) and the number
 * stays on screen until hidden. Entering or changing it needs the same permission.
 */
export function OwnerTaxId({ owner }: { owner: Owner }) {
  const { t } = useTranslation()
  const allowed = useCan('property.sensitive')
  const reveal = useRevealOwnerTaxId()
  const [shown, setShown] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  if (!allowed) {
    return (
      <div data-testid="owner-tax-id">
        <Text size="xs" c="dimmed">{t('admin.property.taxId')}</Text>
        <Text size="sm">{owner.hasTaxId ? t('admin.property.taxIdSet') : '—'}</Text>
      </div>
    )
  }
  const show = () => reveal.mutate(owner.id, {
    onSuccess: (r) => setShown(r.taxId),
    onError: (e) => notifications.show({ message: errorText(t, e), color: 'red' }),
  })
  return (
    <div data-testid="owner-tax-id">
      <Text size="xs" c="dimmed">{t('admin.property.taxId')}</Text>
      <Group gap="xs" wrap="nowrap">
        <Text size="sm" ff={owner.hasTaxId ? 'monospace' : undefined} data-testid="owner-tax-id-value">
          {owner.hasTaxId ? (shown ?? '••••••••••') : '—'}
        </Text>
        {owner.hasTaxId && (shown === null
          ? <Button size="compact-xs" variant="subtle" leftSection={<IconEye size={14} />} loading={reveal.isPending}
              onClick={show} data-testid="owner-tax-id-show">{t('admin.property.taxIdShow')}</Button>
          : <Button size="compact-xs" variant="subtle" leftSection={<IconEyeOff size={14} />} onClick={() => setShown(null)}>
              {t('admin.property.taxIdHide')}</Button>)}
        <Button size="compact-xs" variant="subtle" leftSection={<IconPencil size={14} />} onClick={() => setEditing(true)}
          data-testid="owner-tax-id-edit">{owner.hasTaxId ? t('admin.property.edit') : t('admin.property.taxIdAdd')}</Button>
      </Group>
      {owner.hasTaxId && <Text size="xs" c="dimmed">{t('admin.property.taxIdLogged')}</Text>}
      {editing && <TaxIdModal owner={owner} onClose={(saved) => { setEditing(false); if (saved) setShown(null) }} />}
    </div>
  )
}

function TaxIdModal({ owner, onClose }: { owner: Owner; onClose: (saved: boolean) => void }) {
  const { t } = useTranslation()
  const save = useSetOwnerTaxId()
  const [value, setValue] = useState('')
  const submit = (taxId: string) => save.mutate({ id: owner.id, taxId }, {
    onSuccess: () => {
      notifications.show({ message: t('admin.property.saved'), color: 'green' })
      onClose(true)
    },
  })
  const reason = save.error instanceof ApiError ? save.error.fields.taxId : undefined
  const error = reason ? t(`admin.property.taxIdError.${reason}`, { defaultValue: t('validation.invalid') })
    : save.error ? errorText(t, save.error) : undefined
  return (
    <Modal opened onClose={() => onClose(false)} title={t('admin.property.taxIdTitle')}>
      <Stack>
        <Text size="sm" c="dimmed">{t('admin.property.taxIdHint')}</Text>
        <TextInput label={t('admin.property.taxId')} value={value} onChange={(e) => setValue(e.currentTarget.value)}
          inputMode="numeric" autoComplete="off" data-autofocus data-testid="owner-tax-id-input"
          error={error} />
        <Group justify="space-between">
          {owner.hasTaxId
            ? <Button variant="subtle" color="red" onClick={() => submit('')} loading={save.isPending}>{t('admin.property.taxIdClear')}</Button>
            : <span />}
          <Button onClick={() => submit(value)} loading={save.isPending} disabled={value.trim() === ''}
            data-testid="owner-tax-id-save">{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}
