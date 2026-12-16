import { Badge, Group, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { Signature, SignDocState } from '../../api/signatures'
import { formatDateTime } from '../../lib/format'

const docColors: Record<SignDocState, string> = { open: 'blue', signed: 'green', cancelled: 'gray' }

export function SignDocStateBadge({ state }: { state: SignDocState }) {
  const { t } = useTranslation()
  return <Badge color={docColors[state]} variant="light" tt="none">{t(`signatures.state.${state}`)}</Badge>
}

const sigColors: Record<Signature['status'], string> = { checking: 'yellow', confirm: 'orange', valid: 'green', rejected: 'red' }

export function SignatureBadge({ s }: { s: Signature }) {
  const { t } = useTranslation()
  return <Badge color={sigColors[s.status]} variant="light" tt="none">{t(`signatures.status.${s.status}`)}</Badge>
}

/** What a signature's check found: the certificate, the time, and why it was refused. */
export function SignatureFacts({ s }: { s: Signature }) {
  const { t, i18n } = useTranslation()
  return (
    <Stack gap={2}>
      {s.certName && <Text size="sm">{t('signatures.facts.cert', { name: s.certName, issuer: s.certIssuer })}</Text>}
      <Group gap="md">
        {s.signingTime && <Text size="xs" c="dimmed">{t('signatures.facts.signed', { at: formatDateTime(s.signingTime, i18n.language) })}</Text>}
        {s.format && <Text size="xs" c="dimmed">{s.format}{s.qualified ? ` · ${t('signatures.facts.qualified')}` : ''}{s.qscd ? ` · ${t('signatures.facts.qscd')}` : ''}</Text>}
      </Group>
      {s.status === 'rejected' && s.reason && <Text size="sm" c="red">{t(`signatures.reason.${s.reason}`, { defaultValue: s.reason })}</Text>}
      {s.status === 'checking' && <Text size="sm" c="dimmed">{t('signatures.facts.checking')}</Text>}
    </Stack>
  )
}
