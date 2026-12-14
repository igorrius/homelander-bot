import { Alert, Anchor, Badge, Button, Card, Code, Divider, Group, Loader, Stack, Text } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconFileText, IconPlus, IconSettings } from '@tabler/icons-react'
import { Fragment } from 'react'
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
import { useCan } from '../../lib/permissions'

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
      {pages.data.map((p, i) => (
        <Fragment key={p.id}>
          {i > 0 && <Divider />}
          <Group justify="space-between" align="flex-start" gap="sm" p="md" data-testid={`simple-page-${p.id}`}>
            <Stack gap={4} style={{ flex: '1 1 260px', minWidth: 0 }}>
              <Anchor component={Link} to={`/admin/modules/pages/${p.id}`} fw={500}>
                {p.title || p.slug}
              </Anchor>
              <Group gap={4} wrap="nowrap">
                <Code>/p/{p.slug}</Code>
                <CopyLinkButton value={`${window.location.origin}/p/${p.slug}`} label={t('admin.simplePages.live.copyLink')} />
                <Text size="xs" c="dimmed">
                  {formatDateTime(p.updatedAt, i18n.language)}
                </Text>
              </Group>
            </Stack>
            <Group gap={6} justify="flex-end">
              <VisibilityBadge value={p.visibility} />
              <SimplePageState page={p} />
            </Group>
          </Group>
        </Fragment>
      ))}
    </Card>
  )
}

/** The Pages module's admin page: every simple page, a new one, and the rules settings. */
export function SimplePagesPage() {
  const { t } = useTranslation()
  const on = useModuleEnabled('pages') === true
  const maySettings = useCan('pages.manage')
  const [opened, { open, close }] = useDisclosure(false)
  return (
    <Stack>
      <PageHeader icon={IconFileText} title={t('admin.simplePages.title')} description={t('admin.simplePages.description')}
        actions={on && (
          <Group gap="xs">
            {maySettings && (
              <Button variant="default" component={Link} to="/admin/modules/pages/settings" leftSection={<IconSettings size={16} />}>
                {t('admin.simplePages.settings')}
              </Button>
            )}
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
