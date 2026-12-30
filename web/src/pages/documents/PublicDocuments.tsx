import { Alert, Button, Card, Center, Container, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { IconDownload, IconExternalLink } from '@tabler/icons-react'
import { useEffect, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'
import { ApiError } from '../../api/client'
import { useDocumentLink, useDocumentShelf } from '../../api/documents'
import { useMe, useSite } from '../../api/public'
import { DocumentIcon } from '../../components/documents/DocumentIcon'
import { replacePage, useDocumentMeta } from '../../lib/documents'
import { Shelf } from '../../components/documents/Shelf'
import { SiteHeader } from '../../components/SiteHeader'
import { VersionFooter } from '../../components/VersionFooter'
import { errorText } from '../../lib/errors'
import { useLocalized } from '../../lib/localized'
import { NotFoundPage } from '../NotFoundPage'
import { SitePageRoute } from '../SitePageRoute'

function Frame({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const site = useSite()
  const text = useLocalized()
  return (
    <>
      <SiteHeader title={text(site.data?.communityName) || t('home.title')} />
      <Container size="md" py="xl">
        {children}
        <Center mt="xl"><VersionFooter /></Center>
      </Container>
    </>
  )
}

/** /documents: the site's own page of that name, else our default list. */
export function DocumentsSiteRoute() {
  const site = useSite()
  if (site.data?.pages?.includes('/documents')) return <SitePageRoute page="documents" />
  return <DocumentsList />
}

function DocumentsList() {
  const { t } = useTranslation()
  const me = useMe()
  const q = useDocumentShelf(me.data?.id)
  if (q.error instanceof ApiError && q.error.status === 404) return <NotFoundPage />
  return (
    <Frame>
      <Stack gap="lg">
        <Stack gap={4}>
          <Title order={1}>{t('documents.title')}</Title>
          <Text c="dimmed">{t('documents.subtitle')}</Text>
        </Stack>
        {q.isError ? <Alert color="red">{errorText(t, q.error)}</Alert> : <Shelf shelf={q.data} />}
      </Stack>
    </Frame>
  )
}


/**
 * /documents/<code>, for whatever the server did not open by itself: a residents' or admins' document needs the
 * reader's session, which only a request of the app's own carries when the link comes from a messenger or another site.
 */
export function DocumentLinkPage() {
  const { t } = useTranslation()
  const { code = '' } = useParams()
  const meta = useDocumentMeta()
  const q = useDocumentLink(code)
  const open = q.data?.open
  useEffect(() => {
    if (open) replacePage(open)
  }, [open])
  if (q.isPending) return <Frame><Loader /></Frame>
  const card = (children: ReactNode) => <Frame><Card withBorder maw={560}><Stack gap="md">{children}</Stack></Card></Frame>
  if (q.isError) {
    const why = q.error instanceof ApiError ? q.error.code : ''
    if (why === 'needs_login') {
      return card(<>
        <Text>{t('documents.needsLogin')}</Text>
        <Group><Button component={Link} to={`/login?next=${encodeURIComponent(`/documents/${code}`)}`}>{t('documents.login')}</Button></Group>
      </>)
    }
    return card(<>
      <Text>{why === 'residents_only' ? t('documents.residentsOnly') : why === 'not_found' ? t('documents.gone') : errorText(t, q.error)}</Text>
      <Group><Button variant="default" component={Link} to="/documents">{t('documents.allDocuments')}</Button></Group>
    </>)
  }
  const d = q.data
  const office = d.kind === 'word' || d.kind === 'excel'
  return card(<>
    <Group wrap="nowrap" gap="sm">
      <DocumentIcon kind={d.kind} />
      <Stack gap={0} style={{ minWidth: 0 }}>
        <Title order={1} size="h4" style={{ overflowWrap: 'anywhere' }}>{d.title}</Title>
        <Text size="xs" c="dimmed">{meta(d)}</Text>
      </Stack>
    </Group>
    <Group gap="xs">
      <Button component="a" href={d.open} leftSection={office ? <IconDownload size={16} /> : <IconExternalLink size={16} />}>
        {t(d.kind === 'link' ? 'documents.toSite' : office ? 'documents.download' : 'documents.open')}
      </Button>
      <Button variant="default" component={Link} to="/documents">{t('documents.allDocuments')}</Button>
    </Group>
  </>)
}
