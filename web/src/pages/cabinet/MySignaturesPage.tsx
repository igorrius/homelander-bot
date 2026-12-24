import { Alert, Anchor, Button, Card, FileInput, Group, List, Loader, SegmentedControl, Stack, Text, Title } from '@mantine/core'
import { IconDownload, IconExternalLink, IconFileTypePdf, IconSignature, IconUpload } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { mySignPDFURL, useMySignDoc, useMySignDocs, type SignDoc } from '../../api/signatures'
import { BackLink } from '../../components/BackLink'
import { EmptyState } from '../../components/EmptyState'
import { KeySign } from '../../components/signatures/KeySign'
import { useSendSignature } from '../../components/signatures/useSendSignature'
import { SignatureBadge, SignatureFacts, SignDocStateBadge } from '../../components/signatures/parts'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, formatSize } from '../../lib/format'

/** The Diia portal's page for signing a file. */
export const diiaSignURL = 'https://diia.gov.ua/services/pidpisannya-dokumentiv'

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
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const doc = useMySignDoc(id)
  const upload = useSendSignature(id)
  const { message, fields } = useApiErrors(upload.error)
  const [file, setFile] = useState<File | null>(null)
  const [way, setWay] = useState('service')
  const d = doc.data
  const standing = d?.signatures.find((s) => s.status !== 'rejected')
  const mayUpload = d?.state === 'open' && !standing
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
          {mayUpload && (
            <Card withBorder>
              <Stack gap="sm">
                <Text fw={600}>{t('signatures.my.howTitle')}</Text>
                <SegmentedControl fullWidth value={way} onChange={setWay} aria-label={t('signatures.my.howTitle')} data-testid="my-sign-way"
                  data={[{ value: 'service', label: t('signatures.my.wayService') }, { value: 'key', label: t('signatures.my.wayKey') }]} />
                {way === 'key' ? <KeySign doc={d} /> : (
                  <>
                    <List type="ordered" size="sm" spacing={4}>
                      <List.Item>{t('signatures.my.how1')}</List.Item>
                      <List.Item>{t('signatures.my.how2')} <Anchor size="sm" href={diiaSignURL} target="_blank" rel="noopener noreferrer">
                        {t('signatures.my.diiaLink')} <IconExternalLink size={12} /></Anchor></List.Item>
                      <List.Item>{t('signatures.my.how3')}</List.Item>
                    </List>
                    <FileInput label={t('signatures.my.file')} description={t('signatures.my.fileHint')} accept=".p7s,application/pkcs7-signature,.pdf,application/pdf,.asice,.asics,.xml,application/vnd.etsi.asic-e+zip,application/vnd.etsi.asic-s+zip"
                      value={file} onChange={setFile} clearable leftSection={<IconUpload size={16} />} error={fields.file} data-testid="my-sign-file" />
                    {message && <Text c="red" size="sm">{message}</Text>}
                    <Group>
                      <Button disabled={!file} loading={upload.pending} onClick={() => file && upload.send(file, () => setFile(null))}
                        data-testid="my-sign-upload">{t('signatures.my.upload')}</Button>
                    </Group>
                  </>
                )}
              </Stack>
            </Card>
          )}
          {upload.dialog}
          {standing?.status === 'confirm' && <Alert color="orange">{t('signatures.my.confirmWait')}</Alert>}
          {standing?.status === 'checking' && <Alert color="yellow">{t('signatures.my.checkingWait')}</Alert>}
          {standing?.status === 'valid' && <Alert color="green">{t('signatures.my.valid')}</Alert>}
          {d.signatures.length > 0 && (
            <Stack gap="xs">
              <Text fw={600}>{t('signatures.my.yours')}</Text>
              {[...d.signatures].reverse().map((s) => (
                <Card key={s.id} withBorder p="sm" data-testid={`my-signature-${s.id}`}>
                  <Group gap="xs" mb={4}><SignatureBadge s={s} /><Text size="xs" c="dimmed">{formatDateTime(s.uploadedAt, i18n.language)}</Text></Group>
                  <SignatureFacts s={s} />
                </Card>
              ))}
            </Stack>
          )}
        </Stack>
      )}
    </Stack>
  )
}
