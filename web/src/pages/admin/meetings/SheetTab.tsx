import { Alert, Button, Card, Group, Image, Loader, SegmentedControl, SimpleGrid, Stack, Text } from '@mantine/core'
import { IconPrinter } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { sheetURL, useSheetPreview, type Meeting } from '../../../api/meetings'
import { errorText } from '../../../lib/errors'

/** The sheet as it will be printed, blank or filled in for an invented owner. */
export function SheetTab({ m, dirty }: { m: Meeting; dirty: boolean }) {
  const { t, i18n } = useTranslation()
  const [view, setView] = useState<'blank' | 'sample'>('blank')
  const pages = useSheetPreview(m.id, m.rev, view === 'sample', i18n.language)
  return (
    <Stack>
      {dirty && <Alert color="orange" variant="light">{t('meetings.sheet.unsaved')}</Alert>}
      <Group justify="space-between">
        <SegmentedControl value={view} onChange={(v) => setView(v as typeof view)}
          data={(['blank', 'sample'] as const).map((v) => ({ value: v, label: t(`meetings.sheet.${v}`) }))} />
        <Button leftSection={<IconPrinter size={16} />} component="a" href={sheetURL(m.id, i18n.language)} target="_blank" rel="noopener" data-testid="sheet-print">
          {t('meetings.sheet.print')}
        </Button>
      </Group>
      <Text size="sm" c="dimmed">{t(m.state === 'draft' ? 'meetings.sheet.draftHint' : 'meetings.sheet.openHint')}</Text>
      {pages.isPending && <Loader />}
      {pages.isError && <Alert color="red">{errorText(t, pages.error)}</Alert>}
      {pages.data && (
        <SimpleGrid cols={{ base: 1, md: 2 }}>
          {pages.data.pages.map((src, i) => (
            <Card key={i} withBorder p={0} bg="white"><Image src={src} alt={t('meetings.sheet.page', { n: i + 1 })} /></Card>
          ))}
        </SimpleGrid>
      )}
    </Stack>
  )
}
