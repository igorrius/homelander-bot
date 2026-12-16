import { Anchor, Card, Group, Stack, Title } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { pickText } from '../../api/installedModules'
import { type MyPage, type PageButton, useModulePage, useMyPages } from '../../api/modulePages'
import { PageBlocks } from '../../components/modulePage/PageBlocks'
import { pageIcon, pagePath } from '../../components/modulePage/pageKit'

/** One page's card: what the module answers for surface "card", and a link to the whole page. */
function PageCard({ p }: { p: MyPage }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const q = useModulePage(p.module, p.name, '', 'card', i18n.language)
  const icon = { C: pageIcon(p.icon, p.iconNodes) }
  const to = pagePath('cabinet', p.module, p.name)
  // On the home page every button leads into the page itself, where calls and forms run.
  const press = (b: PageButton) => {
    if (b.url) {
      if (b.url.startsWith('/')) navigate(b.url)
      else window.open(b.url, '_blank', 'noopener')
    } else navigate(pagePath('cabinet', p.module, b.page ?? p.name, b.arg ?? ''))
  }
  if (q.error) return null
  return (
    <Card data-testid={`page-card-${p.module}-${p.name}`}>
      <Stack gap="sm">
        <Group justify="space-between" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <icon.C size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
            <Title order={2} size="h4">{q.data?.title || pickText(p.title, i18n.language)}</Title>
          </Group>
          <Anchor component={Link} to={to} size="sm">{t('modulePage.open')}</Anchor>
        </Group>
        {q.data && <PageBlocks blocks={q.data.blocks} actions={{ arg: '', press, go: () => navigate(to), form: () => null }} />}
      </Stack>
    </Card>
  )
}

/** The cards of module pages that asked for one on the cabinet home; nothing when there are none. */
export function ModulePagesCard() {
  const pages = useMyPages().data?.filter((p) => p.card && p.surfaces.includes('cabinet')) ?? []
  return (
    <>
      {pages.map((p) => <PageCard key={`${p.module}:${p.name}`} p={p} />)}
    </>
  )
}
