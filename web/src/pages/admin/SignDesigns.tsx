import { Alert, Anchor, Badge, Button, Card, FileButton, Group, Loader, Modal, Select, SegmentedControl, SimpleGrid, Stack, Switch, Text, TextInput } from '@mantine/core'
import { IconDownload, IconPencil, IconPlus, IconUpload } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useRemoveSignTemplate, useSaveSignTemplate, useSignTemplates, type SignKind, type SignTemplate, type SignTemplateInput, type SignTemplates } from '../../api/doorbell'
import { ConfirmButton } from '../../components/ConfirmButton'
import { SignPicture } from '../../components/doorbell/SignPicture'
import { saveBlob } from '../../lib/csvLines'
import { errorText, useApiErrors } from '../../lib/errors'
import { docsUrl } from '../../lib/help'

const saveTemplate = (x: { key?: string; kind: SignKind; svg: string }) => saveBlob(new Blob([x.svg], { type: 'image/svg+xml' }), `sign-${x.key ?? 'design'}-${x.kind}.svg`)

function DesignForm({ initial, data, onDone }: { initial: SignTemplateInput; data: SignTemplates; onDone(): void }) {
  const { t } = useTranslation()
  const save = useSaveSignTemplate()
  const [v, setV] = useState(initial)
  const { message, fields } = useApiErrors(save.error)
  const set = (x: Partial<SignTemplateInput>) => setV((cur) => ({ ...cur, ...x }))
  return (
    <Stack>
      <TextInput label={t('admin.doorbell.designs.name')} value={v.name} maxLength={60} error={fields.name} onChange={(e) => set({ name: e.currentTarget.value })} data-testid="design-name" />
      <SegmentedControl fullWidth value={v.kind} onChange={(kind) => set({ kind: kind as SignKind })} aria-label={t('admin.doorbell.designs.kind')}
        data={(['entrance', 'flat'] as const).map((k) => ({ value: k, label: t(`admin.doorbell.designs.kinds.${k}`) }))} />
      <Select label={t('admin.doorbell.designs.house')} value={String(v.houseId)} onChange={(x) => set({ houseId: Number(x) || 0 })} error={fields.houseId}
        data={[{ value: '0', label: t('admin.doorbell.designs.everyHouse') }, ...data.houses.map((h) => ({ value: String(h.id), label: h.name }))]} />
      <Group gap="xs">
        <FileButton accept="image/svg+xml,.svg" onChange={(f) => { if (f) void f.text().then((svg) => { save.reset(); set({ svg }) }) }}>
          {(props) => <Button {...props} variant="light" leftSection={<IconUpload size={16} />} data-testid="design-file">{t(v.svg ? 'admin.doorbell.designs.replaceFile' : 'admin.doorbell.designs.file')}</Button>}
        </FileButton>
        {v.svg && <Button variant="subtle" leftSection={<IconDownload size={16} />} onClick={() => saveTemplate(v)}>{t('admin.doorbell.designs.download')}</Button>}
      </Group>
      {v.svg && <Card withBorder padding="sm" maw={v.kind === 'flat' ? 260 : 420} w="100%" mx="auto"><SignPicture svg={v.svg} sign={data.samples[v.kind]} kind={v.kind} alt={v.name} /></Card>}
      {/* What is wrong with a file is told to whoever draws it, in the format's own (English) words. */}
      {fields.svg && <Alert color="red" p="xs" title={fields.svg}>{save.error?.details.why}</Alert>}
      <Switch label={t('admin.doorbell.designs.enabled')} checked={v.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
      {message && <Alert color="red" p="xs">{message}</Alert>}
      <Group justify="flex-end">
        <Button disabled={!v.svg} loading={save.isPending} onClick={() => save.mutate(v, { onSuccess: onDone })} data-testid="design-save">{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

function DesignCard({ x, data, onEdit }: { x: SignTemplate; data: SignTemplates; onEdit(): void }) {
  const { t } = useTranslation()
  const remove = useRemoveSignTemplate()
  const house = data.houses.find((h) => h.id === x.houseId)?.name
  return (
    <Card withBorder padding="sm" data-testid={`design-${x.key}-${x.kind}`}>
      <Stack gap="xs" h="100%" justify="space-between">
        <SignPicture svg={x.svg} sign={data.samples[x.kind]} kind={x.kind} alt={x.name} />
        <Stack gap="xs">
          <Group gap={6}>
            <Text fw={600} size="sm">{x.name}</Text>
            {house && <Badge variant="light">{house}</Badge>}
            {!x.enabled && <Badge variant="light" color="gray">{t('admin.doorbell.designs.off')}</Badge>}
          </Group>
          {remove.error && <Text size="sm" c="red">{errorText(t, remove.error)}</Text>}
          <Group gap="xs">
            {x.id > 0 ? (
              <>
                <Button size="xs" variant="light" leftSection={<IconPencil size={14} />} onClick={onEdit}>{t('admin.doorbell.designs.edit')}</Button>
                <ConfirmButton size="xs" variant="light" color="red" message={t('admin.doorbell.designs.removeConfirm', { name: x.name })} onConfirm={() => remove.mutate(x.id)}>
                  {t('admin.doorbell.designs.remove')}
                </ConfirmButton>
              </>
            ) : (
              <Button size="xs" variant="light" leftSection={<IconDownload size={14} />} onClick={() => saveTemplate(x)}>{t('admin.doorbell.designs.template')}</Button>
            )}
          </Group>
        </Stack>
      </Stack>
    </Card>
  )
}

const blank: SignTemplateInput = { id: 0, name: '', kind: 'entrance', houseId: 0, enabled: true, svg: '' }

/** The designs of printed signs: the community's own, made by hand or by an agent, and the shipped ones to start from. */
export function SignDesigns() {
  const { t, i18n } = useTranslation()
  const [params, setParams] = useSearchParams()
  const q = useSignTemplates(i18n.language)
  const [adding, setAdding] = useState(false)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  // ?design=<id> is the link an agent gives after saving one.
  const editing = q.data.items.find((x) => x.id > 0 && String(x.id) === params.get('design'))
  const edit = (id?: number) => setParams(id ? { tab: 'designs', design: String(id) } : { tab: 'designs' }, { replace: true })
  const close = () => { setAdding(false); edit() }
  const form = editing ?? (adding ? blank : null)
  return (
    <Stack>
      <Group justify="space-between" align="flex-start" gap="sm">
        <Text size="sm" c="dimmed" maw={640} style={{ flex: '1 1 260px' }}>
          {t('admin.doorbell.designs.intro')}{' '}
          <Anchor href={`${docsUrl}guide/sign-format.html`} target="_blank" rel="noopener" size="sm">{t('admin.doorbell.designs.format')}</Anchor>
        </Text>
        <Button leftSection={<IconPlus size={16} />} onClick={() => setAdding(true)} data-testid="design-add">{t('admin.doorbell.designs.add')}</Button>
      </Group>
      {(['entrance', 'flat'] as const).map((kind) => (
        <Stack key={kind} gap="sm">
          <Text fw={600}>{t(`admin.doorbell.designs.kinds.${kind}`)}</Text>
          <SimpleGrid cols={kind === 'entrance' ? { base: 1, xs: 2, lg: 4 } : { base: 2, sm: 3, lg: 5 }} spacing="sm">
            {q.data.items.filter((x) => x.kind === kind).map((x) => <DesignCard key={x.key} x={x} data={q.data} onEdit={() => edit(x.id)} />)}
          </SimpleGrid>
        </Stack>
      ))}
      <Modal opened={form !== null} onClose={close} title={t(editing ? 'admin.doorbell.designs.edit' : 'admin.doorbell.designs.add')} size="lg">
        {form && <DesignForm key={form.id} initial={form} data={q.data} onDone={close} />}
      </Modal>
    </Stack>
  )
}
