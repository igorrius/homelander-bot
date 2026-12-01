import { Button, Card, Chip, Group, Image, Stack, Text } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconExternalLink, IconFileText } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { documentUrl, type PropertyDocument } from '../../../api/property'
import { formatSize } from '../../../lib/format'

/**
 * Shows a record's documents next to its data: an image fitted to the width, a PDF in a frame (on a phone, a
 * button that opens it, as phones do not show PDFs in frames). Several documents get a switcher.
 */
export function DocumentViewer({ documents }: { documents: PropertyDocument[] }) {
  const { t } = useTranslation()
  const wide = useMediaQuery('(min-width: 62em)')
  const [picked, setPicked] = useState<number | null>(null)
  const doc = documents.find((d) => d.id === picked) ?? documents[0]
  if (!doc) {
    return (
      <Card withBorder data-testid="document-viewer">
        <Group gap="xs" c="dimmed">
          <IconFileText size={18} />
          <Text size="sm">{t('admin.property.noDocuments')}</Text>
        </Group>
      </Card>
    )
  }
  const url = documentUrl(doc.id)
  const pdf = doc.contentType === 'application/pdf'
  return (
    <Card withBorder data-testid="document-viewer">
      <Stack gap="sm">
        {documents.length > 1 && (
          <Chip.Group multiple={false} value={String(doc.id)} onChange={(v) => setPicked(Number(v))}>
            <Group gap="xs">
              {documents.map((d, i) => (
                <Chip key={d.id} value={String(d.id)} size="xs">{`${i + 1}. ${t(`admin.property.documentKind.${d.kind}`)}`}</Chip>
              ))}
            </Group>
          </Chip.Group>
        )}
        <Group justify="space-between" gap="xs" wrap="nowrap">
          <Text size="sm" truncate="end" miw={0} title={doc.fileName}>
            {t(`admin.property.documentKind.${doc.kind}`)} · {doc.fileName} · {formatSize(doc.size)}
          </Text>
          <Button component="a" href={url} target="_blank" rel="noopener" size="xs" variant="light" leftSection={<IconExternalLink size={14} />}
            style={{ flexShrink: 0 }}>
            {t('admin.property.openDocument')}
          </Button>
        </Group>
        {pdf ? (
          wide ? (
            <iframe key={doc.id} src={url} title={doc.fileName} style={{ width: '100%', height: '70vh', border: 0, borderRadius: 4 }} />
          ) : null
        ) : (
          <Image key={doc.id} src={url} alt={doc.fileName} fit="contain" mah="70vh" radius="sm" />
        )}
      </Stack>
    </Card>
  )
}
