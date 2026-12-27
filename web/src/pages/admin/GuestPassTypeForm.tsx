import { Alert, Button, Checkbox, Fieldset, Group, MultiSelect, NumberInput, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useStatuses } from '../../api/admin'
import { guestPassLimits, useSaveGuestPassType, type GuestPassType } from '../../api/guestPasses'
import { pickText } from '../../api/installedModules'
import { useMe } from '../../api/public'
import { usePermissionCatalog, useRoles } from '../../api/roles'
import { PageLink } from '../../components/PageLink'
import { useApiErrors } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { can, effective, residentRoleKey, roleName, type ModulePermission } from '../../lib/permissions'

/** A type of guest pass: what the guest may do, who may issue it and its limits. A new one when type is undefined. */
export function GuestPassTypeForm({ type, onDone }: { type?: GuestPassType; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const text = useLocalized()
  const me = useMe().data
  const save = useSaveGuestPassType()
  const catalog = usePermissionCatalog().data ?? []
  const allRoles = useRoles().data ?? []
  const roles = allRoles.filter((r) => !r.system)
  const statuses = (useStatuses().data ?? []).filter((s) => !s.archived || type?.issuers.statusIds.includes(s.id))
  const [name, setName] = useState(type?.name ?? '')
  const [description, setDescription] = useState(type?.description ?? '')
  const [enabled, setEnabled] = useState(type?.enabled ?? true)
  const [perms, setPerms] = useState<string[]>(type?.permissions ?? [])
  const [residents, setResidents] = useState(type?.issuers.residents ?? false)
  const [statusIds, setStatusIds] = useState((type?.issuers.statusIds ?? []).map(String))
  const [roleIds, setRoleIds] = useState((type?.issuers.roleIds ?? []).map(String))
  const [maxActive, setMaxActive] = useState<number | string>(type?.maxActive ?? guestPassLimits.active)
  const [maxHours, setMaxHours] = useState<number | string>(type?.maxHours ?? guestPassLimits.hours)
  const { message, fields } = useApiErrors(save.error)

  // Only modules' ordinary permissions, a group per module; one the type has from a module that is gone shows by its key.
  const offered = catalog.filter((d) => d.group === 'module' && !d.risk)
  const modules = [...new Set(offered.map((d) => d.module ?? ''))]
  const gone = (type?.permissions ?? []).filter((p) => !offered.some((d) => d.key === p))
  const ready = name.trim() !== '' && perms.length > 0 && Number(maxActive) >= 1 && Number(maxHours) >= 1

  // Whoever issues a pass must be allowed to do everything it gives, or the type is not offered to them.
  const chosen = allRoles.filter((r) => (r.key === residentRoleKey ? residents || statusIds.length > 0 : roleIds.includes(String(r.id))))
  const lacking = chosen.filter((r) => perms.some((p) => !effective(r.permissions, catalog).has(p)))

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    if (!ready || save.isPending) return
    save.mutate({
      id: type?.id, name: name.trim(), description: description.trim(), enabled, permissions: perms, maxActive: Number(maxActive), maxHours: Number(maxHours),
      issuers: { residents, statusIds: residents ? [] : statusIds.map(Number), roleIds: roleIds.map(Number) },
    }, {
      onSuccess: () => {
        notifications.show({ message: t('common.saved'), color: 'green' })
        onDone()
      },
    })
  }
  return (
    <form onSubmit={onSubmit}>
      <Stack>
        <TextInput label={t('admin.guests.name')} description={t('admin.guests.nameHint')} value={name} required
          onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-autofocus />
        <Textarea label={t('admin.guests.description')} value={description} autosize minRows={1}
          onChange={(e) => setDescription(e.currentTarget.value)} error={fields.description} />
        <Checkbox.Group label={t('admin.guests.may')} description={t('admin.guests.mayHint')} value={perms} onChange={setPerms} error={fields.permissions}>
          <Stack gap="sm" mt="xs">
            {modules.map((code) => {
              const list = offered.filter((d) => d.module === code)
              return (
                <Stack key={code} gap={6}>
                  <Text size="xs" c="dimmed" fw={600}>{pickText(list[0].moduleName, i18n.language) || code}</Text>
                  {list.map((d) => (
                    <Checkbox key={d.key} value={d.key} label={pickText(d.name, i18n.language) || d.key} description={pickText(d.description, i18n.language) || undefined}
                      disabled={!perms.includes(d.key) && !can(me, d.key as ModulePermission)} />
                  ))}
                </Stack>
              )
            })}
            {gone.map((p) => <Checkbox key={p} value={p} label={p} description={t('admin.guests.permissionGone')} />)}
          </Stack>
        </Checkbox.Group>
        {offered.length === 0 && (
          <Alert color="blue">
            {t('admin.guests.noPermissions')} <PageLink to="/admin/modules" size="sm">{t('admin.nav.modules')}</PageLink>
          </Alert>
        )}
        <Fieldset legend={t('admin.guests.issuers')}>
          <Stack gap="sm">
            <Text size="sm" c="dimmed">{t('admin.guests.issuersHint')}</Text>
            <Switch label={t('admin.guests.allResidents')} checked={residents} onChange={(e) => setResidents(e.currentTarget.checked)} />
            {!residents && (
              <MultiSelect label={t('admin.guests.statuses')} data={statuses.map((s) => ({ value: String(s.id), label: text(s.names) || s.code }))}
                value={statusIds} onChange={setStatusIds} error={fields.statusIds} clearable />
            )}
            {roles.length > 0 && (
              <MultiSelect label={t('admin.guests.roles')} data={roles.map((r) => ({ value: String(r.id), label: roleName(t, r) }))}
                value={roleIds} onChange={setRoleIds} error={fields.roleIds} clearable />
            )}
            {lacking.length > 0 && (
              <Alert color="orange" data-testid="issuers-lacking">
                {t('admin.guests.lacking', { roles: lacking.map((r) => roleName(t, r)).join(', ') })} <PageLink to="/admin/roles" size="sm">{t('admin.nav.roles')}</PageLink>
              </Alert>
            )}
          </Stack>
        </Fieldset>
        <Group grow align="flex-start" preventGrowOverflow={false}>
          <NumberInput label={t('admin.guests.maxHours')} description={t('admin.guests.maxHoursHint')} value={maxHours} onChange={setMaxHours} min={1}
            max={guestPassLimits.maxHours} clampBehavior="blur" allowDecimal={false} error={fields.maxHours} miw={200} />
          <NumberInput label={t('admin.guests.maxActive')} description={t('admin.guests.maxActiveHint')} value={maxActive} onChange={setMaxActive} min={1}
            max={guestPassLimits.maxActive} clampBehavior="blur" allowDecimal={false} error={fields.maxActive} miw={200} />
        </Group>
        <Switch label={t('admin.guests.enabled')} description={t('admin.guests.enabledHint')} checked={enabled} onChange={(e) => setEnabled(e.currentTarget.checked)} />
        {!enabled && !!type?.active && <Alert color="orange">{t('admin.guests.offEnds', { count: type.active })}</Alert>}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
          <Button type="submit" loading={save.isPending} disabled={!ready}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}
