import { Alert, Button, Checkbox, CloseButton, CopyButton, Group, Modal, NumberInput, Paper, Select, Stack, Text, TextInput } from '@mantine/core'
import { IconCheck, IconCopy, IconPlus } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useStatuses } from '../../api/admin'
import { invitationDefaultDays, invitationMaxDays, useActivateInvitation, useCreateInvitation, type CreatedInvitation } from '../../api/invitations'
import { useMe } from '../../api/public'
import { usePermissionCatalog, useRoles } from '../../api/roles'
import { searchAdminPremises } from '../../api/stock'
import type { PermissionDef, Role } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { DateTimeInput } from '../../components/DateTimeInput'
import { PremisePicker } from '../../components/PremisePicker'
import { QrLink } from '../../components/QrLink'
import { fromDateTimeLocal } from '../../lib/datetimeLocal'
import { errorText, useApiErrors } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { adminRoleKey, can, coversRoles, effective, roleName } from '../../lib/permissions'
import { useOnce } from '../../lib/useOnce'

/**
 * Whether an invitation giving role must name the phone that accepts it (spec §6): the Administrator, or a role that
 * gives (with what its permissions imply) a risk-flagged permission. The server checks the same.
 */
function needsPhone(role: Role, catalog: readonly PermissionDef[]): boolean {
  if (role.key === adminRoleKey || role.permissions.includes('*')) return true
  const risky = new Set(catalog.filter((d) => d.risk).map((d) => d.key as string))
  return [...effective(role.permissions, catalog)].some((p) => risky.has(p))
}

/** Invites a person (roles and access, spec §6): staff with roles, residents with premises, and the one-time link once made. */
export function InviteModal({ opened, onClose }: { opened: boolean; onClose(): void }) {
  const { t } = useTranslation()
  return (
    <Modal opened={opened} onClose={onClose} title={t('admin.invite.person')} centered size="lg">
      <InviteBody onClose={onClose} />
    </Modal>
  )
}

/** One premise row of the form: the premise (null until picked) and the residency status. */
interface PremiseRow {
  key: number
  premiseId: number | null
  statusId: string | null
}

function InviteBody({ onClose }: { onClose(): void }) {
  const [created, setCreated] = useState<CreatedInvitation | null>(null)
  return created ? <InviteResult created={created} onClose={onClose} /> : <InviteForm onCreated={setCreated} onCancel={onClose} />
}

function InviteForm({ onCreated, onCancel }: { onCreated(c: CreatedInvitation): void; onCancel(): void }) {
  const { t } = useTranslation()
  const text = useLocalized()
  const me = useMe().data
  const create = useCreateInvitation()
  // Roles need roles.assign; only those the viewer's rights cover are offered (Administrator only to an Administrator).
  const mayAssign = can(me, 'roles.assign')
  const roles = useRoles(mayAssign)
  const catalog = usePermissionCatalog().data ?? []
  // Residents comes with a premise, never by hand.
  const offered = mayAssign ? (roles.data ?? []).filter((r) => !r.automatic && coversRoles(me, { roles: [r] }, roles.data)) : []
  const statuses = (useStatuses().data ?? []).filter((s) => !s.archived)

  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [phone, setPhone] = useState('')
  const [roleIds, setRoleIds] = useState<string[]>([])
  const [rows, setRows] = useState<PremiseRow[]>([])
  const [nextKey, setNextKey] = useState(1)
  const [days, setDays] = useState<number | string>(invitationDefaultDays)
  const [until, setUntil] = useState('')
  const [badUntil, setBadUntil] = useState(false)
  const { message, fields } = useApiErrors(create.error)

  const chosen = offered.filter((r) => roleIds.includes(String(r.id)))
  const phoneRequired = chosen.some((r) => needsPhone(r, catalog))
  // Roles may end by themselves, all but Administrator; a premise never does.
  const mayEnd = chosen.length > 0 && !chosen.some((r) => r.key === adminRoleKey)
  const daysValid = Number.isInteger(Number(days)) && Number(days) >= 1 && Number(days) <= invitationMaxDays
  const ready = firstName.trim() !== '' && (chosen.length > 0 || rows.length > 0) && rows.every((r) => r.premiseId && r.statusId) &&
    (!phoneRequired || phone.trim() !== '') && daysValid && !(mayEnd && badUntil)

  const setRow = (key: number, change: Partial<PremiseRow>) => setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...change } : r)))
  const addRow = () => {
    setRows((rs) => [...rs, { key: nextKey, premiseId: null, statusId: statuses[0] ? String(statuses[0].id) : null }])
    setNextKey((k) => k + 1)
  }
  const save = useOnce(async () => {
    onCreated(await create.mutateAsync({
      firstName: firstName.trim(), lastName: lastName.trim(), phone: phone.trim(), roleIds: chosen.map((r) => r.id),
      premises: rows.map((r) => ({ premiseId: Number(r.premiseId), statusId: Number(r.statusId) })), days: Number(days),
      accessUntil: (mayEnd && fromDateTimeLocal(until)) || undefined,
    }))
  })
  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (ready) save()
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <Text size="sm" c="dimmed">{t('admin.invite.intro')}</Text>
        <Group grow align="flex-start">
          <TextInput label={t('register.firstName')} value={firstName} onChange={(e) => setFirstName(e.currentTarget.value)} error={fields.firstName} data-autofocus />
          <TextInput label={t('register.lastName')} value={lastName} onChange={(e) => setLastName(e.currentTarget.value)} error={fields.lastName} />
        </Group>
        {offered.length > 0 && (
          <Checkbox.Group label={t('admin.invite.roles')} description={t('admin.invite.rolesHint')} value={roleIds} onChange={setRoleIds} error={fields.roleIds}>
            <Stack gap={6} mt="xs">
              {offered.map((r) => (
                <Checkbox key={r.id} value={String(r.id)} label={roleName(t, r)} />
              ))}
            </Stack>
          </Checkbox.Group>
        )}
        {mayEnd && (
          <DateTimeInput label={t('admin.invite.until')} description={t('admin.invite.untilHint')} value={until}
            onChange={(v, bad) => { setUntil(v); setBadUntil(bad) }} error={fields.accessUntil} />
        )}
        <TextInput label={t('register.phone')} placeholder={t('login.phonePlaceholder')} type="tel" value={phone} required={phoneRequired}
          description={t(phoneRequired ? 'admin.invite.phoneRequired' : 'admin.invite.phoneHint')}
          onChange={(e) => setPhone(e.currentTarget.value)} error={fields.phone} />
        <Stack gap="xs">
          <Text size="sm" fw={500}>{t('admin.invite.premises')}</Text>
          {rows.map((r, i) => (
            <Group key={r.key} align="flex-end" wrap="wrap">
              <PremisePicker label={t('admin.user.premise')} placeholder={t('register.apartmentPlaceholder')} value={r.premiseId}
                onChange={(id) => setRow(r.key, { premiseId: id })} search={searchAdminPremises} error={fields[`premises.${i}.premiseId`]} w={260} />
              <Select label={t('admin.user.residencyStatus')} data={statuses.map((s) => ({ value: String(s.id), label: text(s.names) || s.code }))}
                value={r.statusId} onChange={(v) => setRow(r.key, { statusId: v })} error={fields[`premises.${i}.statusId`]} allowDeselect={false} w={180} />
              <CloseButton aria-label={t('admin.user.removeResidency')} mb={6} onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))} />
            </Group>
          ))}
          {fields.premises && <Text size="xs" c="red">{fields.premises}</Text>}
          <Button variant="light" size="xs" w="fit-content" leftSection={<IconPlus size={14} />} onClick={addRow}>
            {t('admin.user.addResidency')}
          </Button>
        </Stack>
        <NumberInput label={t('admin.invite.days')} description={t('admin.invite.daysHint')} value={days} onChange={setDays} min={1}
          max={invitationMaxDays} clampBehavior="blur" allowDecimal={false} allowNegative={false} error={fields.days} w={180} />
        {fields.access && <Alert color="red">{t('admin.invite.accessRequired')}</Alert>}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={create.isPending} disabled={!ready}>
            {t('admin.invite.create')}
          </Button>
        </Group>
      </Stack>
    </form>
  )
}

/** The invitation just made: its link (shown only now) as a QR code, the ready text to send and, for a resident without Telegram, activation. */
function InviteResult({ created, onClose }: { created: CreatedInvitation; onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const activate = useActivateInvitation()
  const inv = created.invitation
  const readyText = t('admin.invite.readyText', { name: inv.firstName, link: created.link, interpolation: { escapeValue: false } })
  // Only a resident: the phone and a premise, no role (someone with a role who can't sign in must not be staff).
  const mayActivate = inv.status === 'open' && inv.phone !== '' && inv.premises.length > 0 && inv.roles.length === 0
  const name = `${inv.firstName} ${inv.lastName}`.trim()
  return (
    <Stack>
      <Alert color="green" icon={<IconCheck size={16} />}>{t('admin.invite.created')}</Alert>
      <QrLink url={created.link} copy />
      <Stack gap={4}>
        <Text size="sm" fw={500}>{t('admin.invite.readyTextLabel')}</Text>
        <Paper withBorder p="xs">
          <Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }} data-testid="invite-ready-text">{readyText}</Text>
        </Paper>
        <CopyButton value={readyText}>
          {({ copied, copy }) => (
            <Button variant="light" size="xs" w="fit-content" onClick={copy} leftSection={copied ? <IconCheck size={14} /> : <IconCopy size={14} />}>
              {copied ? t('common.copied') : t('admin.invite.copyText')}
            </Button>
          )}
        </CopyButton>
      </Stack>
      {mayActivate && (
        <Stack gap={4}>
          <Text size="sm" c="dimmed">{t('admin.invite.activateHint')}</Text>
          <ConfirmButton variant="light" w="fit-content" loading={activate.isPending} message={t('admin.user.activateConfirm', { name })}
            onConfirm={() => activate.mutate(inv.id, {
              onSuccess: (card) => {
                onClose()
                navigate(`/admin/users/${card.user.id}`)
              },
            })}>
            {t('admin.user.activate')}
          </ConfirmButton>
          {activate.error && <Alert color="red">{errorText(t, activate.error)}</Alert>}
        </Stack>
      )}
      <Group justify="flex-end">
        <Button variant="default" onClick={onClose}>
          {t('common.close')}
        </Button>
      </Group>
    </Stack>
  )
}
