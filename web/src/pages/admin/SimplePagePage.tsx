import { Alert, Anchor, Badge, Button, Card, Divider, Group, Loader, Stack, Tabs, Text, TextInput, ThemeIcon } from '@mantine/core'
import { IconExternalLink, IconFileText, IconHistory, IconPencil, IconPlus, IconSend, IconSettings, IconWorld } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { useSite } from '../../api/public'
import {
  useCreateSimpleDraft, useDeleteSimplePage, usePublishSimpleVersion, useSimplePage, useUnpublishSimplePage, useUpdateSimplePage,
} from '../../api/simplePages'
import type { SimplePage, SimpleVersion, Visibility } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CopyLinkButton } from '../../components/CopyLinkButton'
import { PageHeader } from '../../components/PageHeader'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { pickTitle } from '../../lib/localized'
import { ModuleGate } from './ModuleOff'
import { PageVisibilityControl } from './SimplePageNewModal'
import { SimplePageSendModal } from './SimplePageSendModal'
import { VisibilityBadge } from './VisibilityControl'

type Tab = 'live' | 'drafts' | 'history' | 'settings'
const tabs: Tab[] = ['live', 'drafts', 'history', 'settings']

const editorPath = (v: SimpleVersion) => `/admin/modules/pages/${v.pageId}/versions/${v.id}`

function Who({ v }: { v: SimpleVersion }) {
  const { t, i18n } = useTranslation()
  const parts = [formatDateTime(v.publishedAt ?? v.updatedAt, i18n.language)]
  const by = v.publishedBy ?? v.updatedBy ?? v.createdBy
  if (by) parts.push(by.name)
  if (v.createdVia) parts.push(t('admin.simplePages.drafts.via', { agent: v.createdVia }))
  return (
    <Text size="xs" c="dimmed">
      {parts.join(' · ')}
    </Text>
  )
}

function LiveTab({ page, versions, title }: { page: SimplePage; versions: SimpleVersion[]; title: string }) {
  const { t, i18n } = useTranslation()
  const live = versions.find((v) => v.status === 'published')
  const unpublish = useUnpublishSimplePage(page.id)
  const [sending, setSending] = useState(false)
  if (!live) {
    return (
      <Card withBorder radius="lg" padding="lg" style={{ borderStyle: 'dashed' }} data-testid="simple-live">
        <Group gap="md" wrap="nowrap" align="flex-start">
          <ThemeIcon variant="light" color="gray" size={40} radius="md" aria-hidden>
            <IconWorld size={22} />
          </ThemeIcon>
          <div>
            <Text fw={600}>{t('admin.simplePages.live.none')}</Text>
            <Text size="sm" c="dimmed">{t('admin.simplePages.live.noneHint')}</Text>
          </div>
        </Group>
      </Card>
    )
  }
  return (
    <Card withBorder radius="lg" padding="lg" data-testid="simple-live">
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start">
          <Group gap="md" wrap="nowrap" align="flex-start">
            <ThemeIcon variant="light" color="teal" size={40} radius="md" aria-hidden>
              <IconWorld size={22} />
            </ThemeIcon>
            <Stack gap={2}>
              <Text fw={600}>{t('admin.simplePages.live.edition', { edition: live.edition })}</Text>
              <Text size="sm" c="dimmed">
                {t('admin.simplePages.live.publishedAt', { date: formatDateTime(live.publishedAt, i18n.language) })}
                {live.publishedBy && ` · ${t('admin.simplePages.live.by', { name: live.publishedBy.name })}`}
              </Text>
              {live.note && <Text size="sm">{live.note}</Text>}
            </Stack>
          </Group>
          <VisibilityBadge value={page.visibility} />
        </Group>
        <Group gap="xs">
          <Button variant="light" component="a" href={`/p/${page.slug}`} target="_blank" leftSection={<IconExternalLink size={16} />}>
            {t('admin.simplePages.live.open')}
          </Button>
          <CopyLinkButton value={`${window.location.origin}/p/${page.slug}`} label={t('admin.simplePages.live.copyLink')} />
          <Button variant="light" leftSection={<IconSend size={16} />} onClick={() => setSending(true)}>
            {t('admin.simplePages.send.open')}
          </Button>
          <Button variant="default" component={Link} to={editorPath(live)} leftSection={<IconPencil size={16} />}>
            {t('admin.simplePages.history.view')}
          </Button>
          <ConfirmButton variant="subtle" color="red" loading={unpublish.isPending} message={t('admin.simplePages.live.unpublishConfirm')}
            onConfirm={() => unpublish.mutate()}>
            {t('admin.simplePages.live.unpublish')}
          </ConfirmButton>
        </Group>
        {unpublish.error && <Alert color="red">{errorText(t, unpublish.error)}</Alert>}
      </Stack>
      {sending && <SimplePageSendModal pageId={page.id} title={title} opened onClose={() => setSending(false)} />}
    </Card>
  )
}

function DraftsTab({ page, versions }: { page: SimplePage; versions: SimpleVersion[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useCreateSimpleDraft(page.id)
  const drafts = versions.filter((v) => v.status === 'draft')
  return (
    <Stack>
      <Group>
        <Button leftSection={<IconPlus size={16} />} loading={create.isPending}
          onClick={() => create.mutate({}, { onSuccess: (v) => navigate(editorPath(v)) })}>
          {t('admin.simplePages.drafts.new')}
        </Button>
        <Text size="sm" c="dimmed">{t('admin.simplePages.drafts.newHint')}</Text>
      </Group>
      {create.error && <Alert color="red">{errorText(t, create.error)}</Alert>}
      {drafts.length === 0 ? (
        <Text c="dimmed">{t('admin.simplePages.drafts.empty')}</Text>
      ) : (
        <Card withBorder p={0}>
          {drafts.map((v, i) => (
            <Fragment key={v.id}>
              {i > 0 && <Divider />}
              <Stack gap={2} p="md">
                <Anchor component={Link} to={editorPath(v)} fw={500}>
                  {t('admin.simplePages.drafts.item', { id: v.id })}
                </Anchor>
                {v.note && <Text size="sm">{v.note}</Text>}
                <Who v={v} />
              </Stack>
            </Fragment>
          ))}
        </Card>
      )}
    </Stack>
  )
}

function EditionRow({ v }: { v: SimpleVersion }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const publish = usePublishSimpleVersion(v.id)
  const copy = useCreateSimpleDraft(v.pageId)
  const error = publish.error ?? copy.error
  return (
    <Stack gap={6} p="md" data-testid={`edition-${v.edition}`}>
      <Group justify="space-between" align="flex-start" gap="sm">
        <Stack gap={2} style={{ flex: '1 1 240px', minWidth: 0 }}>
          <Group gap="xs">
            <Anchor component={Link} to={editorPath(v)} fw={500}>
              {t('admin.simplePages.live.edition', { edition: v.edition })}
            </Anchor>
            <Badge variant="light" color={v.status === 'published' ? 'teal' : 'gray'}>
              {v.status === 'published' ? t('admin.simplePages.history.current') : t('admin.simplePages.history.archived')}
            </Badge>
          </Group>
          {v.note && <Text size="sm">{v.note}</Text>}
          <Who v={v} />
        </Stack>
        <Group gap="xs">
          {v.status === 'archived' && (
            <ConfirmButton size="xs" variant="light" loading={publish.isPending}
              message={t('admin.simplePages.history.republishConfirm', { edition: v.edition })} onConfirm={() => publish.mutate()}>
              {t('admin.simplePages.history.republish')}
            </ConfirmButton>
          )}
          <Button size="xs" variant="default" loading={copy.isPending}
            onClick={() => copy.mutate({ fromEdition: v.edition ?? undefined }, { onSuccess: (d) => navigate(editorPath(d)) })}>
            {t('admin.simplePages.history.copy')}
          </Button>
        </Group>
      </Group>
      {error && <Alert color="red">{errorText(t, error)}</Alert>}
    </Stack>
  )
}

function HistoryTab({ versions }: { versions: SimpleVersion[] }) {
  const { t } = useTranslation()
  const editions = versions.filter((v) => v.edition !== null).sort((a, b) => (b.edition ?? 0) - (a.edition ?? 0))
  if (editions.length === 0) return <Text c="dimmed">{t('admin.simplePages.history.empty')}</Text>
  return (
    <Card withBorder p={0}>
      {editions.map((v, i) => (
        <Fragment key={v.id}>
          {i > 0 && <Divider />}
          <EditionRow v={v} />
        </Fragment>
      ))}
    </Card>
  )
}

function SettingsTab({ page, versions }: { page: SimplePage; versions: SimpleVersion[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const update = useUpdateSimplePage(page.id)
  const del = useDeleteSimplePage(page.id)
  const frozen = versions.some((v) => v.edition !== null)
  const [slug, setSlug] = useState(page.slug)
  const [visibility, setVisibility] = useState<Visibility>(page.visibility)
  const { message, fields } = useApiErrors(update.error)
  return (
    <Stack maw={640}>
      <Card withBorder padding="md">
        <Stack>
          <TextInput label={t('admin.simplePages.new.slug')} value={slug} disabled={frozen} leftSection="/p/" leftSectionWidth={36}
            description={frozen ? t('admin.simplePages.pageSettings.slugFrozen') : t('admin.simplePages.new.slugHint')}
            onChange={(e) => setSlug(e.currentTarget.value.toLowerCase())} error={fields.slug} />
          <PageVisibilityControl value={visibility} onChange={setVisibility} />
          {message && <Alert color="red">{message}</Alert>}
          {update.isSuccess && <Text size="sm" c="teal">{t('common.saved')}</Text>}
          <Group justify="flex-end">
            <Button loading={update.isPending} onClick={() => update.mutate({ ...(frozen ? {} : { slug }), visibility })}>
              {t('admin.simplePages.pageSettings.save')}
            </Button>
          </Group>
        </Stack>
      </Card>
      <Group>
        <ConfirmButton color="red" variant="light" loading={del.isPending} message={t('admin.simplePages.pageSettings.deleteConfirm')}
          onConfirm={() => del.mutate(undefined, { onSuccess: () => navigate('/admin/modules/pages') })}>
          {t('admin.simplePages.pageSettings.delete')}
        </ConfirmButton>
      </Group>
      {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
    </Stack>
  )
}

function Content({ id }: { id: number }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const locale = useSite().data?.defaultLocale ?? 'uk'
  const q = useSimplePage(id)
  const raw = params.get('tab') as Tab | null
  const tab: Tab = raw && tabs.includes(raw) ? raw : 'live'
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const { page, versions } = q.data
  const titled = versions.find((v) => v.status === 'published') ?? versions[0]
  const title = titled ? pickTitle(titled.title, locale) : ''
  return (
    <Stack>
      <PageHeader icon={IconFileText} title={title || page.slug} description={`/p/${page.slug}`} />
      <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'live' }, { replace: true })} keepMounted={false}>
        <Tabs.List mb="lg">
          <Tabs.Tab value="live" leftSection={<IconWorld size={16} />}>{t('admin.simplePages.tabs.live')}</Tabs.Tab>
          <Tabs.Tab value="drafts" leftSection={<IconPencil size={16} />}>{t('admin.simplePages.tabs.drafts')}</Tabs.Tab>
          <Tabs.Tab value="history" leftSection={<IconHistory size={16} />}>{t('admin.simplePages.tabs.history')}</Tabs.Tab>
          <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.simplePages.tabs.settings')}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="live"><LiveTab page={page} versions={versions} title={title} /></Tabs.Panel>
        <Tabs.Panel value="drafts"><DraftsTab page={page} versions={versions} /></Tabs.Panel>
        <Tabs.Panel value="history"><HistoryTab versions={versions} /></Tabs.Panel>
        <Tabs.Panel value="settings"><SettingsTab key={page.updatedAt} page={page} versions={versions} /></Tabs.Panel>
      </Tabs>
    </Stack>
  )
}

/** One simple page: its live edition, drafts, history and settings. */
export function SimplePagePage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  return (
    <Stack>
      <BackLink to="/admin/modules/pages">{t('admin.simplePages.title')}</BackLink>
      <ModuleGate code="pages">
        <Content id={id} />
      </ModuleGate>
    </Stack>
  )
}
