import { Anchor, Card, Group, Stack, Text, Title } from '@mantine/core'
import { IconFileText } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyModules } from '../../api/modules'
import { useVisibleSimplePages } from '../../api/simplePages'

/** The community's pages the user may read (rules, contacts); nothing while there are none. */
export function SimplePagesCard() {
  const { t } = useTranslation()
  const on = useMyModules().data?.some((m) => m.code === 'pages') ?? false
  const pages = useVisibleSimplePages(on)
  if (!on || !pages.data || pages.data.length === 0) return null
  return (
    <Card withBorder radius="lg" padding="lg" data-testid="cabinet-pages">
      <Stack gap="sm">
        <Group gap="xs" wrap="nowrap">
          <IconFileText size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
          <div>
            <Title order={2} size="h4">{t('cabinet.pages.title')}</Title>
            <Text size="sm" c="dimmed">{t('cabinet.pages.hint')}</Text>
          </div>
        </Group>
        <Stack gap={6}>
          {pages.data.map((p) => (
            <Anchor key={p.slug} component={Link} to={p.url} fw={500}>
              {p.title || p.slug}
            </Anchor>
          ))}
        </Stack>
      </Stack>
    </Card>
  )
}
