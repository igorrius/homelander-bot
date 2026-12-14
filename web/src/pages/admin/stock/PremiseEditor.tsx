import { Alert, Anchor, Button, Group, NumberInput, Select, Stack, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useCreatePremise, useDeletePremise, useUpdatePremise } from '../../../api/stock'
import { premiseTypes, type Entrance, type Premise, type PremiseType } from '../../../api/types'
import { areaToNumber, decimalSeparator, numberToArea } from '../../../lib/area'
import { useApiErrors } from '../../../lib/errors'
import { entranceLabel, premiseLabel } from '../../../lib/premises'
import { useCan } from '../../../lib/permissions'
import { ReadOnly } from '../../../components/ReadOnly'

/** An area input in m² with the language's decimal separator (two decimals at most). */
function AreaInput({ label, value, onChange, error }: { label: string; value: number | string; onChange(v: number | string): void; error?: string }) {
  const { i18n } = useTranslation()
  return (
    <NumberInput label={label} value={value} onChange={onChange} decimalScale={2} allowNegative={false} min={0} max={100000}
      decimalSeparator={decimalSeparator(i18n.language)} hideControls error={error} miw={0} />
  )
}

/**
 * The fields of one premise: in the floor grid's popover (or bottom sheet) and on its card.
 * A new premise (no `premise`) starts from `defaults`; closing without saving creates nothing.
 * `siblings` are the other premises of the house, to check the number as it is typed.
 */
export function PremiseEditor({ premise, defaults, siblings, onDone, onRemoved = onDone, showCardLink = true, variant = 'popover', entrances = [] }: {
  premise?: Premise
  defaults: { houseId: number | null; floor: number | null; number: string; type: PremiseType; entranceId?: number | null }
  siblings: Premise[]
  onDone(): void
  /** After the premise is removed; onDone by default. */
  onRemoved?(): void
  showCardLink?: boolean
  /** The popover shows the total area only; the card also the living area and rooms. */
  variant?: 'popover' | 'card'
  /** The house's entrances: when there are any, the editor picks one (or none). */
  entrances?: Entrance[]
}) {
  const { t } = useTranslation()
  const [number, setNumber] = useState(premise?.number ?? defaults.number)
  const [type, setType] = useState<PremiseType>(premise?.type ?? defaults.type)
  const [floor, setFloor] = useState<number | string>(premise ? (premise.floor ?? '') : (defaults.floor ?? ''))
  const firstEntrance = premise ? premise.entranceId : (defaults.entranceId ?? null)
  const [entrance, setEntrance] = useState<string>(firstEntrance === null ? 'none' : String(firstEntrance))
  const [notes, setNotes] = useState(premise?.notes ?? '')
  const [areaTotal, setAreaTotal] = useState<number | string>(areaToNumber(premise?.areaTotal))
  const [areaLiving, setAreaLiving] = useState<number | string>(areaToNumber(premise?.areaLiving))
  const [rooms, setRooms] = useState<number | string>(premise?.rooms ?? '')
  const card = variant === 'card'
  // Removing asks right here: a dialog would count as a click outside the popover and close it.
  const [confirming, setConfirming] = useState(false)
  const create = useCreatePremise()
  const update = useUpdatePremise()
  const remove = useDeletePremise()
  const busy = create.isPending || update.isPending
  const { message, fields } = useApiErrors(create.error ?? update.error ?? remove.error)
  // Every staff role reads the stock; changing it is stock.manage.
  const readOnly = !useCan('stock.manage')
  const trimmed = number.trim()
  const taken = trimmed !== '' && siblings.some((p) => p.number === trimmed && p.id !== premise?.id)
  const floorValue = floor === '' ? null : Number(floor)
  const total = numberToArea(areaTotal)
  const living = numberToArea(areaLiving)
  const livingBad = card && total !== null && living !== null && living > total
  const blocked = taken || livingBad || trimmed === ''
  const done = () => {
    notifications.show({ message: t('admin.stock.saved'), color: 'green' })
    onDone()
  }
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (blocked) return
    const body = {
      number: trimmed, type, floor: floorValue, notes: notes.trim(), areaTotal: total,
      ...(card ? { areaLiving: living, rooms: rooms === '' ? null : Number(rooms) } : {}),
      ...(entrances.length > 0 ? { entranceId: entrance === 'none' ? null : Number(entrance) } : {}),
    }
    if (premise) update.mutate({ id: premise.id, ...body }, { onSuccess: done })
    else create.mutate({ houseId: defaults.houseId, ...body }, { onSuccess: done })
  }
  return (
    <ReadOnly readOnly={readOnly}>
    <form onSubmit={onSubmit}>
      <Stack gap="xs">
        <Group grow align="flex-start" gap="xs" wrap="nowrap">
          <TextInput label={t('admin.stock.number')} value={number} onChange={(e) => setNumber(e.currentTarget.value)} data-autofocus
            error={taken ? t('admin.stock.numberTaken') : fields.number} maxLength={16} miw={0} />
          <NumberInput label={t('admin.stock.floor')} value={floor} onChange={setFloor} allowDecimal={false} min={-200} max={200}
            error={fields.floor} miw={0} />
        </Group>
        <Group grow align="flex-start" gap="xs" wrap="nowrap">
          {entrances.length > 0 && (
            <Select label={t('admin.stock.entrance')} value={entrance} onChange={(v) => v && setEntrance(v)} allowDeselect={false}
              data={[...entrances.map((e) => ({ value: String(e.id), label: entranceLabel(t, e) })), { value: 'none', label: t('premise.noEntrance') }]}
              error={fields.entranceId} comboboxProps={{ withinPortal: false }} miw={0} />
          )}
          <Select label={t('admin.stock.type')} value={type} onChange={(v) => v && setType(v as PremiseType)} allowDeselect={false}
            data={premiseTypes.map((x) => ({ value: x, label: t(`premise.type.${x}`) }))} error={fields.type}
            comboboxProps={{ withinPortal: false }} miw={0} />
        </Group>
        {card ? (
          <Group grow align="flex-end" gap="xs" wrap="nowrap">
            <AreaInput label={t('admin.stock.areaTotalShort')} value={areaTotal} onChange={setAreaTotal} error={fields.areaTotal} />
            <AreaInput label={t('admin.stock.areaLivingShort')} value={areaLiving} onChange={setAreaLiving}
              error={livingBad ? t('validation.more_than_total') : fields.areaLiving} />
            <NumberInput label={t('admin.stock.rooms')} value={rooms} onChange={setRooms} allowDecimal={false} allowNegative={false}
              min={0} max={50} hideControls error={fields.rooms} miw={0} />
          </Group>
        ) : (
          <AreaInput label={t('admin.stock.areaTotal')} value={areaTotal} onChange={setAreaTotal} error={fields.areaTotal ?? fields.areaLiving} />
        )}
        <TextInput label={t('admin.stock.notes')} value={notes} onChange={(e) => setNotes(e.currentTarget.value)} error={fields.notes} maxLength={500} />
        {(message || fields.premise) && <Alert color="red" p="xs">{fields.premise ? t('admin.stock.inUse') : message}</Alert>}
        {premise && confirming ? (
          <Group justify="space-between" gap="xs" wrap="nowrap">
            <Text size="sm">{t('admin.stock.removeConfirm', { label: premiseLabel(t, premise) })}</Text>
            <Group gap="xs" wrap="nowrap">
              <Button size="xs" variant="default" onClick={() => setConfirming(false)}>{t('common.cancel')}</Button>
              <Button size="xs" color="red" loading={remove.isPending} onClick={() => remove.mutate(premise.id, { onSuccess: onRemoved })}>
                {t('common.delete')}
              </Button>
            </Group>
          </Group>
        ) : (
        <Group justify="space-between" gap="xs">
          {!readOnly && (
            <Group gap="xs">
              <Button type="submit" size="xs" loading={busy} disabled={blocked}>{t('common.save')}</Button>
              {premise && (
                <Button size="xs" variant="subtle" color="red" onClick={() => setConfirming(true)}>{t('common.delete')}</Button>
              )}
            </Group>
          )}
          {premise && showCardLink && (
            <Anchor component={Link} to={`/admin/premises/${premise.id}`} size="sm">{t('admin.stock.card')}</Anchor>
          )}
        </Group>
        )}
      </Stack>
    </form>
    </ReadOnly>
  )
}
