import { Alert, Anchor, Badge, Button, Card, Code, Group, Loader, Stack, Table, Text } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconFileText, IconPlus, IconSettings } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useModuleEnabled } from '../../api/modules'
import { useSimplePages } from '../../api/simplePages'
import type { SimplePageItem } from '../../api/types'
import { CopyLinkButton } from '../../components/CopyLinkButton'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { formatDate, formatDateTime } from '../../lib/format'
import { ModuleGate } from './ModuleOff'
import { SimplePageNewModal } from './SimplePageNewModal'
import { VisibilityBadge } from './VisibilityControl'

/** The page's state: its live edition, or that only drafts exist. */
export function SimplePageState({ page }: { page: SimplePageItem }) {
  const { t, i18n } = useTranslation()
  return (
    <Group gap={6}>
      {page.live ? (
        <Badge variant="light" color="teal">
          {t('admin.simplePages.state.live', { edition: page.live.edition, date: formatDate(page.live.publishedAt, i18n.language) })}
        </Badge>
      ) : (
        <Badge variant="light" color="gray">
          {page.drafts > 0 ? t('admin.simplePages.state.draftOnly') : t('admin.simplePages.state.notPublished')}
        </Badge>
      )}
      {page.live && page.drafts > 0 && (
        <Text size="xs" c="dimmed">
          {t('admin.simplePages.state.drafts', { count: page.drafts })}
        </Text>
      )}
    </Group>
  )
}

function List() {
  const { t, i18n } = useTranslation()
  const pages = useSimplePages()
  if (pages.isPending) return <Loader />
  if (pages.isError) return <Alert color="red">{errorText(t, pages.error)}</Alert>
  if (pages.data.length === 0) {
    return (
      <Card withBorder>
        <EmptyState icon={IconFileText} title={t('admin.simplePages.empty')} hint={t('admin.simplePages.emptyHint')} />
      </Card>
    )
  }
  return (
    <Card withBorder p={0}>
      <Table.ScrollContainer minWidth={720}>
        <Table verticalSpacing="sm" horizontalSpacing="md">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.simplePages.col.title')}</Table.Th>
              <Table.Th>{t('admin.simplePages.col.address')}</Table.Th>
              <Table.Th>{t('admin.simplePages.col.visibility')}</Table.Th>
              <Table.Th>{t('admin.simplePages.col.state')}</Table.Th>
              <Table.Th>{t('admin.simplePages.col.updated')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {pages.data.map((p) => (
              <Table.Tr key={p.id} data-testid={`simple-page-${p.id}`}>
                <Table.Td>
                  <Anchor component={Link} to={`/admin/modules/pages/${p.id}`} fw={500}>
                    {p.title || p.slug}
                  </Anchor>
                </Table.Td>
                <Table.Td>
                  <Group gap={4} wrap="nowrap">
                    <Code>/p/{p.slug}</Code>
                    <CopyLinkButton value={`${window.location.origin}/p/${p.slug}`} label={t('admin.simplePages.live.copyLink')} />
                  </Group>
                </Table.Td>
                <Table.Td>
                  <VisibilityBadge value={p.visibility} />
                </Table.Td>
                <Table.Td>
                  <SimplePageState page={p} />
                </Table.Td>
                <Table.Td>
                  <Text size="sm" c="dimmed">
                    {formatDateTime(p.updatedAt, i18n.language)}
                  </Text>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Card>
  )
}

/** The Pages module's admin page: every simple page, a new one, and the rules settings. */
export function SimplePagesPage() {
  const { t } = useTranslation()
  const on = useModuleEnabled('pages') === true
  const [opened, { open, close }] = useDisclosure(false)
  return (
    <Stack>
      <PageHeader icon={IconFileText} title={t('admin.simplePages.title')} description={t('admin.simplePages.description')}
        actions={on && (
          <Group gap="xs">
            <Button variant="default" component={Link} to="/admin/modules/pages/settings" leftSection={<IconSettings size={16} />}>
              {t('admin.simplePages.settings')}
            </Button>
            <Button leftSection={<IconPlus size={16} />} onClick={open}>
              {t('admin.simplePages.newPage')}
            </Button>
          </Group>
        )} />
      <ModuleGate code="pages">
        <List />
      </ModuleGate>
      <SimplePageNewModal opened={opened} onClose={close} />
    </Stack>
  )
}
