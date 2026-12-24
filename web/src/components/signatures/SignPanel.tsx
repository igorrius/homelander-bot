import { Alert, Anchor, Button, Card, FileInput, Group, List, SegmentedControl, Stack, Text } from '@mantine/core'
import { IconExternalLink, IconUpload } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { MySignDoc } from '../../api/signatures'
import { formatDateTime } from '../../lib/format'
import { KeySign } from './KeySign'
import { SignatureBadge, SignatureFacts } from './parts'
import { useSendSignature } from './useSendSignature'

/** The Diia portal's page for signing a file. */
const diiaSignURL = 'https://diia.gov.ua/services/pidpisannya-dokumentiv'

/** Signing a document, with a service or a key file, and what became of the person's signatures. */
export function SignPanel({ d }: { d: MySignDoc }) {
  const { t, i18n } = useTranslation()
  const upload = useSendSignature(d.id)
  const [file, setFile] = useState<File | null>(null)
  const [way, setWay] = useState('service')
  const standing = d.signatures.find((s) => s.status !== 'rejected')
  const mayUpload = d.state === 'open' && !standing
  return (
    <>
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
                  value={file} onChange={setFile} clearable leftSection={<IconUpload size={16} />} error={upload.error} data-testid="my-sign-file" />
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
    </>
  )
}
