import { Alert, Button, Group, Popover, Stack, Text, TextInput, UnstyledButton } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconPencil } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useDeleteEntrance, useRenameEntrance } from '../../../api/stock'
import type { Entrance } from '../../../api/types'
import { useApiErrors } from '../../../lib/errors'
import { entranceLabel } from '../../../lib/premises'
import classes from './FloorGrid.module.css'
import { useCan } from '../../../lib/permissions'

/**
 * The header of an entrance's column group in the floor grid: its name; clicking it opens a small
 * popover to rename it (empty = "Entrance N") or remove it while no premise is in it.
 */
export function EntranceHeader({ entrance }: { entrance: Entrance }) {
  const { t } = useTranslation()
  const [opened, setOpened] = useState(false)
  const [name, setName] = useState(entrance.name)
  const rename = useRenameEntrance()
  const remove = useDeleteEntrance()
  const { message, fields } = useApiErrors(rename.error ?? remove.error)
  const label = entranceLabel(t, entrance)
  const mayEdit = useCan('stock.manage')
  const plain = entranceLabel(t, { number: entrance.number, name: '' })
  const open = () => {
    setName(entrance.name)
    rename.reset()
    remove.reset()
    setOpened(true)
  }
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    rename.mutate({ id: entrance.id, name: name.trim() }, {
      onSuccess: () => {
        setOpened(false)
        notifications.show({ color: 'green', message: t('admin.stock.saved') })
      },
    })
  }
  if (!mayEdit) {
    return (
      <span className={classes.headButton} title={label}>
        <span className={classes.headText}>{label}</span>
      </span>
    )
  }
  return (
    <Popover opened={opened} onChange={setOpened} position="bottom-start" withArrow trapFocus shadow="md" width={280}
      middlewares={{ flip: true, shift: { padding: 8 } }} returnFocus>
      <Popover.Target>
        <UnstyledButton className={classes.headButton} onClick={() => (opened ? setOpened(false) : open())}
          aria-label={t('admin.stock.entranceRename', { label })} title={label}>
          <span className={classes.headText}>{label}</span>
          <IconPencil size={12} className={classes.headIcon} aria-hidden />
        </UnstyledButton>
      </Popover.Target>
      <Popover.Dropdown data-testid="entrance-popover">
        <form onSubmit={onSubmit}>
          <Stack gap="xs">
            <TextInput label={t('admin.stock.entranceName')} value={name} onChange={(e) => setName(e.currentTarget.value)} data-autofocus
              placeholder={plain} description={t('admin.stock.entranceNameHint', { label: plain })} maxLength={40} error={fields.name} />
            {entrance.premises > 0 && <Text size="xs" c="dimmed">{t('admin.stock.entranceInUse')}</Text>}
            {message && !fields.name && <Alert color="red" p="xs">{fields.entrance ? t('admin.stock.entranceInUse') : message}</Alert>}
            <Group justify="space-between" gap="xs">
              <Button type="submit" size="xs" loading={rename.isPending}>{t('common.save')}</Button>
              <Button size="xs" variant="subtle" color="red" disabled={entrance.premises > 0} loading={remove.isPending}
                onClick={() => remove.mutate(entrance.id, {
                  onSuccess: () => {
                    setOpened(false)
                    notifications.show({ color: 'green', message: t('admin.stock.entranceRemoved') })
                  },
                })}>
                {t('common.delete')}
              </Button>
            </Group>
          </Stack>
        </form>
      </Popover.Dropdown>
    </Popover>
  )
}
