import { Accordion, Alert, Anchor, Box, Container, Grid, Loader, Stack, Text, Title } from '@mantine/core'
import { IconInfoCircle } from '@tabler/icons-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useLocation, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../api/client'
import { useSite } from '../api/public'
import { useSimplePageRead } from '../api/simplePages'
import type { PageAnchor } from '../api/types'
import { RenderedPage } from '../components/RenderedPage'
import { SiteHeader } from '../components/SiteHeader'
import { VersionFooter } from '../components/VersionFooter'
import { errorText } from '../lib/errors'
import { formatDate } from '../lib/format'
import { useLanguageName } from '../lib/languages'
import { useLocalized } from '../lib/localized'
import { NotFoundPage } from './NotFoundPage'

function Contents({ items, search }: { items: PageAnchor[]; search: string }) {
  return (
    <Stack gap={6}>
      {items.map((a) => (
        <Anchor key={a.id} component={Link} to={{ search, hash: a.id }} size="sm" c="dimmed" pl={(a.level - 2) * 12} lineClamp={2}>
          {a.text}
        </Anchor>
      ))}
    </Stack>
  )
}

/** A simple page of the Pages module at /p/:slug (?v=<edition> for an older one). */
export function SimplePageRoute() {
  const { t, i18n } = useTranslation()
  const languageName = useLanguageName()
  const { slug = '' } = useParams()
  const [params] = useSearchParams()
  const { pathname, search, hash } = useLocation()
  const text = useLocalized()
  const site = useSite()
  const name = text(site.data?.communityName) || t('home.title')
  const rawV = params.get('v')
  const v = rawV === null ? null : Number(rawV) || 0
  const q = useSimplePageRead(slug, v, i18n.language)
  // The browser tab names the page, as index.html did for a public one; the community until it is known.
  const tabTitle = q.data?.title || text(site.data?.communityName)
  useEffect(() => {
    if (tabTitle) document.title = tabTitle
  }, [tabTitle])

  const shell = (body: React.ReactNode) => (
    <>
      <SiteHeader title={name} />
      <Container size="lg" py="xl">
        {body}
        <Box mt="xl">
          <VersionFooter />
        </Box>
      </Container>
    </>
  )

  if (q.isError) {
    const err = q.error
    if (err instanceof ApiError && err.status === 401) {
      return <Navigate to={`/login?next=${encodeURIComponent(pathname + search + hash)}`} replace />
    }
    if (err instanceof ApiError && err.status === 403) {
      return shell(
        <Alert color="blue" icon={<IconInfoCircle />} title={t('simplePage.residentsOnly')} maw={640}>
          {t('simplePage.residentsOnlyHint')}
        </Alert>,
      )
    }
    if (err instanceof ApiError && err.status === 404) return <NotFoundPage />
    return shell(<Alert color="red">{errorText(t, err)}</Alert>)
  }
  if (!q.data) return shell(<Loader />)

  const p = q.data
  const old = p.current !== null && p.current.edition !== p.edition
  const headings = p.outline.filter((a) => a.kind === 'heading' && a.level <= 3)
  const linkBase = `${window.location.origin}/p/${p.slug}${v !== null ? `?v=${p.edition}` : ''}`
  const date = formatDate(p.publishedAt, i18n.language)
  return shell(
    <Grid gap="xl">
      <Grid.Col span={{ base: 12, md: headings.length > 0 ? 9 : 12 }}>
        <Stack gap="md" maw={760}>
          <Stack gap={4}>
            <Title order={1} fz={{ base: 'h2', sm: 'h1' }}>{p.title}</Title>
            <Text c="dimmed" size="sm">
              {t('simplePage.edition', { edition: p.edition, date })}
            </Text>
          </Stack>
          {p.withdrawn ? (
            <Alert color="yellow">{t('simplePage.withdrawn', { edition: p.edition, date })}</Alert>
          ) : old ? (
            <Alert color="yellow">
              {t('simplePage.oldEdition', { edition: p.edition, date })}{' '}
              <Anchor component={Link} to={`/p/${p.slug}`} fw={500}>
                {t('simplePage.current')}
              </Anchor>
            </Alert>
          ) : null}
          {p.fallback && (
            <Text size="sm" c="dimmed">
              {t('simplePage.fallback', { lang: languageName(p.lang) })}
            </Text>
          )}
          {headings.length > 0 && (
            <Accordion variant="contained" hiddenFrom="md">
              <Accordion.Item value="contents">
                <Accordion.Control>{t('simplePage.contents')}</Accordion.Control>
                <Accordion.Panel>
                  <Contents items={headings} search={search} />
                </Accordion.Panel>
              </Accordion.Item>
            </Accordion>
          )}
          <RenderedPage html={p.html} linkBase={linkBase} hash={hash} />
        </Stack>
      </Grid.Col>
      {headings.length > 0 && (
        <Grid.Col span={3} visibleFrom="md">
          <Box style={{ position: 'sticky', top: 88 }}>
            <Text size="xs" fw={600} c="dimmed" tt="uppercase" mb="xs">
              {t('simplePage.contents')}
            </Text>
            <Contents items={headings} search={search} />
          </Box>
        </Grid.Col>
      )}
    </Grid>,
  )
}
