import { Alert, Stack, Text, Title } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { useDocumentShelf } from '../../api/documents'
import { useMe } from '../../api/public'
import { Shelf } from '../../components/documents/Shelf'
import { errorText } from '../../lib/errors'

/** The community's documents this person may open. */
export function MyDocumentsPage() {
  const { t } = useTranslation()
  const q = useDocumentShelf(useMe().data?.id)
  return (
    <Stack gap="lg">
      <Stack gap={2}>
        <Title order={1} size="h2">{t('documents.title')}</Title>
        <Text c="dimmed">{t('documents.subtitle')}</Text>
      </Stack>
      {q.isError ? <Alert color="red">{errorText(t, q.error)}</Alert> : <Shelf shelf={q.data} />}
    </Stack>
  )
}
