import { Alert, Button, Group, Modal, Stack, Switch, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { cardChanged, useAddUser } from '../../api/admin'
import { useRoles } from '../../api/roles'
import { api } from '../../api/client'
import type { UserCard } from '../../api/types'
import { errorText, useApiErrors } from '../../lib/errors'
import { useOnce } from '../../lib/useOnce'
import { adminRoleKey, can, canAll } from '../../lib/permissions'
import { useMe } from '../../api/public'

/** Adds a user directly (no application), an Administrator if asked; the card opens on success. */
export function AddUserModal({ opened, onClose }: { opened: boolean; onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const add = useAddUser()
  const qc = useQueryClient()
  const [phone, setPhone] = useState('')
  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [administrator, setAdministrator] = useState(false)
  // Only an Administrator gives Administrator; residency comes with a premise, on the card.
  const me = useMe().data
  const mayAssign = can(me, 'roles.assign') && canAll(me)
  const adminRole = useRoles(mayAssign).data?.find((r) => r.key === adminRoleKey)
  const { message, fields } = useApiErrors(add.error)
  const save = useOnce(async () => {
    const card = await add.mutateAsync({ phone: phone.trim(), firstName: firstName.trim(), lastName: lastName.trim() })
    if (administrator && adminRole) {
      try {
        cardChanged(qc, await api<UserCard>(`/admin/users/${card.user.id}/roles`, { method: 'POST', body: JSON.stringify({ roleId: adminRole.id }) }))
      } catch (err) {
        // The person is added either way: the card shows them, and the role can be given there.
        notifications.show({ message: errorText(t, err), color: 'red' })
      }
    }
    navigate(`/admin/users/${card.user.id}`)
  })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    save()
  }
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.users.add')} centered>
      <form onSubmit={onSubmit}>
        <Stack>
          <TextInput label={t('register.phone')} placeholder={t('login.phonePlaceholder')} type="tel" value={phone}
            onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone} data-autofocus />
          <TextInput label={t('register.firstName')} value={firstName} onChange={(e) => setFirstName(e.currentTarget.value)} error={fields.firstName} />
          <TextInput label={t('register.lastName')} value={lastName} onChange={(e) => setLastName(e.currentTarget.value)} error={fields.lastName} />
          {mayAssign && adminRole && (
            <Switch label={t('admin.user.administrator')} description={t('admin.user.administratorHint')} checked={administrator}
              onChange={(e) => setAdministrator(e.currentTarget.checked)} />
          )}
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" loading={add.isPending}>
              {t('common.save')}
            </Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
