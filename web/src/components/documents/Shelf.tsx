import { Alert, Button, Card, Divider, Group, Loader, Stack, Text, TextInput, Title, UnstyledButton } from '@mantine/core'
import { IconFolders, IconSearch } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { DocumentShelf, LibraryDocument } from '../../api/documents'
import { CountBadge } from '../CountBadge'
import { EmptyState } from '../EmptyState'
import { matches, useDocumentMeta } from '../../lib/documents'
import { DocumentIcon } from './DocumentIcon'

function Row({ d }: { d: LibraryDocument }) {
  const meta = useDocumentMeta()
  return (
    <UnstyledButton component="a" href={d.link} target="_blank" rel="noopener" px="md" py="sm" display="block">
      <Group wrap="nowrap" gap="sm">
        <DocumentIcon kind={d.kind} />
        <Stack gap={0} style={{ flex: 1, minWidth: 0 }}>
          <Text fw={500} style={{ overflowWrap: 'anywhere' }}>{d.title}</Text>
          {d.description && <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{d.description}</Text>}
          <Text size="xs" c="dimmed">{meta(d)}</Text>
        </Stack>
      </Group>
    </UnstyledButton>
  )
}

/** The documents a reader may open, by section, with a search by name. */
export function Shelf({ shelf }: { shelf: DocumentShelf | undefined }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  if (!shelf) return <Loader />
  const find = q.trim()
  const groups = shelf.groups
    .map((g) => ({ ...g, documents: g.documents.filter((d) => matches(find, d.title, d.description, g.section)) }))
    .filter((g) => g.documents.length > 0)
  const empty = !shelf.groups.some((g) => g.documents.length > 0)
  const sections = shelf.groups.some((g) => g.section)
  return (
    <Stack gap="lg">
      {shelf.signIn && (
        <Alert variant="light">
          <Group justify="space-between" gap="sm">
            <Text size="sm">{t('documents.signIn')}</Text>
            <Button size="xs" component={Link} to={`/login?next=${encodeURIComponent(location.pathname)}`}>{t('documents.login')}</Button>
          </Group>
        </Alert>
      )}
      {empty ? <EmptyState icon={IconFolders} title={t('documents.none')} hint={t('documents.noneHint')} /> : (
        <TextInput value={q} onChange={(e) => setQ(e.currentTarget.value)} placeholder={t('documents.search')} aria-label={t('documents.search')}
          leftSection={<IconSearch size={16} />} />
      )}
      {!empty && groups.length === 0 && <Text c="dimmed">{t('documents.noneFound')}</Text>}
      {groups.map((g) => (
        <Stack key={g.section} gap="xs">
          {sections && (
            <Group gap={8}>
              <Title order={2} size="h5">{g.section || t('documents.other')}</Title>
              <CountBadge size="sm" variant="light" n={g.documents.length} />
            </Group>
          )}
          <Card withBorder p={0}>
            {g.documents.map((d, i) => (
              <Fragment key={d.link}>
                {i > 0 && <Divider />}
                <Row d={d} />
              </Fragment>
            ))}
          </Card>
        </Stack>
      ))}
    </Stack>
  )
}
