import { ActionIcon, Alert, Anchor, Badge, Breadcrumbs, Button, Card, Checkbox, FileInput, Group, Loader, Modal, NumberInput, Select, Stack, Switch, Table, Text,
  Textarea, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconForms, IconPencil, IconPlus, IconSettings, IconTrash } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { fieldTypes, useFields, useImportFields, useSaveField, type FieldDef, type FieldImportResult, type FieldOption, type FieldType,
  type FieldVisibility } from '../../../api/fields'
import type { LocalizedText } from '../../../api/types'
import { EmptyState } from '../../../components/EmptyState'
import { LocalizedTextInputs } from '../../../components/LocalizedTextInputs'
import { errorText, useApiErrors } from '../../../lib/errors'
import { cleanLocalized, useLocalized } from '../../../lib/localized'
import { ModuleGate } from '../ModuleOff'
import { PageHeader } from '../../../components/PageHeader'

const hasOptions = (t: FieldType) => t === 'single' || t === 'multiple'

/** Creates a field or changes one; the code and the record it belongs to are set once. */
function FieldModal({ field, onClose }: { field?: FieldDef; onClose(): void }) {
  const { t } = useTranslation()
  const save = useSaveField()
  const [code, setCode] = useState(field?.code ?? '')
  const [names, setNames] = useState<LocalizedText>(field?.names ?? {})
  const [hint, setHint] = useState<LocalizedText>(field?.hint ?? {})
  const [type, setType] = useState<FieldType>(field?.type ?? 'text')
  const [options, setOptions] = useState<FieldOption[]>(field?.options ?? [])
  const [required, setRequired] = useState(field?.rules.required ?? false)
  const [unique, setUnique] = useState(field?.rules.unique ?? false)
  const [pattern, setPattern] = useState(field?.rules.pattern ?? '')
  const [min, setMin] = useState<number | string>(field?.rules.min ?? '')
  const [max, setMax] = useState<number | string>(field?.rules.max ?? '')
  const [visibility, setVisibility] = useState<FieldVisibility>(field?.visibility ?? 'admins')
  const [searchable, setSearchable] = useState(field?.searchable ?? true)
  const [exported, setExported] = useState(field?.export ?? true)
  const [listColumn, setListColumn] = useState(field?.listColumn ?? false)
  const [sensitive, setSensitive] = useState(field?.sensitive ?? false)
  const { message, fields } = useApiErrors(save.error)
  const used = (field?.filled ?? 0) > 0
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const rules = {
      required, unique: unique && type !== 'yes_no' && type !== 'multiple',
      pattern: type === 'text' ? pattern.trim() : '',
      min: type === 'number' && min !== '' ? Number(min) : undefined,
      max: type === 'number' && max !== '' ? Number(max) : undefined,
    }
    save.mutate({
      ...(field ? { id: field.id } : { code: code.trim(), entity: 'ownership' as const }),
      names: cleanLocalized(names), hint: cleanLocalized(hint), type, rules, visibility: sensitive ? 'admins' : visibility, searchable: searchable && !sensitive, listColumn, sensitive, export: exported,
      options: hasOptions(type) ? options.map((o) => ({ id: o.id.trim(), names: cleanLocalized(o.names) })) : [],
    }, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onClose()
      },
    })
  }
  const setOption = (i: number, o: FieldOption) => setOptions(options.map((x, j) => (j === i ? o : x)))
  return (
    <Modal opened onClose={onClose} title={field ? t('admin.fields.edit') : t('admin.fields.add')} centered size="lg">
      <form onSubmit={submit} data-testid="field-modal">
        <Stack>
          <LocalizedTextInputs label={t('admin.fields.name')} value={names} onChange={setNames} error={fields.names} />
          <TextInput label={t('admin.fields.code')} description={t('admin.fields.codeHint')} required disabled={!!field} maxLength={40}
            value={code} onChange={(e) => setCode(e.currentTarget.value)} error={fields.code} />
          <Select label={t('admin.fields.type')} value={type} onChange={(v) => v && setType(v as FieldType)} allowDeselect={false}
            data={fieldTypes.map((v) => ({ value: v, label: t(`admin.fields.types.${v}`) }))}
            description={used ? t('admin.fields.typeLocked') : undefined} disabled={used} error={fields.type} />
          {hasOptions(type) && (
            <Stack gap="xs">
              <Text size="sm" fw={500}>{t('admin.fields.options')}</Text>
              {options.map((o, i) => (
                <Group key={i} gap="xs" align="flex-end" wrap="nowrap">
                  <TextInput label={t('admin.fields.optionId')} value={o.id} w={140} maxLength={40}
                    onChange={(e) => setOption(i, { ...o, id: e.currentTarget.value })} />
                  <div style={{ flex: 1 }}>
                    <LocalizedTextInputs label={t('admin.fields.optionName')} value={o.names} onChange={(n) => setOption(i, { ...o, names: n })} />
                  </div>
                  <ActionIcon variant="subtle" color="red" aria-label={t('common.delete')} onClick={() => setOptions(options.filter((_, j) => j !== i))}>
                    <IconTrash size={16} />
                  </ActionIcon>
                </Group>
              ))}
              {fields.options && <Text size="xs" c="red">{fields.options}</Text>}
              <Button variant="subtle" size="xs" leftSection={<IconPlus size={14} />} w="fit-content"
                onClick={() => setOptions([...options, { id: `option_${options.length + 1}`, names: {} }])}>{t('admin.fields.addOption')}</Button>
            </Stack>
          )}
          {type === 'text' && (
            <TextInput label={t('admin.fields.pattern')} description={t('admin.fields.patternHint')} value={pattern} maxLength={200}
              onChange={(e) => setPattern(e.currentTarget.value)} error={fields['rules.pattern']} ff="monospace" />
          )}
          {type === 'number' && (
            <Group grow>
              <NumberInput label={t('admin.fields.min')} value={min} onChange={setMin} decimalSeparator="." />
              <NumberInput label={t('admin.fields.max')} value={max} onChange={setMax} decimalSeparator="." error={fields['rules.max']} />
            </Group>
          )}
          <Checkbox label={t('admin.fields.required')} description={t('admin.fields.requiredHint')} checked={required}
            onChange={(e) => setRequired(e.currentTarget.checked)} />
          {type !== 'yes_no' && type !== 'multiple' && (
            <Checkbox label={t('admin.fields.unique')} description={t('admin.fields.uniqueHint')} checked={unique}
              onChange={(e) => setUnique(e.currentTarget.checked)} error={fields['rules.unique']} />
          )}
          <Checkbox label={t('admin.fields.listColumn')} description={t('admin.fields.listColumnHint')} checked={listColumn}
            onChange={(e) => setListColumn(e.currentTarget.checked)} data-testid="field-list-column" />
          <Checkbox label={t('admin.fields.sensitive')} description={t('admin.fields.sensitiveHint')} checked={sensitive}
            onChange={(e) => setSensitive(e.currentTarget.checked)} error={fields.sensitive} disabled={!!field && field.filled > 0}
            data-testid="field-sensitive" />
          <Checkbox label={t('admin.fields.searchable')} description={t('admin.fields.searchableHint')} checked={searchable && !sensitive}
            disabled={sensitive} onChange={(e) => setSearchable(e.currentTarget.checked)} />
          <Checkbox label={t('admin.fields.export')} description={t('admin.fields.exportHint')} checked={exported}
            onChange={(e) => setExported(e.currentTarget.checked)} />
          <Checkbox label={t('admin.fields.self')} description={t('admin.fields.selfHint')} checked={visibility === 'self' && !sensitive}
            disabled={sensitive} onChange={(e) => setVisibility(e.currentTarget.checked ? 'self' : 'admins')} />
          <LocalizedTextInputs label={t('admin.fields.hint')} value={hint} onChange={setHint} error={fields.hint} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={save.isPending}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}

/** What an import did or would do: counts, then the lines that change or fail. */
function ImportPreview({ res, names }: { res: FieldImportResult; names: Map<string, string> }) {
  const { t } = useTranslation()
  const name = (code: string) => names.get(code) ?? code
  const reason = (r: string) => t(`validation.${r}`, { defaultValue: '' }) || t('validation.invalid')
  const column = (k: string) => k === 'premise' ? t('admin.property.premise') : k === 'owner' ? t('admin.property.owner')
    : t(`admin.fields.importColumn.${k}`, { defaultValue: '' }) || name(k)
  return (
    <Stack gap="xs" data-testid="fields-import-preview">
      {res.fields.length > 0 && <Text size="sm">{t('admin.fields.importColumns', { list: res.fields.map(name).join(', ') })}</Text>}
      {res.ignored.length > 0 && <Text size="xs" c="dimmed">{t('admin.fields.importIgnored', { list: res.ignored.join(', ') })}</Text>}
      <Group gap="xs">
        {res.created > 0 && (
          <Badge color="green" variant="light" tt="none" data-testid="import-created">
            {t('admin.fields.importCreated', { count: res.created })}{res.newOwners > 0 ? ` · ${t('admin.fields.importNewOwners', { count: res.newOwners })}` : ''}
          </Badge>
        )}
        <Badge color="blue" variant="light" tt="none">{t('admin.fields.importUpdated', { count: res.updated })}</Badge>
        <Badge color="gray" variant="light" tt="none">{t('admin.fields.importSame', { count: res.same })}</Badge>
        {res.errors > 0 && <Badge color="red" variant="light" tt="none">{t('admin.fields.importErrors', { count: res.errors })}</Badge>}
      </Group>
      {res.created > 0 && <Text size="xs" c="dimmed">{t('admin.fields.importCreatedHint')}</Text>}
      {res.lines.length > 0 && (
        <Table.ScrollContainer minWidth={480} mah={320}>
          <Table striped withTableBorder fz="xs">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('admin.fields.line')}</Table.Th>
                <Table.Th>{t('admin.property.premise')}</Table.Th>
                <Table.Th>{t('admin.property.owner')}</Table.Th>
                <Table.Th>{t('admin.fields.changes')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {res.lines.map((l) => (
                <Table.Tr key={l.line}>
                  <Table.Td>{l.line}</Table.Td>
                  <Table.Td>{l.premise}</Table.Td>
                  <Table.Td>{l.owner}</Table.Td>
                  <Table.Td>
                    {l.outcome === 'create' && (
                      <Text size="xs" c="green" fw={500}>{t('admin.fields.newRecord', { share: l.share })}{l.newOwner ? ` · ${t('admin.fields.newOwner')}` : ''}</Text>
                    )}
                    {l.outcome === 'error'
                      ? <Text size="xs" c="red">{Object.entries(l.errors).map(([k, r]) => `${column(k)}: ${t(`admin.fields.importWhy.${r}`, { defaultValue: '' }) || reason(r)}`).join('; ')}</Text>
                      : l.changes.map((c) => <div key={c.code}>{`${name(c.code)}: ${c.before || '—'} → ${c.after || '—'}`}</div>)}
                    {l.taxId && l.outcome !== 'error' && <Text size="xs" c="green">{t('admin.fields.taxIdSet')}</Text>}
                    {l.warning === 'shares_over' && <Text size="xs" c="orange">⚠ {t('admin.fields.sharesOver')}</Text>}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  )
}

/** Fills values from a CSV file or cells pasted from a spreadsheet: a preview first, then the valid lines are written. */
export function ImportModal({ names, onClose }: { names: Map<string, string>; onClose(): void }) {
  const { t } = useTranslation()
  const run = useImportFields()
  const [file, setFile] = useState<File | null>(null)
  const [pasted, setPasted] = useState('')
  const [preview, setPreview] = useState<FieldImportResult | null>(null)
  const source = () => file ?? new File([pasted], 'pasted.csv', { type: 'text/csv' })
  const check = () => run.mutate({ file: source(), dryRun: true }, { onSuccess: setPreview })
  const apply = () => run.mutate({ file: source(), dryRun: false }, {
    onSuccess: (res) => {
      notifications.show({ message: t('admin.fields.imported', { created: res.created, updated: res.updated }), color: 'green' })
      onClose()
    },
  })
  const reset = () => {
    setPreview(null)
    run.reset()
  }
  const err = run.error ? (t(`admin.fields.fileError.${run.error.fields.file ?? ''}`, { defaultValue: '' }) || errorText(t, run.error)) : null
  return (
    <Modal opened onClose={onClose} title={t('admin.fields.import')} centered size="xl">
      <Stack data-testid="fields-import">
        <Text size="sm">{t('admin.fields.importHint')}</Text>
        <FileInput label={t('admin.fields.importFile')} accept=".csv,text/csv,text/plain" clearable value={file}
          onChange={(f) => { setFile(f); reset() }} />
        {!file && (
          <Textarea label={t('admin.fields.importPaste')} autosize minRows={4} maxRows={12} value={pasted} ff="monospace"
            onChange={(e) => { setPasted(e.currentTarget.value); reset() }} placeholder={t('admin.fields.importPastePlaceholder')} />
        )}
        {err && <Alert color="red">{err}</Alert>}
        {preview && <ImportPreview res={preview} names={names} />}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          {preview && preview.created + preview.updated > 0
            ? <Button onClick={apply} loading={run.isPending}>{t('admin.fields.importApply', { count: preview.created + preview.updated })}</Button>
            : <Button onClick={check} loading={run.isPending} disabled={!file && !pasted.trim()}>{t('admin.fields.importCheck')}</Button>}
        </Group>
      </Stack>
    </Modal>
  )
}

function Fields() {
  const { t } = useTranslation()
  const label = useLocalized()
  const [archived, setArchived] = useState(false)
  const list = useFields(archived)
  const save = useSaveField()
  const [editing, setEditing] = useState<FieldDef | 'new' | null>(null)
  const items = list.data?.items ?? []
  const archive = (d: FieldDef, on: boolean) => save.mutate({ id: d.id, archived: on }, {
    onError: (e) => notifications.show({ message: errorText(t, e), color: 'red' }),
  })
  return (
    <Stack>
      <Breadcrumbs>
        <Anchor component={Link} to="/admin/property">{t('admin.property.title')}</Anchor>
        <Text>{t('admin.property.settings')}</Text>
      </Breadcrumbs>
      <PageHeader icon={IconSettings} title={t('admin.property.settingsTitle')} />
      <Title order={2} size="h4">{t('admin.property.fieldsHeading')}</Title>
      <Text size="sm" c="dimmed" maw={720}>{t('admin.fields.description')}</Text>
      <Group gap="xs">
        <Button leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} data-testid="add-field">{t('admin.fields.add')}</Button>
        <Switch label={t('admin.fields.showArchived')} checked={archived} onChange={(e) => setArchived(e.currentTarget.checked)} ml="auto" />
      </Group>
      {list.isPending ? <Loader /> : list.isError ? <Alert color="red">{errorText(t, list.error)}</Alert> : items.length === 0 ? (
        <EmptyState icon={IconForms} title={t('admin.fields.empty')} />
      ) : (
        <Stack gap="xs" data-testid="fields-list">
          {items.map((d) => (
            <Card key={d.id} withBorder p="sm" opacity={d.archived ? 0.6 : 1}>
              <Group justify="space-between" gap="xs" wrap="nowrap">
                <Stack gap={2} miw={0}>
                  <Group gap={6}>
                    <Text fw={500}>{label(d.names)}</Text>
                    <Badge variant="light" color="gray" size="sm">{t(`admin.fields.types.${d.type}`)}</Badge>
                    {d.rules.required && <Badge variant="light" size="sm">{t('admin.fields.required')}</Badge>}
                    {d.rules.unique && <Badge variant="light" size="sm">{t('admin.fields.unique')}</Badge>}
                    {d.archived && <Badge variant="light" color="yellow" size="sm">{t('admin.fields.archived')}</Badge>}
                  </Group>
                  <Text size="xs" c="dimmed" ff="monospace">{d.code}</Text>
                  <Text size="xs" c="dimmed">{t('admin.fields.filled', { count: d.filled })}</Text>
                </Stack>
                <Group gap={4} wrap="nowrap">
                  <ActionIcon variant="subtle" color="gray" aria-label={t('admin.fields.edit')} onClick={() => setEditing(d)}><IconPencil size={16} /></ActionIcon>
                  <Button size="xs" variant="subtle" color="gray" onClick={() => archive(d, !d.archived)}>
                    {d.archived ? t('admin.fields.restore') : t('admin.fields.archive')}
                  </Button>
                </Group>
              </Group>
            </Card>
          ))}
        </Stack>
      )}
      {editing && <FieldModal field={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
    </Stack>
  )
}

/** The additional fields of ownership records (admins): define them and fill them from a file. */
export function FieldsPage() {
  return (
    <ModuleGate code="property">
      <Fields />
    </ModuleGate>
  )
}
