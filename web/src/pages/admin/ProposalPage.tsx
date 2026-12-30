import { Alert, Anchor, Badge, Button, Card, Code, Group, List, Loader, Spoiler, Stack, Text, Textarea, Title } from '@mantine/core'
import { IconArrowRight, IconRobot } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { MergeReport } from '../../api/admin'
import { MergeReportView } from './UserMerge'
import { Link, useParams } from 'react-router'
import { pickText } from '../../api/installedModules'
import { useApplyProposal, useProposal, useRejectProposal, type ChatLeavePreview, type DataProposalPreview, type GuestPassTypeDeletePreview, type GuestPassTypeSavePreview, type LabelDeletePreview, type ModuleDiffLine, type ModuleCallsInfo, type ModuleInstallPreview, type ModulePermissionPreview, type ModulePermissions, type ModuleRemovePreview, type Proposal, type QRPointRemovePreview, type QuestionnaireProposalPreview, type RoleAssignPreview, type RoleDeletePreview, type RoleSavePreview, type StockApplyPreview, type StockDeletePreview } from '../../api/proposals'
import { useStatuses } from '../../api/admin'
import { useRequestCatalog, type RequestRule } from '../../api/requests'
import { usePermissionCatalog, useRoles } from '../../api/roles'
import { BackLink } from '../../components/BackLink'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { formatDateTime } from '../../lib/format'
import { roleName } from '../../lib/permissions'
import { premiseLabel } from '../../lib/premises'
import { DocumentProposal } from './documents/DocumentProposal'
import { RuleSummary } from './RequestRules'
import { ProposalStatusBadge } from './ProposalStatusBadge'
import { VisibilityBadge } from './VisibilityControl'

/** What a data proposal would do, in plain words. */
function DataPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as DataProposalPreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Group gap="xs">
        <Text size="sm" c="dimmed">{t('admin.proposals.item')}</Text>
        <Anchor component={Link} to={`/admin/data/${v.key}`} size="sm" ff="monospace">{v.key}</Anchor>
        {v.description && <Text size="sm">— {v.description}</Text>}
      </Group>
      {p.kind === 'data.visibility' && v.from && v.to && (
        <>
          <Group gap="xs">
            <VisibilityBadge value={v.from} />
            <IconArrowRight size={16} aria-hidden />
            <VisibilityBadge value={v.to} />
          </Group>
          <Text size="sm">{t(`admin.proposals.who.${v.to}`)}</Text>
        </>
      )}
      {p.kind === 'data.delete' && (
        <Text size="sm">{v.kind === 'table' ? t('admin.proposals.deleteTable', { count: v.rows }) : t('admin.proposals.deleteValue')}</Text>
      )}
    </Stack>
  )
}

function Ranges({ label, list, count, color }: { label: string; list: string[]; count: number; color?: string }) {
  if (count === 0) return null
  return (
    <Text size="sm" c={color}>
      <b>{label} ({count}):</b> {list.join(', ')}
    </Text>
  )
}

/** What leaving a chat or deleting a label would do. */
function ChatPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  if (p.kind === 'chat.leave') {
    const v = p.preview as ChatLeavePreview | null
    return (
      <Stack gap="xs">
        {v && <Anchor component={Link} to="/admin/chats" size="sm">{v.title}</Anchor>}
        <Text size="sm">{t('admin.proposals.chatLeave')}</Text>
      </Stack>
    )
  }
  const v = p.preview as LabelDeletePreview | null
  return (
    <Stack gap="xs">
      {v && (
        <>
          <Anchor component={Link} to="/admin/chats/labels" size="sm">{v.name}</Anchor>
          <Text size="sm">{t('admin.proposals.labelUse', { chats: v.chats, topics: v.topics, users: v.users })}</Text>
          {(v.usedByNotices ?? []).length > 0 && (
            <Text size="sm">
              {t('admin.proposals.labelNotices', { notices: (v.usedByNotices ?? []).map((k) => t(`admin.notifications.kinds.${k}.title`)).join(', ') })}
            </Text>
          )}
        </>
      )}
      <Text size="sm">{t('admin.proposals.labelDelete')}</Text>
    </Stack>
  )
}

/** What publishing, closing or cancelling a questionnaire would do. */
function QuestionnairePreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as QuestionnaireProposalPreview | null
  const what = p.kind.replace('questionnaire.', '')
  return (
    <Stack gap="xs">
      {v && <Anchor component={Link} to={`/admin/modules/questionnaires/${v.id}`} size="sm">{v.title}</Anchor>}
      {v && <Text size="sm">{t('admin.proposals.questionnaire.counts', { questions: v.questions, units: v.units, submitted: v.submitted })}</Text>}
      {v?.reason && <Text size="sm">{t('admin.proposals.questionnaire.reason', { reason: v.reason })}</Text>}
      <Text size="sm">{t(`admin.proposals.questionnaire.${what}`)}</Text>
    </Stack>
  )
}

/** The voting a proposal starts, cancels or deletes. */
function MeetingPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as { id: number; title: string; questions: number; premises: number; votes: number; reason: string; sends?: { report: string; at: string; onClose: boolean; active: boolean; to: string[] }[] } | null
  return (
    <Stack gap="xs">
      {v && <Anchor component={Link} to={`/admin/meetings/${v.id}`} size="sm">{v.title}</Anchor>}
      {v && <Text size="sm">{t('admin.proposals.meeting.counts', { questions: v.questions, premises: v.premises, votes: v.votes })}</Text>}
      {v?.reason && <Text size="sm">{t('admin.proposals.meeting.reason', { reason: v.reason })}</Text>}
      {v?.sends?.map((x, i) => (
        <Text key={i} size="sm">
          {[t(`meetings.sends.report.${x.report}`), x.at && t('admin.proposals.meeting.daily', { at: x.at }), x.onClose && t('admin.proposals.meeting.final'),
            !x.active && t('admin.proposals.meeting.off')].filter(Boolean).join(', ')}{x.to.length > 0 && ` → ${x.to.join('; ')}`}
        </Text>
      ))}
      <Text size="sm">{t(`admin.proposals.meeting.${p.kind.replace('meetings.', '')}`)}</Text>
    </Stack>
  )
}

/** What a housing stock proposal would do. */
function StockPreview({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  if (p.kind === 'stock.apply') {
    const v = p.preview as StockApplyPreview | null
    if (!v) return null
    const entrances = Object.keys(v.byEntrance).map(Number).sort((a, b) => a - b)
    return (
      <Stack gap="xs">
        <Anchor component={Link} to={`/admin/stock/${v.houseId}`} size="sm">{v.house}</Anchor>
        <Ranges label={t('admin.proposals.stock.remove')} list={v.remove} count={v.removeCount} color="red" />
        <Ranges label={t('admin.proposals.stock.create')} list={v.create} count={v.createCount} />
        <Ranges label={t('admin.proposals.stock.update')} list={v.update} count={v.updateCount} />
        <Ranges label={t('admin.proposals.stock.kept')} list={v.kept} count={v.keptCount} />
        {v.newEntrances.length > 0 && <Text size="sm">{t('admin.proposals.stock.newEntrances', { list: v.newEntrances.join(', ') })}</Text>}
        {entrances.some((n) => n > 0) && (
          <Stack gap={2}>
            <Text size="sm" fw={600}>{t('admin.proposals.stock.byEntrance')}</Text>
            {entrances.map((n) => (
              <Text key={n} size="sm">
                {n === 0 ? t('admin.proposals.stock.noEntrance') : t('admin.proposals.stock.entrance', { n })}: {v.byEntrance[String(n)].join(', ')}
              </Text>
            ))}
          </Stack>
        )}
      </Stack>
    )
  }
  const v = p.preview as StockDeletePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      {v.houseId > 0 && <Anchor component={Link} to={`/admin/stock/${v.houseId}`} size="sm">{v.house}</Anchor>}
      <Text size="sm">{p.kind === 'stock.premise_delete' ? t('admin.proposals.stock.premiseGone') : t('admin.proposals.stock.entranceGone')}</Text>
    </Stack>
  )
}

/** Names for the request categories a module may use; an unknown one shows as its id. */
function useRequestCategoryNames(enabled: boolean) {
  const catalog = useRequestCatalog(enabled)
  return (ids: string[] | undefined) => (ids ?? []).map((id) => catalog.data?.categories.find((c) => String(c.id) === id)?.name ?? `#${id}`)
}

/** A rule that opens requests, as it would work, and how it is now. */
function RuleProposal({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const catalog = useRequestCatalog()
  const v = p.preview as { rule: RequestRule; previous?: RequestRule } | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Group gap="xs"><Text size="sm" fw={600}>{v.rule.name}</Text>{!v.rule.enabled && <Badge size="xs" variant="default">{t('requests.rules.offBadge')}</Badge>}</Group>
      <RuleSummary r={v.rule} catalog={catalog.data} />
      {v.previous && (
        <>
          <Text size="sm" fw={600}>{t('requests.rules.now')} {!v.previous.enabled && `(${t('requests.rules.offBadge')})`}</Text>
          <RuleSummary r={v.previous} catalog={catalog.data} />
        </>
      )}
    </Stack>
  )
}

/** What installing a module an agent built would let it do, its code and its last test. */
function ModuleInstall({ p }: { p: Proposal }) {
  const { t, i18n } = useTranslation()
  const v = p.preview as ModuleInstallPreview | null
  const categories = useRequestCategoryNames((v?.requests ?? []).length > 0)
  if (!v) return null
  const name = v.name[i18n.language] ?? v.name.en ?? v.name.uk ?? v.code
  const description = v.description?.[i18n.language] ?? v.description?.en ?? v.description?.uk
  const rows: [string, string[]][] = [
    ['listens', v.events], ['writes', v.own], ['reads', v.read], ['publishes', v.publishes],
    ['messages', (v.messages ?? []).map((m) => t(`admin.proposals.module.message.${m}`))], ['http', v.http ?? []], ['settings', v.settings],
    ...((v.requests ?? []).length > 0 ? [['requests', categories(v.requests)] as [string, string[]]] : []),
    ...((v.actions ?? []).length > 0 ? [['offers', v.actions ?? []] as [string, string[]]] : []),
    ...((v.fields ?? []).length > 0 ? [['fields', v.fields ?? []] as [string, string[]]] : []),
    ...((v.methods ?? []).length > 0 ? [['methods', v.methods ?? []] as [string, string[]]] : []),
    ...((v.calls ?? []).length > 0 ? [['calls', v.calls ?? []] as [string, string[]]] : []),
  ]
  return (
    <Stack gap="xs">
      <Group gap="xs">
        <Text size="sm" fw={600}>{name}</Text>
        <Code>{v.code}</Code>
        <Text size="sm">{v.previous ? t('admin.proposals.module.update', { from: v.previous, to: v.version }) : t('admin.proposals.module.version', { version: v.version })}</Text>
      </Group>
      {description && <Text size="sm">{description}</Text>}
      <Text size="sm" c="dimmed">{t('admin.proposals.module.hint')}</Text>
      <List size="sm" spacing={2}>
        {rows.map(([key, list]) => (
          <List.Item key={key}>
            <b>{t(`admin.proposals.module.${key}`)}:</b> {list.length ? list.join(', ') : t('admin.proposals.module.none')}
          </List.Item>
        ))}
      </List>
      {v.callsInfo && <CallsWarning info={v.callsInfo} />}
      {(v.rolePermissions ?? []).length > 0 && <RolePermissions perms={v.rolePermissions ?? []} />}
      <Group gap="xs">
        <Text size="sm" fw={600}>{t('admin.proposals.module.test')}</Text>
        {v.test ? (
          <Badge color={v.test.passed ? 'green' : 'red'} variant="light">{t(v.test.passed ? 'admin.proposals.module.passed' : 'admin.proposals.module.failed')}</Badge>
        ) : (
          <Badge color="gray" variant="light">{t('admin.proposals.module.untested')}</Badge>
        )}
      </Group>
      {v.test && (
        <List size="sm" spacing={2}>
          {v.test.runs.map((r, i) => (
            <List.Item key={i}>
              <Code>{r.type}</Code> — {r.result === 'ok' ? t('admin.proposals.module.ok') : `${r.result}${r.error ? `: ${r.error}` : ''}`}
            </List.Item>
          ))}
          {v.test.actions && Object.keys(v.test.actions).length > 0 && (
            <List.Item>
              {t('admin.proposals.module.actions')}: {Object.entries(v.test.actions).map(([call, n]) => `${call} × ${n}`).join(', ')}
            </List.Item>
          )}
        </List>
      )}
      {v.added && <AddedPermissions added={v.added} />}
      {v.diff && v.diff.length > 0 && (
        <>
          <Text size="sm" fw={600}>{t('admin.proposals.module.diff')}</Text>
          <Spoiler maxHeight={320} showLabel={t('admin.proposals.module.show')} hideLabel={t('admin.proposals.module.hide')}>
            <CodeDiff lines={v.diff} />
          </Spoiler>
        </>
      )}
      <Text size="sm" fw={600}>{t('admin.proposals.module.code', { count: v.lines })}</Text>
      <Spoiler maxHeight={240} showLabel={t('admin.proposals.module.show')} hideLabel={t('admin.proposals.module.hide')}>
        <Code block>{v.source}</Code>
      </Spoiler>
    </Stack>
  )
}

/** What to check about the module's calls: personal data they may pass on, and calls nobody would answer. */
function CallsWarning({ info }: { info: ModuleCallsInfo }) {
  const { t } = useTranslation()
  const lines = [
    ...(info.shares ? [t('admin.proposals.module.callsShare')] : []),
    ...(info.people.length > 0 ? [t('admin.proposals.module.callsPeople', { list: info.people.join(', ') })] : []),
    ...(info.missing.length > 0 ? [t('admin.proposals.module.callsMissing', { list: info.missing.join(', ') })] : []),
    ...(info.broken.length > 0 ? [t('admin.proposals.module.callsBroken', { list: info.broken.join(', ') })] : []),
  ]
  if (lines.length === 0) return null
  return (
    <Alert color="orange" variant="light" title={t('admin.proposals.module.callsTitle')} data-testid="calls-warning">
      <List size="sm" spacing={2}>
        {lines.map((l) => <List.Item key={l}>{l}</List.Item>)}
      </List>
    </Alert>
  )
}

/** The permissions a module declares for roles: each name, the risky ones marked, and how many roles hold it now. */
function RolePermissions({ perms }: { perms: ModulePermissionPreview[] }) {
  const { t, i18n } = useTranslation()
  return (
    <Stack gap={4} data-testid="role-permissions">
      <Text size="sm" fw={600}>{t('admin.proposals.module.rolePermissions')}</Text>
      <Text size="xs" c="dimmed">{t('admin.proposals.module.rolePermissionsHint')}</Text>
      <List size="sm" spacing={4}>
        {perms.map((p) => {
          const description = pickText(p.description, i18n.language)
          return (
            <List.Item key={p.key}>
              <Group gap={6}>
                <Text size="sm" span>{pickText(p.name, i18n.language) || p.key}</Text>
                <Code>{p.key}</Code>
                {p.risk && <Badge color="orange" variant="light" size="sm">{t('admin.proposals.module.risk')}</Badge>}
              </Group>
              {description && <Text size="xs" c="dimmed">{description}</Text>}
              {p.roles > 0 && <Text size="xs">{t('admin.proposals.module.rolesHolding', { count: p.roles })}</Text>}
            </List.Item>
          )
        })}
      </List>
    </Stack>
  )
}

/** What an update may do that the installed version may not. */
function AddedPermissions({ added }: { added: ModulePermissions }) {
  const { t } = useTranslation()
  const categories = useRequestCategoryNames((added.requests ?? []).length > 0)
  const rows: [string, string[]][] = [
    ['listens', added.events], ['writes', added.own], ['reads', added.read], ['publishes', added.publishes],
    ['webhooks', added.webhooks], ['messages', (added.messages ?? []).map((m) => t(`admin.proposals.module.message.${m}`))],
    ['http', added.http], ['settings', added.settings], ['offers', added.actions ?? []], ['fields', added.fields ?? []],
    ['rolePermissions', added.rolePermissions ?? []],
    ['requests', categories(added.requests)], ['methods', added.methods ?? []], ['calls', added.calls ?? []],
  ]
  const some = rows.filter(([, l]) => l.length > 0)
  if (some.length === 0) return <Alert color="green" variant="light">{t('admin.proposals.module.noNew')}</Alert>
  return (
    <Alert color="orange" variant="light" title={t('admin.proposals.module.newTitle')}>
      <List size="sm" spacing={2}>
        {some.map(([key, list]) => (
          <List.Item key={key}><b>{t(`admin.proposals.module.${key}`)}:</b> {list.join(', ')}</List.Item>
        ))}
      </List>
    </Alert>
  )
}

const diffColor = { '+': 'var(--mantine-color-green-light)', '-': 'var(--mantine-color-red-light)' } as const

/** A line diff of the code: added lines green, removed red, skipped ones as a note. */
function CodeDiff({ lines }: { lines: ModuleDiffLine[] }) {
  const { t } = useTranslation()
  return (
    <Code block data-testid="module-diff">
      {lines.map((l, i) =>
        l.op === '~' ? (
          <div key={i} style={{ opacity: 0.6 }}>{t('admin.proposals.module.skipped', { count: l.skipped ?? 0 })}</div>
        ) : (
          <div key={i} style={{ background: l.op === ' ' ? undefined : diffColor[l.op] }}>{`${l.op} ${l.text ?? ''}`}</div>
        ),
      )}
    </Code>
  )
}

/** A permission key as a name: a core one from the panel texts, a module's from the catalog in the viewer's language. */
function usePermissionName() {
  const { t, i18n } = useTranslation()
  const catalog = usePermissionCatalog().data
  return (key: string) => {
    if (!key.startsWith('module:')) return t(`admin.perm.${key}.name`, { defaultValue: key })
    const d = catalog?.find((c) => c.key === key)
    return (d && pickText(d.name, i18n.language)) || key
  }
}

function PermissionList({ keys, testId, label, color }: { keys: string[]; testId: string; label: string; color?: string }) {
  const name = usePermissionName()
  if (keys.length === 0) return null
  return (
    <Stack gap={2} data-testid={testId}>
      <Text size="sm" fw={600} c={color}>{label} ({keys.length})</Text>
      <List size="sm" spacing={2}>
        {keys.map((k) => <List.Item key={k}>{name(k)}</List.Item>)}
      </List>
    </Stack>
  )
}

/** What saving a role would change, and how many people it reaches. */
function RoleSave({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const name = usePermissionName()
  const v = p.preview as RoleSavePreview | null
  if (!v) return null
  return (
    <Stack gap="xs" data-testid="role-save">
      <Text size="sm">
        {v.oldName !== v.name
          ? t('admin.proposals.role.rename', { from: v.oldName, to: v.name })
          : t('admin.proposals.role.name', { name: v.name })}
      </Text>
      <RoleDescription v={v} />
      <PermissionList keys={v.added ?? []} testId="role-added" label={t('admin.proposals.role.adds')} />
      <PermissionList keys={v.removed ?? []} testId="role-removed" label={t('admin.proposals.role.removes')} color="red" />
      {(v.risky ?? []).length > 0 && (
        <Alert color="orange" variant="light" data-testid="role-risky">
          {t('admin.proposals.role.risky', { list: (v.risky ?? []).map(name).join(', ') })}
        </Alert>
      )}
      <Text size="sm">{t('admin.proposals.role.holders', { count: v.holders })}</Text>
      {v.invitations > 0 && <Text size="sm">{t('admin.proposals.role.invitations', { count: v.invitations })}</Text>}
    </Stack>
  )
}

/** The description a role.save leaves: new, kept or removed. */
function RoleDescription({ v }: { v: RoleSavePreview }) {
  const { t } = useTranslation()
  const old = v.oldDescription ?? ''
  if (v.description !== old) {
    return v.description
      ? <Text size="sm">{t('admin.proposals.role.descriptionNew', { text: v.description })}</Text>
      : <Text size="sm">{t('admin.proposals.role.descriptionRemoved')}</Text>
  }
  return v.description ? <Text size="sm" c="dimmed">{t('admin.proposals.role.description', { text: v.description })}</Text> : null
}

/** What deleting a role would take away. */
function RoleDelete({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as RoleDeletePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Text size="sm">{t('admin.proposals.role.name', { name: v.name })}</Text>
      <Text size="sm">{t('admin.proposals.role.deleteHolders', { count: v.holders })}</Text>
      <Text size="sm">{t('admin.proposals.role.deleteInvitations', { count: v.invitations })}</Text>
    </Stack>
  )
}

/** A type of guest pass as it would be: what changes shows the old value too. */
function GuestTypeSave({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const text = useLocalized()
  const roles = useRoles().data ?? []
  const statuses = useStatuses().data ?? []
  const v = p.preview as GuestPassTypeSavePreview | null
  if (!v) return null
  const issuers = (x: GuestPassTypeSavePreview['new']) => [
    ...(x.issuers.residents ? [t('admin.guests.allResidents')] : []),
    ...(x.issuers.statusIds ?? []).map((id) => { const s = statuses.find((y) => y.id === id); return s ? text(s.names) || s.code : `#${id}` }),
    ...(x.issuers.roleIds ?? []).map((id) => { const r = roles.find((y) => y.id === id); return r ? roleName(t, r) : `#${id}` }),
  ].join(', ') || t('admin.guests.adminsOnly')
  const rows: [string, (x: GuestPassTypeSavePreview['new']) => string][] = [
    ['admin.guests.name', (x) => x.name],
    ['admin.guests.description', (x) => x.description || '—'],
    ['admin.guests.issuers', issuers],
    ['admin.guests.maxHours', (x) => String(x.maxHours)],
    ['admin.guests.maxActive', (x) => String(x.maxActive)],
    ['admin.guests.enabled', (x) => t(x.enabled ? 'common.yes' : 'common.no')],
  ]
  const had = v.old?.permissions ?? []
  return (
    <Stack gap="xs" data-testid="guest-type-save">
      {rows.map(([label, value]) => {
        const now = value(v.new)
        const old = v.old ? value(v.old) : now
        return <Text key={label} size="sm"><b>{t(label)}:</b> {old !== now && <><Text span td="line-through" c="dimmed">{old}</Text> → </>}{now}</Text>
      })}
      <PermissionList keys={v.new.permissions.filter((k) => !had.includes(k))} testId="guest-type-added" label={t('admin.proposals.role.adds')} />
      <PermissionList keys={had.filter((k) => !v.new.permissions.includes(k))} testId="guest-type-removed" label={t('admin.proposals.role.removes')} color="red" />
      <Text size="sm">{t('admin.guests.live', { count: v.active })}</Text>
    </Stack>
  )
}

/** What deleting a type of guest pass would end. */
function GuestTypeDelete({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as GuestPassTypeDeletePreview | null
  if (!v) return null
  return <Text size="sm">{t('admin.guests.deleteConfirm', { name: v.name, count: v.active })}</Text>
}

/** What taking a place's QR code away would stop. */
function PointRemove({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as QRPointRemovePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Text size="sm">{t('admin.doorbell.points.removeConfirm', { place: v.title })}</Text>
      <Text size="sm" c="dimmed">{t('admin.doorbell.points.calls', { n: v.calls })}</Text>
    </Stack>
  )
}

/** Who a role would go to: the person found by the phone (a disabled one can't get it), or a note that nobody has it. */
function RoleAssign({ p }: { p: Proposal }) {
  const { t, i18n } = useTranslation()
  const name = usePermissionName()
  const v = p.preview as RoleAssignPreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Text size="sm">{t('admin.proposals.role.assignRole', { name: v.roleName })}</Text>
      {(v.permissions ?? []).length > 0 && <Text size="sm" c="dimmed">{(v.permissions ?? []).map(name).join(', ')}</Text>}
      <Text size="sm">{v.until ? t('admin.proposals.role.until', { at: formatDateTime(v.until, i18n.language) }) : t('admin.proposals.role.noEnd')}</Text>
      <Text size="sm">{t('admin.proposals.role.phone')}: <Code>{v.phone}</Code></Text>
      {v.person ? (
        <Stack gap={2}>
          <Group gap="xs">
            <Anchor component={Link} to={`/admin/users/${v.person.id}`} size="sm">{v.person.name}</Anchor>
            <Badge variant="light" color="gray">{t(`userStatus.${v.person.status}`, { defaultValue: v.person.status })}</Badge>
          </Group>
          {v.person.premises.length > 0 && <Text size="sm">{v.person.premises.map((x) => premiseLabel(t, x)).join(', ')}</Text>}
          {v.person.status === 'disabled' && <Alert color="yellow" variant="light">{t('admin.proposals.role.disabled')}</Alert>}
        </Stack>
      ) : (
        <Alert color="yellow" variant="light">{t('admin.proposals.role.nobody')}</Alert>
      )}
    </Stack>
  )
}

/** A person.merge preview (#497): the phones masked, and the merge report while both name accounts that can merge. */
interface PersonMergePreview {
  fromPhone: string
  intoPhone: string
  report: MergeReport | null
}

/** A merge an agent asked for by two phones: the merge as it would be now, or that the phones name no two accounts. */
function PersonMerge({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as PersonMergePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Text size="sm">{t('admin.proposals.merge.phones', { from: v.fromPhone, into: v.intoPhone })}</Text>
      {v.report ? <MergeReportView r={v.report} /> : <Alert color="yellow" variant="light">{t('admin.proposals.merge.nobody')}</Alert>}
    </Stack>
  )
}

function Decide({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const apply = useApplyProposal(p.id)
  const reject = useRejectProposal(p.id)
  const [comment, setComment] = useState('')
  const err = apply.error ?? reject.error
  const changed = apply.error?.code === 'proposal_changed'
  // A role.assign whose phone belongs to nobody (any more) answers proposal_pending.
  const nobody = p.kind === 'role.assign' && apply.error?.code === 'proposal_pending'
  // Nobody to give the role to: no person has the phone, or the person is disabled (Apply would be refused).
  const assignTo = p.kind === 'role.assign' ? (p.preview as RoleAssignPreview | null)?.person : undefined
  const noPerson = (p.kind === 'role.assign' && (!assignTo || assignTo.status === 'disabled')) ||
    (p.kind === 'person.merge' && !(p.preview as PersonMergePreview | null)?.report)
  return (
    <Stack gap="sm">
      {changed ? (
        <Alert color="yellow">{t('admin.proposals.changed')}</Alert>
      ) : nobody ? (
        <Alert color="yellow">{t('admin.proposals.role.nobody')}</Alert>
      ) : err ? (
        <Alert color="red">{errorText(t, err)}</Alert>
      ) : null}
      <Textarea label={t('admin.proposals.comment')} description={t('admin.proposals.commentHint')} maxLength={500} autosize minRows={2}
        value={comment} onChange={(e) => setComment(e.currentTarget.value)} />
      <Group>
        <Button loading={apply.isPending} disabled={reject.isPending || noPerson} onClick={() => { apply.reset(); apply.mutate(p.previewHash) }}>
          {t('admin.proposals.apply')}
        </Button>
        <Button variant="default" color="red" loading={reject.isPending} disabled={apply.isPending} onClick={() => reject.mutate(comment)}>
          {t('admin.proposals.reject')}
        </Button>
      </Group>
    </Stack>
  )
}

/** What removing a module would do: the data it leaves waits, hidden. */
function LanguageDelete({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as { bot: { done: number; total: number }; web: { done: number; total: number } } | null
  if (!v) return null
  return <Text size="sm">{t('admin.proposals.languageDelete', { done: v.bot.done + v.web.done, total: v.bot.total + v.web.total })}</Text>
}

function ModuleRemove({ p }: { p: Proposal }) {
  const { t } = useTranslation()
  const v = p.preview as ModuleRemovePreview | null
  if (!v) return null
  return (
    <Stack gap="xs">
      <Text size="sm">{t('admin.proposals.moduleRemove')}</Text>
      {v.data.length === 0 ? (
        <Text size="sm" c="dimmed">{t('admin.proposals.moduleRemoveNoData')}</Text>
      ) : (
        <>
          <Text size="sm">{t('admin.proposals.moduleRemoveData', { days: v.graceDays })}</Text>
          <Group gap={6}>
            {v.data.map((k) => <Code key={k}>{k}</Code>)}
          </Group>
        </>
      )}
    </Stack>
  )
}

/** One proposal: what it would do (checked against the current state), and apply or reject. */
export function ProposalPage() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const q = useProposal(id)
  if (q.isPending) return <Loader size="sm" />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const p = q.data
  const failed = p.status === 'failed' ? (p.result as { error?: string } | null)?.error : undefined
  return (
    <Stack>
      <BackLink to="/admin/proposals">{t('admin.proposals.title')}</BackLink>
      <PageHeader icon={IconRobot} title={p.summary} actions={<ProposalStatusBadge status={p.status} />} />
      <Card>
        <Stack gap="sm">
          <Text size="sm">
            {t('admin.proposals.by', { agent: p.agent, name: p.user?.name ?? '—', date: formatDateTime(p.createdAt, i18n.language) })}
          </Text>
          {p.note && (
            <Alert variant="light" color="blue" title={t('admin.proposals.note')}>{p.note}</Alert>
          )}
          {p.kind.startsWith('data.') && <DataPreview p={p} />}
          {p.kind.startsWith('stock.') && <StockPreview p={p} />}
          {p.kind === 'module.disable' && <Text size="sm">{t('admin.proposals.moduleOff')}</Text>}
          {p.kind === 'module.install' && <ModuleInstall p={p} />}
          {p.kind === 'requests.rule' && <RuleProposal p={p} />}
          {p.kind === 'module.remove' && <ModuleRemove p={p} />}
          {p.kind === 'language.delete' && <LanguageDelete p={p} />}
          {(p.kind === 'chat.leave' || p.kind === 'label.delete') && <ChatPreview p={p} />}
          {p.kind === 'guest_pass_type.save' && <GuestTypeSave p={p} />}
          {p.kind === 'guest_pass_type.delete' && <GuestTypeDelete p={p} />}
          {p.kind === 'qr_point.remove' && <PointRemove p={p} />}
          {p.kind === 'role.save' && <RoleSave p={p} />}
          {p.kind === 'role.delete' && <RoleDelete p={p} />}
          {p.kind === 'role.assign' && <RoleAssign p={p} />}
          {p.kind === 'person.merge' && <PersonMerge p={p} />}
          {p.kind.startsWith('document.') && <DocumentProposal p={p} />}
          {p.kind.startsWith('meetings.') && <MeetingPreview p={p} />}
          {p.kind.startsWith('questionnaire.') && <QuestionnairePreview p={p} />}
        </Stack>
      </Card>
      {p.status === 'pending' ? (
        <Card>
          <Stack gap="sm">
            <Title order={3} size="h5">{t('admin.proposals.decide')}</Title>
            <Text size="sm" c="dimmed">{t('admin.proposals.decideHint')}</Text>
            <Decide p={p} />
          </Stack>
        </Card>
      ) : (
        <Card>
          <Stack gap={4}>
            {p.decidedAt && (
              <Text size="sm">
                {p.decidedBy
                  ? t('admin.proposals.decidedBy', { name: p.decidedBy.name, date: formatDateTime(p.decidedAt, i18n.language) })
                  : t('admin.proposals.decidedAt', { date: formatDateTime(p.decidedAt, i18n.language) })}
              </Text>
            )}
            {p.comment && <Text size="sm">{t('admin.proposals.commentWas', { comment: p.comment })}</Text>}
            {failed && <Text size="sm" c="orange">{t('admin.proposals.failed', { reason: t(`admin.proposals.reason.${failed}`, { defaultValue: failed }) })}</Text>}
          </Stack>
        </Card>
      )}
    </Stack>
  )
}
