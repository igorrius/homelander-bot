import { Accordion, ActionIcon, Alert, Anchor, Badge, Button, Card, Group, Loader, Menu, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconCloudCheck, IconCloudUpload, IconDots, IconFileText, IconPlus, IconUpload } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useOwnershipFields } from '../../../api/fields'
import { useModuleEnabled } from '../../../api/modules'
import { DayInput } from '../../../components/DayInput'
import { documentUrl, formatDay, ownershipCurrent, recordLabel, today, useDeleteDocument, usePremiseProperty, useRecordAction, type Owner,
  type Ownership, type PowerOfAttorney, type PremiseProperty as Data, type PropertyDocument, type RecordKind } from '../../../api/property'
import { errorText } from '../../../lib/errors'
import { useLocalized } from '../../../lib/localized'
import { formatDateTime, formatSize } from '../../../lib/format'
import { sumShares } from '../../../lib/share'
import { CloseModal } from './CloseModal'
import { FieldColumns, FieldsEdit, FieldValuesLines, FieldValuesModal } from './FieldValues'
import { takenText } from './takenText'
import { OwnershipModal } from './OwnershipModal'
import { PoaModal } from './PoaModal'
import { ReasonModal } from './ReasonModal'
import { StateBadge } from './StateBadge'
import { LinksModal, UploadModal } from './UploadModal'

type Rec = Ownership | PowerOfAttorney

type Dialog =
  | { type: 'ownership'; rec?: Ownership }
  | { type: 'poa'; rec?: PowerOfAttorney }
  | { type: 'upload' }
  | { type: 'close' | 'reject' | 'delete'; rec: Rec; kind: RecordKind }
  | { type: 'links' | 'deleteDoc'; doc: PropertyDocument }
  | { type: 'fields'; rec: Ownership }

const kindOf = (r: Rec): RecordKind => ('share' in r ? 'ownership' : 'poa')

/** One ownership or power of attorney: who, how much or what for, since when, its state and its actions. */
function RecordRow({ rec, owners, onDialog }: { rec: Rec; owners: Owner[]; onDialog(d: Dialog): void }) {
  const { t, i18n } = useTranslation()
  const defs = useOwnershipFields()
  const label = useLocalized()
  const kind = kindOf(rec)
  const action = useRecordAction(kind)
  const owner = owners.find((o) => o.id === rec.ownerId)
  const lang = i18n.language
  const dates = rec.validTo
    ? t('admin.property.period', { from: formatDay(rec.validFrom, lang), to: formatDay(rec.validTo, lang) })
    : t('admin.property.since', { date: formatDay(rec.validFrom, lang) })
  const verify = () => action.mutate({ id: rec.id, action: 'verify' }, {
    onSuccess: () => notifications.show({ message: t('admin.property.saved'), color: 'green' }),
    onError: (e) => notifications.show({
      message: e.fields.document ? t('admin.property.verifyHint') : takenText(t, e, defs, label) ?? errorText(t, e), color: 'red',
    }),
  })
  return (
    <Group justify="space-between" gap="xs" wrap="nowrap" align="flex-start" data-testid={`record-${kind}-${rec.id}`}>
      <Stack gap={2} miw={0}>
        <Group gap={6} wrap="wrap">
          {owner ? <Anchor component={Link} to={`/admin/property/owners/${owner.id}`} size="sm" fw={500}>{owner.name}</Anchor> : <Text size="sm">?</Text>}
          {'share' in rec ? <Badge variant="outline" color="gray" size="sm">{rec.share}</Badge>
            : <Text size="sm" c="dimmed">{`→ ${rec.repUserName || rec.repName}`}</Text>}
        </Group>
        {'scope' in rec && <Text size="xs" style={{ overflowWrap: 'anywhere' }}>{rec.scope}</Text>}
        <Text size="xs" c="dimmed">
          {dates} · {t('admin.property.documents')}: {rec.documentIds.length}
        </Text>
        {'share' in rec && <FieldColumns rec={rec} defs={defs} />}
        {'share' in rec && <FieldValuesLines rec={rec} defs={defs} />}
        {'share' in rec && <FieldsEdit rec={rec} defs={defs} />}
        {rec.state === 'verified' && rec.verifiedBy && (
          <Text size="xs" c="dimmed">{t('admin.property.verifiedBy', { name: rec.verifiedBy.name, date: formatDateTime(rec.verifiedAt, lang) })}</Text>
        )}
        {rec.state === 'rejected' && <Text size="xs" c="red" style={{ overflowWrap: 'anywhere' }}>{t('admin.property.rejectedBecause', { reason: rec.rejectReason })}</Text>}
      </Stack>
      <Group gap={4} wrap="nowrap" style={{ flexShrink: 0 }}>
        <StateBadge state={rec.state} />
        <Menu position="bottom-end" withinPortal>
          <Menu.Target>
            <ActionIcon variant="subtle" color="gray" aria-label={t('admin.property.edit')} loading={action.isPending}>
              <IconDots size={16} />
            </ActionIcon>
          </Menu.Target>
          <Menu.Dropdown>
            {rec.state !== 'verified' && <Menu.Item onClick={verify}>{t('admin.property.verify')}</Menu.Item>}
            {rec.state !== 'rejected' && <Menu.Item onClick={() => onDialog({ type: 'reject', rec, kind })}>{t('admin.property.reject')}</Menu.Item>}
            <Menu.Item onClick={() => onDialog('share' in rec ? { type: 'ownership', rec } : { type: 'poa', rec })}>{t('admin.property.edit')}</Menu.Item>
            {'share' in rec && defs.length > 0 && (
              <Menu.Item onClick={() => onDialog({ type: 'fields', rec })}>{t('admin.fields.values')}</Menu.Item>
            )}
            <Menu.Item onClick={() => onDialog({ type: 'close', rec, kind })}>{t('admin.property.close')}</Menu.Item>
            {rec.state === 'pending' && (
              <Menu.Item color="red" onClick={() => onDialog({ type: 'delete', rec, kind })}>{t('admin.property.delete')}</Menu.Item>
            )}
          </Menu.Dropdown>
        </Menu>
      </Group>
    </Group>
  )
}

/** Owners: current records with the shares check; closed and rejected ones in a collapsed history with "owners on a date". */
function OwnersCard({ data, onDialog }: { data: Data; onDialog(d: Dialog): void }) {
  const { t, i18n } = useTranslation()
  const [day, setDay] = useState('')
  const now = today()
  const isCurrent = (o: Ownership) => o.state !== 'rejected' && (o.validTo === null || o.validTo > now)
  const current = data.ownerships.filter(isCurrent)
  const past = data.ownerships.filter((o) => !isCurrent(o))
  const held = day ? data.ownerships.filter((o) => o.state === 'verified' && ownershipCurrent(o, day)) : []
  const showWarning = data.ownerships.some((o) => o.state === 'verified') && !data.shares.ok
  return (
    <Card withBorder data-testid="owners-card">
      <Stack gap="sm">
        <Title order={3} size="h4">{t('admin.property.ownersSection')}</Title>
        {showWarning && (
          <Alert color="yellow" p="xs" data-testid="shares-warning">
            <Text size="sm">{t('admin.property.sharesWarning', { sum: data.shares.sum, date: formatDay(data.shares.day, i18n.language) })}</Text>
          </Alert>
        )}
        {current.length === 0 ? <Text size="sm" c="dimmed">{t('admin.property.noOwners')}</Text>
          : current.map((o) => <RecordRow key={o.id} rec={o} owners={data.owners} onDialog={onDialog} />)}
        {data.ownerships.length > 0 && (
          <Accordion variant="contained" chevronPosition="left">
            <Accordion.Item value="history">
              <Accordion.Control>{t('admin.property.history', { count: past.length })}</Accordion.Control>
              <Accordion.Panel>
                <Stack gap="sm">
                  <Text size="xs" c="dimmed">{t('admin.property.historyHint')}</Text>
                  {past.map((o) => <RecordRow key={o.id} rec={o} owners={data.owners} onDialog={onDialog} />)}
                  <div style={{ maxWidth: 220 }}>
                    <DayInput label={t('admin.property.onDate')} description={t('admin.property.onDateHint')} value={day} onChange={setDay} />
                  </div>
                  {day && (
                    <Stack gap={4} data-testid="owners-on-date">
                      {held.length === 0 ? <Text size="sm" c="dimmed">{t('admin.property.nobodyOnDate')}</Text> : held.map((o) => (
                        <Text key={o.id} size="sm">{recordLabel(o, data.owners)}</Text>
                      ))}
                      {held.length > 0 && <Text size="xs" c="dimmed">{t('admin.property.sharesLine', { sum: sumShares(held.map((o) => ({ num: o.shareNum, den: o.shareDen }))) })}</Text>}
                    </Stack>
                  )}
                </Stack>
              </Accordion.Panel>
            </Accordion.Item>
          </Accordion>
        )}
      </Stack>
    </Card>
  )
}

/** Powers of attorney: those acting now, and the ended or rejected ones collapsed. */
function PoasCard({ data, onDialog }: { data: Data; onDialog(d: Dialog): void }) {
  const { t } = useTranslation()
  const now = today()
  const isCurrent = (p: PowerOfAttorney) => p.state !== 'rejected' && (p.validTo === null || p.validTo >= now)
  const current = data.poas.filter(isCurrent)
  const ended = data.poas.filter((p) => !isCurrent(p))
  return (
    <Card withBorder data-testid="poas-card">
      <Stack gap="sm">
        <Title order={3} size="h4">{t('admin.property.poas')}</Title>
        {current.length === 0 ? <Text size="sm" c="dimmed">{t('admin.property.noPoas')}</Text>
          : current.map((p) => <RecordRow key={p.id} rec={p} owners={data.owners} onDialog={onDialog} />)}
        {ended.length > 0 && (
          <Accordion variant="contained" chevronPosition="left">
            <Accordion.Item value="ended">
              <Accordion.Control>{t('admin.property.expired', { count: ended.length })}</Accordion.Control>
              <Accordion.Panel>
                <Stack gap="sm">
                  {ended.map((p) => <RecordRow key={p.id} rec={p} owners={data.owners} onDialog={onDialog} />)}
                </Stack>
              </Accordion.Panel>
            </Accordion.Item>
          </Accordion>
        )}
      </Stack>
    </Card>
  )
}

/** The premise's documents, deleted ones kept as facts with who deleted them and why. */
function DocumentsCard({ data, onDialog }: { data: Data; onDialog(d: Dialog): void }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const backs = (d: PropertyDocument) => [
    ...data.ownerships.filter((o) => d.ownershipIds.includes(o.id)).map((o) => recordLabel(o, data.owners)),
    ...data.poas.filter((p) => d.poaIds.includes(p.id)).map((p) => `${t('admin.property.kind.poa')}: ${recordLabel(p, data.owners)}`),
  ]
  return (
    <Card withBorder data-testid="documents-card">
      <Stack gap="sm">
        <Title order={3} size="h4">{t('admin.property.documents')}</Title>
        {data.documents.length === 0 && <Text size="sm" c="dimmed">{t('admin.property.noDocuments')}</Text>}
        {data.documents.map((d) => {
          const list = backs(d)
          return (
            <Group key={d.id} justify="space-between" gap="xs" wrap="nowrap" align="flex-start" opacity={d.deleted ? 0.7 : 1}
              data-testid={`document-${d.id}`}>
              <Group gap="xs" wrap="nowrap" align="flex-start" miw={0}>
                <IconFileText size={18} style={{ flexShrink: 0, marginTop: 2 }} />
                <Stack gap={2} miw={0}>
                  {d.deleted ? (
                    <Text size="sm" td="line-through" style={{ overflowWrap: 'anywhere' }}>{d.fileName}</Text>
                  ) : (
                    <Anchor href={documentUrl(d.id)} target="_blank" rel="noopener" size="sm" style={{ overflowWrap: 'anywhere' }}>{d.fileName}</Anchor>
                  )}
                  <Text size="xs" c="dimmed">
                    {t(`admin.property.documentKind.${d.kind}`)} · {formatSize(d.size)} · {formatDateTime(d.uploadedAt, lang)}
                  </Text>
                  {d.deleted ? (
                    <Text size="xs" c="red" style={{ overflowWrap: 'anywhere' }}>
                      {t('admin.property.deletedDocument', { name: d.deleted.by?.name ?? '', date: formatDateTime(d.deleted.at, lang), reason: d.deleted.reason })}
                    </Text>
                  ) : (
                    <Text size="xs" c={list.length ? undefined : 'dimmed'} style={{ overflowWrap: 'anywhere' }}>
                      {list.length ? t('admin.property.backs', { list: list.join('; ') }) : t('admin.property.notLinked')}
                    </Text>
                  )}
                </Stack>
              </Group>
              {!d.deleted && (
                <Group gap={4} wrap="nowrap" style={{ flexShrink: 0 }}>
                  {d.backedUp ? <IconCloudCheck size={18} color="var(--mantine-color-green-6)" aria-label={t('admin.property.backedUp')} />
                    : <IconCloudUpload size={18} color="var(--mantine-color-gray-6)" aria-label={t('admin.property.notBackedUp')} />}
                  <Menu position="bottom-end" withinPortal>
                    <Menu.Target>
                      <ActionIcon variant="subtle" color="gray" aria-label={t('admin.property.attach')}><IconDots size={16} /></ActionIcon>
                    </Menu.Target>
                    <Menu.Dropdown>
                      <Menu.Item onClick={() => onDialog({ type: 'links', doc: d })}>{t('admin.property.attach')}</Menu.Item>
                      <Menu.Item color="red" onClick={() => onDialog({ type: 'deleteDoc', doc: d })}>{t('admin.property.delete')}</Menu.Item>
                    </Menu.Dropdown>
                  </Menu>
                </Group>
              )}
            </Group>
          )
        })}
      </Stack>
    </Card>
  )
}

/** The dialog that is open, if any. */
function Dialogs({ dialog, data, premiseId, onClose }: { dialog: Dialog | null; data: Data; premiseId: number; onClose(): void }) {
  const { t } = useTranslation()
  const defs = useOwnershipFields()
  const kind = dialog && 'kind' in dialog ? dialog.kind : 'ownership'
  const action = useRecordAction(kind)
  const deleteDoc = useDeleteDocument()
  const close = () => {
    action.reset()
    deleteDoc.reset()
    onClose()
  }
  if (!dialog) return null
  // The grantor of a power of attorney is any party on the premise's records, owner or earlier grantor.
  const premiseOwners = data.owners.filter((o) => data.ownerships.some((x) => x.ownerId === o.id) || data.poas.some((x) => x.ownerId === o.id))
  switch (dialog.type) {
    case 'ownership':
      return <OwnershipModal opened onClose={close} premiseId={premiseId} ownership={dialog.rec} owners={data.owners} documents={data.documents} />
    case 'poa':
      return <PoaModal opened onClose={close} premiseId={premiseId} poa={dialog.rec} owners={premiseOwners} documents={data.documents} />
    case 'upload':
      return <UploadModal opened onClose={close} premiseId={premiseId} ownerships={data.ownerships} poas={data.poas} owners={data.owners} />
    case 'links':
      return <LinksModal opened onClose={close} document={dialog.doc} ownerships={data.ownerships} poas={data.poas} owners={data.owners} />
    case 'fields':
      return <FieldValuesModal rec={dialog.rec} defs={defs} onClose={close} />
    case 'close':
      return <CloseModal opened onClose={close} record={dialog.rec} kind={dialog.kind} />
    case 'deleteDoc':
      return (
        <ReasonModal opened title={t('admin.property.deleteDocument')} hint={t('admin.property.deleteDocumentHint')} action={t('common.delete')}
          error={deleteDoc.error} busy={deleteDoc.isPending} onClose={close}
          onConfirm={(reason) => deleteDoc.mutate({ id: dialog.doc.id, reason }, { onSuccess: close })} />
      )
    default: {
      const reject = dialog.type === 'reject'
      return (
        <ReasonModal opened title={reject ? t('admin.property.rejectTitle') : t('admin.property.deleteTitle')}
          hint={reject ? t('admin.property.rejectHint') : t('admin.property.deleteHint')}
          action={reject ? t('admin.property.reject').replace('…', '') : t('common.delete')} error={action.error} busy={action.isPending}
          onClose={close} onConfirm={(reason) => action.mutate({ id: dialog.rec.id, action: dialog.type as 'reject' | 'delete', reason }, { onSuccess: close })} />
      )
    }
  }
}

/** The property sections of a premise card (admins only; nothing while the module is off). */
export function PremiseProperty({ premiseId }: { premiseId: number }) {
  const { t } = useTranslation()
  const on = useModuleEnabled('property') === true
  const data = usePremiseProperty(premiseId, undefined, on)
  const [dialog, setDialog] = useState<Dialog | null>(null)
  if (!on) return null
  if (data.isPending) return <Loader />
  if (data.isError) return <Alert color="red">{errorText(t, data.error)}</Alert>
  return (
    <Stack gap="md" data-testid="premise-property">
      <Group justify="space-between" gap="xs">
        <Title order={2} size="h3">{t('admin.property.title')}</Title>
        <Group gap="xs">
          <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => setDialog({ type: 'ownership' })} data-testid="add-owner">{t('admin.property.addOwner')}</Button>
          <Button size="xs" variant="light" leftSection={<IconPlus size={14} />} onClick={() => setDialog({ type: 'poa' })} data-testid="add-poa">{t('admin.property.addPoa')}</Button>
          <Button size="xs" variant="light" leftSection={<IconUpload size={14} />} onClick={() => setDialog({ type: 'upload' })} data-testid="upload-document">{t('admin.property.upload')}</Button>
        </Group>
      </Group>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <OwnersCard data={data.data} onDialog={setDialog} />
        <PoasCard data={data.data} onDialog={setDialog} />
      </SimpleGrid>
      <DocumentsCard data={data.data} onDialog={setDialog} />
      <Dialogs dialog={dialog} data={data.data} premiseId={premiseId} onClose={() => setDialog(null)} />
    </Stack>
  )
}

