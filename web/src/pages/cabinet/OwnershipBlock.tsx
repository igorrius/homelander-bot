import { Badge, Button, Divider, Group, Paper, Stack, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconFileCertificate, IconPaperclip, IconUpload } from '@tabler/icons-react'
import { useState } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { useWithdrawProperty, type MyPremise, type MyRecord } from '../../api/myProperty'
import { fieldText } from '../../api/fields'
import { formatDay, type RecordState } from '../../api/property'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText } from '../../lib/errors'
import { formatSize } from '../../lib/format'
import { useLocalized } from '../../lib/localized'
import { SubmitModal } from './SubmitModal'

const stateColor: Record<RecordState, string> = { pending: 'yellow', verified: 'green', rejected: 'red' }

/** When a record holds: "since 12.03.2019", "12.03.2025 – 31.12.2027". */
function period(t: TFunction, r: MyRecord, lang: string): string {
  const from = formatDay(r.validFrom, lang)
  return r.validTo ? t('cabinet.property.period', { from, to: formatDay(r.validTo, lang) }) : t('cabinet.property.since', { date: from })
}

/** The local calendar day of a moment, in the interface language's format (dd.mm.yyyy in Ukrainian). */
function localDay(at: string, lang: string): string {
  return new Intl.DateTimeFormat(lang, { day: '2-digit', month: '2-digit', year: 'numeric' }).format(new Date(at))
}

/** One of the resident's records: what it says, its state, the reason of a rejection, its files. */
function RecordRow({ rec }: { rec: MyRecord }) {
  const { t, i18n } = useTranslation()
  const withdraw = useWithdrawProperty()
  const label = useLocalized()
  const lang = i18n.language
  const what = rec.kind === 'ownership' ? t('cabinet.property.ownership', { share: rec.share }) : t('cabinet.property.poa', { name: rec.grantor })
  return (
    <Paper withBorder radius="md" p="sm" data-testid={`my-record-${rec.kind}-${rec.id}`}>
      <Stack gap={6}>
        <Group justify="space-between" align="flex-start" gap="xs" wrap="nowrap">
          <Stack gap={0} miw={0}>
            <Text fw={600} size="sm" style={{ overflowWrap: 'anywhere' }}>{what}</Text>
            <Text size="xs" c="dimmed">{period(t, rec, lang)}</Text>
          </Stack>
          <Badge variant="light" color={stateColor[rec.state]} style={{ flexShrink: 0 }}>{t(`cabinet.property.state.${rec.state}`)}</Badge>
        </Group>
        {(rec.fields ?? []).map((f) => (
          <Text key={label(f.names)} size="xs" style={{ overflowWrap: 'anywhere' }}>
            {`${label(f.names)}: ${fieldText(f, f.value, label, t('common.yes'), t('common.no'))}`}
          </Text>
        ))}
        {rec.kind === 'poa' && rec.scope && (
          <Text size="xs" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{t('cabinet.property.scopeLine', { scope: rec.scope })}</Text>
        )}
        {rec.state === 'rejected' && (
          <Stack gap={2}>
            <Text size="sm" c="red" style={{ overflowWrap: 'anywhere' }}>{t('cabinet.property.rejectedBecause', { reason: rec.rejectReason })}</Text>
            <Text size="xs" c="dimmed">{t('cabinet.property.rejectedHint')}</Text>
          </Stack>
        )}
        {rec.state === 'pending' && rec.fromCabinet && (
          <Text size="xs" c="dimmed">{t('cabinet.property.sent', { date: localDay(rec.createdAt, lang) })}</Text>
        )}
        {rec.documents.length > 0 && (
          <Stack gap={2}>
            {rec.documents.map((d) => (
              <Group key={d.id} gap={6} wrap="nowrap" miw={0}>
                <IconPaperclip size={14} style={{ flexShrink: 0 }} aria-hidden />
                <Text size="xs" truncate="end" miw={0}>{d.fileName}</Text>
                <Text size="xs" c="dimmed" style={{ flexShrink: 0 }}>{formatSize(d.size)}</Text>
              </Group>
            ))}
          </Stack>
        )}
        {rec.withdrawable && (
          <Group justify="flex-end">
            <ConfirmButton size="compact-sm" variant="subtle" color="red" loading={withdraw.isPending} data-testid="withdraw"
              title={t('cabinet.property.withdrawTitle')} message={t('cabinet.property.withdrawConfirm')}
              onConfirm={() => withdraw.mutate({ kind: rec.kind, id: rec.id }, {
                onSuccess: () => notifications.show({ message: t('cabinet.property.withdrawn'), color: 'green' }),
                onError: (e) => notifications.show({ message: errorText(t, e), color: 'red' }),
              })}>
              {t('cabinet.property.withdraw')}
            </ConfirmButton>
          </Group>
        )}
      </Stack>
    </Paper>
  )
}

/**
 * "Ownership documents" of one premise in "My home": the resident's own records and their states, the count of
 * verified owners for a co-owner, and "Submit" where they live.
 */
export function OwnershipBlock({ premise, premiseId, canSubmit, title }: {
  premise?: MyPremise
  premiseId: number
  canSubmit: boolean
  /** The premise as people say it, for the form's title. */
  title: string
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const records = premise?.records ?? []
  const summary = premise?.summary
  return (
    <Stack gap="xs" data-testid={`ownership-${premiseId}`}>
      <Divider />
      <Group justify="space-between" gap="xs" wrap="nowrap" align="flex-start">
        <Group gap={6} wrap="nowrap" miw={0} align="flex-start">
          <IconFileCertificate size={18} stroke={1.7} color="var(--mantine-color-teal-filled)" style={{ flexShrink: 0, marginTop: 3 }} aria-hidden />
          <Text fw={600} style={{ overflowWrap: 'anywhere' }}>{t('cabinet.property.title')}</Text>
        </Group>
        {canSubmit && (
          <Button size="compact-sm" variant="light" leftSection={<IconUpload size={14} />} onClick={() => setOpen(true)} style={{ flexShrink: 0 }}
            data-testid="submit-documents">
            {t('cabinet.property.submit')}
          </Button>
        )}
      </Group>
      {summary && (
        <Text size="sm" c="dimmed" data-testid="co-owners">{t('cabinet.property.summary', { verified: summary.verified, count: summary.total })}</Text>
      )}
      {records.length === 0 ? (
        <Text size="sm" c="dimmed">{canSubmit ? t('cabinet.property.empty') : t('cabinet.property.emptyNotResident')}</Text>
      ) : (
        records.map((r) => <RecordRow key={`${r.kind}-${r.id}`} rec={r} />)
      )}
      {canSubmit && <SubmitModal opened={open} onClose={() => setOpen(false)} premiseId={premiseId} title={title} />}
    </Stack>
  )
}
