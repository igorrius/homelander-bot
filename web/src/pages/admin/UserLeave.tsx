import { Alert, Button, Checkbox, Group, Modal, Stack, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconDoorExit, IconEraser } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMoveOut, useUserAction } from '../../api/admin'
import { useModuleEnabled } from '../../api/modules'
import type { UserCard } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, fullName } from '../../lib/format'

function today(): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** "Moved out": closes the account, takes the person off their premises and, if asked, ends their ownership records. */
export function MoveOutButton({ card, disabled }: { card: UserCard; disabled?: boolean }) {
  const { t } = useTranslation()
  const { user } = card
  const [opened, setOpened] = useState(false)
  const [closeOwnership, setCloseOwnership] = useState(false)
  const [day, setDay] = useState(today())
  const property = useModuleEnabled('property')
  const move = useMoveOut()
  const errs = useApiErrors(move.error)
  const submit = () =>
    move.mutate({ id: user.id, ownershipEnd: closeOwnership ? day : '' }, {
      onSuccess: () => {
        setOpened(false)
        notifications.show({ message: t('admin.user.leave.movedOut'), color: 'green' })
      },
    })
  return (
    <>
      <Button variant="light" color="orange" leftSection={<IconDoorExit size={16} />} disabled={disabled}
        onClick={() => { move.reset(); setOpened(true) }}>
        {t('admin.user.leave.moveOut')}
      </Button>
      <Modal opened={opened} onClose={() => setOpened(false)} title={t('admin.user.leave.moveOutTitle', { name: fullName(user) })} centered>
        <Stack gap="sm">
          <Text size="sm">{t('admin.user.leave.moveOutText')}</Text>
          {property && (
            <>
              <Checkbox label={t('admin.user.leave.closeOwnership')} checked={closeOwnership}
                onChange={(e) => setCloseOwnership(e.currentTarget.checked)} />
              {closeOwnership && (
                <TextInput type="date" label={t('admin.user.leave.ownershipEnd')} description={t('admin.user.leave.ownershipEndHint')}
                  value={day} onChange={(e) => setDay(e.currentTarget.value)} required error={errs.fields.ownershipEnd} />
              )}
            </>
          )}
          <Text size="xs" c="dimmed">{t('admin.user.leave.groupsNote')}</Text>
          {errs.message && <Alert color="red">{errs.message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setOpened(false)}>{t('common.cancel')}</Button>
            <Button color="orange" loading={move.isPending} disabled={closeOwnership && !day} onClick={submit}>
              {t('admin.user.leave.moveOutConfirm')}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  )
}

/** The erase controls: the person's request (with Erase and Decline), an admin's own Erase, or that it was erased. */
export function EraseBlock({ card, canErase, canDecline }: { card: UserCard; canErase: boolean; canDecline: boolean }) {
  const { t, i18n } = useTranslation()
  const { user } = card
  const action = useUserAction()
  // A person who holds a role is refused erasure until their roles are taken away.
  const staff = user.roles.length > 0
  const run = (a: 'erase' | 'erase/decline') =>
    action.mutate({ id: user.id, action: a }, {
      onSuccess: () => notifications.show({ message: t(a === 'erase' ? 'admin.user.leave.erased' : 'admin.user.leave.declined'), color: 'green' }),
    })
  if (user.erasedAt) {
    return (
      <Alert color="gray" icon={<IconEraser size={18} />} data-testid="erased">
        {t('admin.user.leave.erasedAt', { at: formatDateTime(user.erasedAt, i18n.language) })}
      </Alert>
    )
  }
  const eraseButton = canErase && !staff && user.source !== 'bootstrap' && (
    <ConfirmButton size="xs" color="red" variant={user.eraseRequestedAt ? 'filled' : 'subtle'} leftSection={<IconEraser size={14} />}
      disabled={action.isPending} message={t('admin.user.leave.eraseConfirm', { name: fullName(user) })} onConfirm={() => run('erase')}>
      {t('admin.user.leave.erase')}
    </ConfirmButton>
  )
  return (
    <Stack gap="xs">
      {user.eraseRequestedAt ? (
        <Alert color="yellow" icon={<IconEraser size={18} />} title={t('admin.user.leave.requestTitle')} data-testid="erase-request">
          <Stack gap="xs">
            <Text size="sm">{t('admin.user.leave.requestText', { at: formatDateTime(user.eraseRequestedAt, i18n.language) })}</Text>
            {canErase && staff && <Text size="xs" c="dimmed">{t('admin.user.leave.staffFirst')}</Text>}
            {canErase || canDecline ? (
              <Group gap="xs">
                {eraseButton}
                {canDecline && (
                  <ConfirmButton size="xs" variant="default" disabled={action.isPending} message={t('admin.user.leave.declineConfirm')}
                    onConfirm={() => run('erase/decline')}>
                    {t('admin.user.leave.decline')}
                  </ConfirmButton>
                )}
              </Group>
            ) : (
              <Text size="xs" c="dimmed">{t('admin.user.leave.adminsDecide')}</Text>
            )}
          </Stack>
        </Alert>
      ) : (
        eraseButton && <Group>{eraseButton}</Group>
      )}
      {action.error && <Alert color="red">{errorText(t, action.error)}</Alert>}
    </Stack>
  )
}
