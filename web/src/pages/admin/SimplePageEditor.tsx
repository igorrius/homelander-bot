import {
  ActionIcon, Alert, Badge, Button, Card, Code, Group, Loader, Popover, SegmentedControl, SimpleGrid, Stack, Tabs, Text, Textarea, TextInput, Title,
} from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconHelp } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import { ApiError } from '../../api/client'
import { useSite } from '../../api/public'
import {
  useCreateSimpleDraft, useDeleteSimpleVersion, usePublishSimpleVersion, useRenderMarkdown, useSaveSimpleVersion, useSimplePage,
  useSimpleVersion,
} from '../../api/simplePages'
import type { LocalizedText, RenderedMarkdown, SimpleVersionFull } from '../../api/types'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { RenderedPage } from '../../components/RenderedPage'
import type { Locale } from '../../i18n'
import { errorText, useApiErrors } from '../../lib/errors'
import { useLanguageName, useLanguages } from '../../lib/languages'
import { ModuleGate } from './ModuleOff'

const debounceMs = 500

/** The server's rendering of md, refreshed debounceMs after the last change; starts from initial. */
function usePreview(md: string, initial: RenderedMarkdown | undefined, enabled: boolean): RenderedMarkdown | undefined {
  const render = useRenderMarkdown()
  const [out, setOut] = useState(initial)
  const [renderedFor, setRenderedFor] = useState(md)
  const { mutate } = render
  useEffect(() => {
    if (!enabled || md === renderedFor) return
    const timer = window.setTimeout(() => {
      mutate(md, { onSuccess: (r) => setOut(r) })
      setRenderedFor(md)
    }, debounceMs)
    return () => window.clearTimeout(timer)
  }, [md, renderedFor, enabled, mutate])
  return out
}

function Outline({ r }: { r: RenderedMarkdown | undefined }) {
  const { t } = useTranslation()
  if (!r) return null
  return (
    <Stack gap="xs">
      <Group gap={6}>
        <Text size="sm" fw={500}>{t('admin.simplePages.editor.items')}:</Text>
        {r.outline.length === 0 ? (
          <Text size="sm" c="dimmed">{t('admin.simplePages.editor.noItems')}</Text>
        ) : (
          r.outline.filter((a) => a.kind === 'item' || /^\d/.test(a.id)).map((a) => (
            <Badge key={a.id} variant="light" color="gray" radius="sm" style={{ textTransform: 'none' }}>{a.id}</Badge>
          ))
        )}
      </Group>
      {r.warnings.map((w) => (
        <Alert key={`${w.code}-${w.anchor}`} color="yellow" p="xs">
          {t(`admin.simplePages.editor.warning.${w.code}`, { anchor: w.anchor })}
        </Alert>
      ))}
    </Stack>
  )
}

interface EditorProps {
  v: SimpleVersionFull
  nextEdition: number
  onReload(): void
  /** The language tab and the phone's text/preview switch outlive a save (it remounts the editor). */
  locale: Locale | null
  setLocale(l: Locale): void
  view: 'source' | 'preview'
  setView(v: 'source' | 'preview'): void
}

function Editor({ v, nextEdition, onReload, locale: chosen, setLocale, view, setView }: EditorProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const def = (useSite().data?.defaultLocale ?? 'uk') as Locale
  // The default first, then the other languages the community uses.
  const enabled = useLanguages()
  const languageName = useLanguageName()
  const locales = [def, ...enabled.filter((l) => l !== def)]
  const wide = useMediaQuery('(min-width: 62em)', true, { getInitialValueInEffect: false })
  const readOnly = v.status !== 'draft'
  const locale = chosen ?? def
  const [title, setTitle] = useState<LocalizedText>(v.title)
  const [body, setBody] = useState<LocalizedText>(v.body)
  const [note, setNote] = useState(v.note)
  const save = useSaveSimpleVersion(v.id)
  const publish = usePublishSimpleVersion(v.id)
  const del = useDeleteSimpleVersion(v.id)
  const copy = useCreateSimpleDraft(v.pageId)
  const md = body[locale] ?? ''
  const preview = usePreview(md, v.render[locale], !readOnly)
  const dirty = JSON.stringify(title) !== JSON.stringify(v.title) || JSON.stringify(body) !== JSON.stringify(v.body) || note !== v.note
  const conflict = save.error instanceof ApiError && save.error.status === 409
  // Fields are locked while a save is on its way: the editor reloads from its answer.
  const locked = readOnly || save.isPending || publish.isPending
  const { message, fields } = useApiErrors(conflict ? null : (save.error ?? publish.error))
  const edition = v.edition ?? nextEdition
  const input = { title, body, note, updatedAt: v.updatedAt }

  // mutateAsync, not mutate with callbacks: saving remounts the editor (its key
  // is the draft's updatedAt), and per-call callbacks of an unmounted editor never run.
  const doPublish = async () => {
    try {
      if (dirty && !readOnly) await save.mutateAsync(input)
      await publish.mutateAsync()
      navigate(`/admin/modules/pages/${v.pageId}`)
    } catch {
      // shown from save.error / publish.error
    }
  }

  const source = (
    <Textarea label={t('admin.simplePages.editor.source')} value={md} readOnly={locked} autosize minRows={16} maxRows={40}
      styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)', fontSize: 14 } }} error={fields[`body.${locale}`]}
      onChange={(e) => {
        const value = e.currentTarget.value
        save.reset()
        setBody((b) => ({ ...b, [locale]: value }))
      }} />
  )
  const shown = readOnly ? v.render[locale] : preview
  const previewPane = (
    <Stack gap={4}>
      <Text size="sm" fw={500}>{t('admin.simplePages.editor.preview')}</Text>
      <Card withBorder padding="md" mih={200}>
        {shown && <RenderedPage html={shown.html} />}
      </Card>
    </Stack>
  )
  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <Stack gap={2}>
          <Title order={2} size="h3">
            {v.edition !== null ? t('admin.simplePages.editor.edition', { edition: v.edition }) : t('admin.simplePages.editor.draft', { id: v.id })}
          </Title>
          {v.createdVia && <Text size="sm" c="dimmed">{t('admin.simplePages.editor.via', { agent: v.createdVia })}</Text>}
        </Stack>
        <Group gap="xs">
          <Popover width={320} position="bottom-end" withArrow>
            <Popover.Target>
              <ActionIcon variant="subtle" color="gray" size="lg" aria-label={t('admin.simplePages.editor.help')} title={t('admin.simplePages.editor.help')}>
                <IconHelp size={20} />
              </ActionIcon>
            </Popover.Target>
            <Popover.Dropdown>
              <Code block>{t('admin.simplePages.editor.cheat')}</Code>
            </Popover.Dropdown>
          </Popover>
          {readOnly ? (
            <>
              {v.status === 'archived' && (
                <ConfirmButton variant="light" loading={publish.isPending} onConfirm={() => void doPublish()}
                  message={t('admin.simplePages.history.republishConfirm', { edition: v.edition })}>
                  {t('admin.simplePages.history.republish')}
                </ConfirmButton>
              )}
              <Button loading={copy.isPending}
                onClick={() => copy.mutate({ fromEdition: v.edition ?? undefined }, {
                  onSuccess: (d) => navigate(`/admin/modules/pages/${d.pageId}/versions/${d.id}`),
                })}>
                {t('admin.simplePages.editor.copy')}
              </Button>
            </>
          ) : (
            <>
              <ConfirmButton variant="subtle" color="red" loading={del.isPending} message={t('admin.simplePages.editor.deleteConfirm')}
                onConfirm={() => del.mutate(undefined, { onSuccess: () => navigate(`/admin/modules/pages/${v.pageId}?tab=drafts`) })}>
                {t('admin.simplePages.editor.delete')}
              </ConfirmButton>
              <Button variant="default" loading={save.isPending} disabled={!dirty} onClick={() => save.mutate(input)}>
                {t('admin.simplePages.editor.save')}
              </Button>
              <ConfirmButton loading={publish.isPending} message={t('admin.simplePages.editor.publishConfirm', { edition })} onConfirm={() => void doPublish()}>
                {t('admin.simplePages.editor.publish')}
              </ConfirmButton>
            </>
          )}
        </Group>
      </Group>
      {readOnly && <Alert color="blue">{t('admin.simplePages.editor.readOnly')}</Alert>}
      {conflict && (
        <Alert color="yellow">
          <Stack gap="xs" align="flex-start">
            <Text size="sm">{t('admin.simplePages.editor.conflict')}</Text>
            <Button size="xs" variant="light" onClick={onReload}>{t('admin.simplePages.editor.reload')}</Button>
          </Stack>
        </Alert>
      )}
      {message && <Alert color="red">{message}</Alert>}
      {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Tabs value={locale} onChange={(l) => l && setLocale(l as Locale)}>
        <Tabs.List>
          {locales.map((l) => (
            <Tabs.Tab key={l} value={l}>
              {languageName(l)}
              {l === def && <Text span size="xs" c="dimmed"> · {t('admin.simplePages.editor.required')}</Text>}
            </Tabs.Tab>
          ))}
        </Tabs.List>
      </Tabs>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput label={t('admin.simplePages.editor.pageTitle')} value={title[locale] ?? ''} readOnly={locked} maxLength={120}
          error={fields[`title.${locale}`]}
          onChange={(e) => {
            const value = e.currentTarget.value
            save.reset()
            setTitle((x) => ({ ...x, [locale]: value }))
          }} />
        <TextInput label={t('admin.simplePages.editor.note')} placeholder={t('admin.simplePages.editor.notePlaceholder')} value={note}
          readOnly={locked} maxLength={200} error={fields.note} onChange={(e) => setNote(e.currentTarget.value)} />
      </SimpleGrid>
      {wide ? (
        <SimpleGrid cols={2} spacing="lg">
          {source}
          {previewPane}
        </SimpleGrid>
      ) : (
        <Stack>
          <SegmentedControl value={view} onChange={(x) => setView(x as 'source' | 'preview')} data={[
            { value: 'source', label: t('admin.simplePages.editor.source') },
            { value: 'preview', label: t('admin.simplePages.editor.preview') },
          ]} />
          {view === 'source' ? source : previewPane}
        </Stack>
      )}
      <Outline r={shown} />
      {dirty && !readOnly && <Text size="sm" c="orange">{t('admin.simplePages.editor.unsaved')}</Text>}
    </Stack>
  )
}

function Content({ pageId, id }: { pageId: number; id: number }) {
  const { t } = useTranslation()
  const v = useSimpleVersion(id)
  const page = useSimplePage(pageId)
  // Remount the editor (its local texts) when the version is reloaded or saved.
  const [generation, setGeneration] = useState(0)
  const [locale, setLocale] = useState<Locale | null>(null)
  const [view, setView] = useState<'source' | 'preview'>('source')
  if (v.isPending || page.isPending) return <Loader />
  if (v.isError) return <Alert color="red">{errorText(t, v.error)}</Alert>
  if (page.isError) return <Alert color="red">{errorText(t, page.error)}</Alert>
  const next = Math.max(0, ...page.data.versions.map((x) => x.edition ?? 0)) + 1
  return (
    <Editor key={`${v.data.updatedAt}-${generation}`} v={v.data} nextEdition={next} locale={locale} setLocale={setLocale} view={view} setView={setView}
      onReload={() => void v.refetch().then(() => setGeneration((g) => g + 1))} />
  )
}

/** Writes a draft of a simple page: languages, Markdown with a live preview, its numbered items; publishes it. */
export function SimplePageEditor() {
  const { t } = useTranslation()
  const params = useParams()
  const pageId = Number(params.id)
  return (
    <Stack>
      <BackLink to={`/admin/modules/pages/${pageId}`}>{t('admin.simplePages.editor.back')}</BackLink>
      <ModuleGate code="pages">
        <Content pageId={pageId} id={Number(params.vid)} />
      </ModuleGate>
    </Stack>
  )
}
