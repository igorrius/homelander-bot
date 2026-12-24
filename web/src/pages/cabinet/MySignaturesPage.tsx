import { Alert, Anchor, Button, Card, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { IconDownload, IconFileTypePdf, IconSignature } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { mySignPDFURL, useMySignDoc, useMySignDocs, type SignDoc } from '../../api/signatures'
import { BackLink } from '../../components/BackLink'
import { EmptyState } from '../../components/EmptyState'
import { SignPanel } from '../../components/signatures/SignPanel'
import { SignDocStateBadge } from '../../components/signatures/parts'
import { errorText } from '../../lib/errors'
import { formatDateTime, formatSize } from '../../lib/format'

function DocCard({ d }: { d: SignDoc }) {
  const { t, i18n } = useTranslation()
  return (
    <Card withBorder component={Link} to={`/my/signatures/${d.id}`} data-testid={`my-sign-${d.id}`} style={{ textDecoration: 'none', color: 'inherit' }}>
      <Group gap="sm" wrap="nowrap" align="flex-start">
        <IconFileTypePdf size={22} />
        <Stack gap={4} style={{ minWidth: 0 }}>
          <Text fw={600} lineClamp={2}>{d.title}</Text>
          <Group gap={6}><SignDocStateBadge state={d.state} />
            <Text size="sm" c="dimmed">{t('signatures.admin.signedOf', { signed: d.signed, total: d.signers })}</Text></Group>
          <Text size="sm" c="dimmed">{formatDateTime(d.createdAt, i18n.language)}</Text>
        </Stack>
      </Group>
    </Card>
  )
}

/** The documents the person must sign. */
export function MySignaturesPage() {
  const { t } = useTranslation()
  const list = useMySignDocs()
  return (
    <Stack gap="lg">
      <Group gap="sm">
        <IconSignature size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
        <Title order={1} size="h2">{t('signatures.my.title')}</Title>
      </Group>
      <Text c="dimmed">{t('signatures.my.intro')}</Text>
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data?.length === 0 && <EmptyState icon={IconSignature} title={t('signatures.my.empty')} />}
      {list.data && list.data.length > 0 && <Stack gap="sm">{list.data.map((d) => <DocCard key={d.id} d={d} />)}</Stack>}
    </Stack>
  )
}

/** One document to sign: the PDF, how to sign it, the upload, and what became of the person's signatures. */
export function MySignaturePage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  const doc = useMySignDoc(id)
  const d = doc.data
  return (
    <Stack gap="lg">
      <BackLink to="/my/signatures">{t('signatures.my.title')}</BackLink>
      {doc.isPending && <Loader />}
      {doc.isError && <Alert color="red">{errorText(t, doc.error)}</Alert>}
      {d && (
        <Stack>
          <Title order={1} size="h2">{d.title}</Title>
          <Group gap="xs"><SignDocStateBadge state={d.state} />
            <Text size="sm" c="dimmed">{t('signatures.admin.signedOf', { signed: d.signed, total: d.signers })}</Text></Group>
          {d.note && <Text style={{ whiteSpace: 'pre-wrap' }}>{d.note}</Text>}
          <Card withBorder>
            <Group justify="space-between">
              <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
                <IconFileTypePdf size={28} />
                <Stack gap={0} style={{ minWidth: 0 }}>
                  <Anchor href={mySignPDFURL(d.id)} target="_blank" rel="noopener" fw={500} truncate>{d.file.fileName}</Anchor>
                  <Text size="xs" c="dimmed">{formatSize(d.file.size)}</Text>
                </Stack>
              </Group>
              <Button variant="light" leftSection={<IconDownload size={16} />} component="a" href={mySignPDFURL(d.id, true)}
                data-testid="my-sign-download">{t('signatures.my.download')}</Button>
            </Group>
          </Card>
          <SignPanel d={d} />
        </Stack>
      )}
    </Stack>
  )
}
