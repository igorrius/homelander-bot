import {
  Accordion,
  Alert,
  Anchor,
  Badge,
  Button,
  Card,
  Checkbox,
  CloseButton,
  Group,
  Loader,
  MultiSelect,
  NumberInput,
  Radio,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Textarea,
  TextInput,
  Title,
} from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconShieldLock } from '@tabler/icons-react'
import { useState, type ChangeEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import {
  useDiscardPrivacy,
  useFillPrivacy,
  usePrivacyAdmin,
  usePublishPrivacy,
  useSavePrivacyDraft,
  useSavePrivacyText,
  type Controller,
  type ControllerKind,
  type Processor,
  type PrivacyAdmin,
  type PrivacyRule,
  type PrivacyRules,
  type PrivacyText,
  type Ruleset,
} from '../../api/privacy'
import { ConfirmButton } from '../../components/ConfirmButton'
import { PageHeader } from '../../components/PageHeader'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { languageTag } from '../../lib/languages'

const bases = ['consent', 'contract', 'legal_obligation', 'legitimate_interest', 'none']
const asks = ['registration', 'first_use', 'notice_only']
const forms = ['checkbox', 'bot_button', 'paper']
const reconsents = ['material', 'any']
const withdraws = ['delete', 'anonymize', 'keep_for_obligation']

const options = (t: TFunction, group: string, values: string[]) => values.map((v) => ({ value: v, label: t(`admin.privacy.${group}.${v}`) }))

function saved(t: TFunction) {
  notifications.show({ message: t('common.saved'), color: 'green' })
}

/** The status of the rules in force. */
function Status({ data }: { data: PrivacyAdmin }) {
  const { t, i18n } = useTranslation()
  const pack = data.packs.find((p) => p.code === data.ruleset.sourcePack)
  if (!data.configured) {
    return (
      <Alert color="yellow" title={t('admin.privacy.notConfigured')}>
        {t('admin.privacy.notConfiguredHint', { pack: pack?.name ?? data.ruleset.sourcePack })}
      </Alert>
    )
  }
  return (
    <Alert color="teal" title={t('admin.privacy.inForce', { version: data.ruleset.version })}>
      {t('admin.privacy.inForceHint', {
        at: data.ruleset.publishedAt ? formatDateTime(data.ruleset.publishedAt, i18n.language) : '',
        by: data.ruleset.publishedBy?.name ?? '',
      })}{' '}
      <Anchor href={data.policyUrl} target="_blank" size="sm">
        {t('admin.privacy.openPolicy')}
      </Anchor>
    </Alert>
  )
}

/** Where backups leave the server: the admin says in the rules whether that country needs consent. */
function Offsite({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  return (
    <Text size="sm" c="dimmed" data-testid="privacy-offsite">
      {data.offsite
        ? t('admin.privacy.offsite', { host: data.offsite.host, region: data.offsite.region || t('admin.privacy.offsiteNoRegion') })
        : t('admin.privacy.offsiteNone')}
    </Text>
  )
}

/** Fills a draft from a country pack. */
function Fill({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  const fill = useFillPrivacy()
  const [code, setCode] = useState<string>(data.draft?.sourcePack || data.ruleset.sourcePack || data.defaultPack)
  const pack = data.packs.find((p) => p.code === code)
  const run = () => fill.mutate(code, { onSuccess: () => saved(t) })
  const label = t('admin.privacy.fillFor', { pack: pack?.name ?? code })
  return (
    <Card withBorder>
      <Stack>
        <Title order={3} size="h4">{t('admin.privacy.packTitle')}</Title>
        <Text size="sm" c="dimmed">{t('admin.privacy.packHint')}</Text>
        <Group align="flex-end">
          <Select label={t('admin.privacy.pack')} data={data.packs.map((p) => ({ value: p.code, label: p.name }))} value={code}
            onChange={(v) => v && setCode(v)} allowDeselect={false} w={280} />
          {data.draft ? (
            <ConfirmButton loading={fill.isPending} message={t('admin.privacy.fillConfirm')} onConfirm={run}>
              {label}
            </ConfirmButton>
          ) : (
            <Button loading={fill.isPending} onClick={run}>
              {label}
            </Button>
          )}
        </Group>
        {pack && (pack.law?.length || pack.authority) ? (
          <Stack gap={4}>
            {pack.reviewedAt && <Text size="xs" c="dimmed">{t('admin.privacy.reviewedAt', { date: pack.reviewedAt })}</Text>}
            {(pack.law ?? []).map((l) => (
              <Anchor key={l.url} href={l.url} target="_blank" rel="noopener noreferrer" size="sm">{l.title}</Anchor>
            ))}
            {pack.authority && (
              <Text size="sm">
                {t('admin.privacy.authority')}{' '}
                <Anchor href={pack.authority.url} target="_blank" rel="noopener noreferrer">{pack.authority.title}</Anchor>
              </Text>
            )}
          </Stack>
        ) : null}
        {fill.error && <Alert color="red">{errorText(t, fill.error)}</Alert>}
        <Text size="xs" c="dimmed">{t('admin.privacy.notLegalAdvice')}</Text>
      </Stack>
    </Card>
  )
}

/** One category's rule as a table row. */
function RuleRow({ category, rule, disabled, onChange }: { category: string; rule: PrivacyRule; disabled: boolean; onChange(r: PrivacyRule): void }) {
  const { t } = useTranslation()
  const consent = rule.basis === 'consent'
  const set = (p: Partial<PrivacyRule>) => onChange({ ...rule, ...p })
  const label = t(`admin.privacy.category.${category}`)
  return (
    <Table.Tr>
      <Table.Td>
        <Text size="sm" fw={500}>{label}</Text>
      </Table.Td>
      <Table.Td>
        <Select size="xs" aria-label={`${label}: ${t('admin.privacy.col.basis')}`} data={options(t, 'basis', bases)} value={rule.basis}
          onChange={(v) => v && set({ basis: v })} allowDeselect={false} disabled={disabled} w={170} />
      </Table.Td>
      <Table.Td>
        <Select size="xs" aria-label={`${label}: ${t('admin.privacy.col.ask')}`} data={options(t, 'ask', asks)} value={rule.ask || 'first_use'}
          onChange={(v) => v && set({ ask: v })} allowDeselect={false} disabled={disabled || !consent} w={170} />
      </Table.Td>
      <Table.Td>
        <MultiSelect size="xs" aria-label={`${label}: ${t('admin.privacy.col.form')}`} data={options(t, 'form', forms)} value={rule.form ?? []}
          onChange={(v) => set({ form: v })} disabled={disabled || !consent} w={200} />
      </Table.Td>
      <Table.Td>
        <NumberInput size="xs" aria-label={`${label}: ${t('admin.privacy.col.minAge')}`} value={rule.minAge ?? 0} min={0} max={21}
          onChange={(v) => set({ minAge: typeof v === 'number' ? v : 0 })} disabled={disabled || !consent} w={70} />
      </Table.Td>
      <Table.Td>
        <Select size="xs" aria-label={`${label}: ${t('admin.privacy.col.reconsent')}`} data={options(t, 'reconsent', reconsents)}
          value={rule.reconsent || 'material'} onChange={(v) => v && set({ reconsent: v })} allowDeselect={false} disabled={disabled || !consent} w={150} />
      </Table.Td>
      <Table.Td>
        <Select size="xs" aria-label={`${label}: ${t('admin.privacy.col.onWithdraw')}`} data={options(t, 'withdraw', withdraws)}
          value={rule.onWithdraw || 'delete'} onChange={(v) => v && set({ onWithdraw: v })} allowDeselect={false} disabled={disabled || !consent} w={170} />
      </Table.Td>
      <Table.Td>
        <TextInput size="xs" aria-label={`${label}: ${t('admin.privacy.col.retention')}`} placeholder="P30D" value={rule.retention ?? ''}
          onChange={(e) => set({ retention: e.currentTarget.value.trim() })} disabled={disabled} w={80} />
      </Table.Td>
    </Table.Tr>
  )
}

/** Who processes the data on the controller's behalf: hosting, backup storage, AI assistants. */
function Processors({ value, disabled, onChange }: { value: Processor[]; disabled: boolean; onChange: (v: Processor[]) => void }) {
  const { t } = useTranslation()
  const set = (i: number, k: keyof Processor) => (e: ChangeEvent<HTMLInputElement>) =>
    onChange(value.map((p, j) => (j === i ? { ...p, [k]: e.currentTarget.value } : p)))
  return (
    <Stack gap="xs">
      <Text size="sm" fw={500}>{t('admin.privacy.processors.title')}</Text>
      <Text size="sm" c="dimmed">{t('admin.privacy.processors.hint')}</Text>
      {value.map((p, i) => (
        <Group key={i} align="flex-end" wrap="nowrap">
          <TextInput label={t('admin.privacy.processors.name')} value={p.name} onChange={set(i, 'name')} disabled={disabled} flex={1} />
          <TextInput label={t('admin.privacy.processors.purpose')} value={p.purpose ?? ''} onChange={set(i, 'purpose')} disabled={disabled} flex={2} />
          <TextInput label={t('admin.privacy.processors.country')} value={p.country ?? ''} onChange={set(i, 'country')} disabled={disabled} w={140} />
          <CloseButton aria-label={t('admin.privacy.processors.remove')} disabled={disabled} mb={6}
            onClick={() => onChange(value.filter((_, j) => j !== i))} />
        </Group>
      ))}
      {!disabled && (
        <Group>
          <Button variant="subtle" size="compact-sm" onClick={() => onChange([...value, { name: '' }])}>
            {t('admin.privacy.processors.add')}
          </Button>
        </Group>
      )}
    </Stack>
  )
}

/** The draft's controller and rules, or the rules in force read-only. */
function RulesEditor({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  const save = useSavePrivacyDraft()
  const base: Ruleset = data.draft ?? data.ruleset
  const [controller, setController] = useState<Controller>(base.controller)
  const [rules, setRules] = useState<PrivacyRules>(base.rules)
  const { message, fields } = useApiErrors(save.error)
  const disabled = !data.draft
  const person = controller.kind === 'person'
  const setC = (k: 'name' | 'code' | 'address' | 'contact' | 'responsible') => (e: ChangeEvent<HTMLInputElement>) => setController({ ...controller, [k]: e.currentTarget.value })
  return (
    <Card withBorder>
      <Stack>
        <Group justify="space-between">
          <Title order={3} size="h4">{t('admin.privacy.rulesTitle')}</Title>
          {!data.draft && (
            <Button variant="light" loading={save.isPending} onClick={() => save.mutate({ controller, rules })}>
              {t('admin.privacy.edit')}
            </Button>
          )}
        </Group>
        <Text size="sm" c="dimmed">{t('admin.privacy.controllerHint')}</Text>
        <Radio.Group label={t('admin.privacy.controller.kind')} description={t('admin.privacy.controller.kindHint')}
          value={controller.kind ?? ''} onChange={(v) => setController({ ...controller, kind: v as ControllerKind })} error={fields.kind && t('admin.privacy.controller.kindRequired')}>
          <Stack gap="xs" mt="xs">
            {(['organization', 'person'] as const).map((k) => (
              <Radio key={k} value={k} label={t(`admin.privacy.controller.kinds.${k}`)} description={t(`admin.privacy.controller.kinds.${k}Hint`)} disabled={disabled} />
            ))}
          </Stack>
        </Radio.Group>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput label={t(person ? 'admin.privacy.controller.personName' : 'admin.privacy.controller.name')}
            description={t(person ? 'admin.privacy.controller.personNameHint' : 'admin.privacy.controller.nameHint')} value={controller.name}
            onChange={setC('name')} disabled={disabled} error={fields.name && t('admin.privacy.controller.nameRequired')} />
          <TextInput label={t('admin.privacy.controller.contact')} description={t('admin.privacy.controller.contactHint')} value={controller.contact}
            onChange={setC('contact')} disabled={disabled} error={fields.contact} />
          {!person && <TextInput label={t('admin.privacy.controller.code')} value={controller.code ?? ''} onChange={setC('code')} disabled={disabled} />}
          <TextInput label={t('admin.privacy.controller.responsible')} value={controller.responsible ?? ''} onChange={setC('responsible')} disabled={disabled} />
          <TextInput label={t('admin.privacy.controller.address')} value={controller.address ?? ''} onChange={setC('address')} disabled={disabled} />
        </SimpleGrid>
        <Processors value={controller.processors ?? []} disabled={disabled}
          onChange={(processors) => setController({ ...controller, processors })} />
        <Text size="sm" c="dimmed">{t('admin.privacy.rulesHint')}</Text>
        <Table.ScrollContainer minWidth={1100}>
          <Table aria-label={t('admin.privacy.rulesTitle')}>
            <Table.Thead>
              <Table.Tr>
                {['category', 'basis', 'ask', 'form', 'minAge', 'reconsent', 'onWithdraw', 'retention'].map((c) => (
                  <Table.Th key={c}>{t(`admin.privacy.col.${c}`)}</Table.Th>
                ))}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {data.categories.map((c) => (
                <RuleRow key={c} category={c} rule={rules.categories[c] ?? { basis: 'consent' }} disabled={disabled}
                  onChange={(r) => setRules({ ...rules, categories: { ...rules.categories, [c]: r } })} />
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {fields.rules && <Alert color="red">{t('admin.privacy.rulesInvalid')}</Alert>}
        {message && <Alert color="red">{message}</Alert>}
        {data.draft && (
          <Group justify="flex-end">
            <Button loading={save.isPending} onClick={() => save.mutate({ controller, rules }, { onSuccess: () => saved(t) })}>
              {t('admin.privacy.saveDraft')}
            </Button>
          </Group>
        )}
        <Purposes data={data} />
      </Stack>
    </Card>
  )
}

/** What each declared purpose gets under the draft's (or the rules in force). */
function Purposes({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  return (
    <Stack gap="xs">
      <Title order={4} size="h5">{t('admin.privacy.purposesTitle')}</Title>
      <Table.ScrollContainer minWidth={520}>
        <Table aria-label={t('admin.privacy.purposesTitle')}>
          <Table.Tbody>
            {data.purposes.map((p) => {
              const r = p.draftRule ?? p.rule
              const asked = r.basis === 'consent' && r.ask !== 'notice_only'
              return (
                <Table.Tr key={p.code}>
                  <Table.Td>
                    <Text size="sm">{p.title}</Text>
                    <Text size="xs" c="dimmed">{p.code}</Text>
                  </Table.Td>
                  <Table.Td>{t(`admin.privacy.category.${p.category}`)}</Table.Td>
                  <Table.Td>
                    <Badge variant="light" color={asked ? 'blue' : 'gray'}>
                      {asked ? t(`admin.privacy.ask.${r.ask ?? 'first_use'}`) : t('admin.privacy.notAsked')}
                    </Badge>
                  </Table.Td>
                </Table.Tr>
              )
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  )
}

function textTitle(t: TFunction, x: PrivacyText, data: PrivacyAdmin): string {
  const title = data.purposes.find((p) => p.code === x.purpose)?.title ?? x.purpose
  return t(`admin.privacy.kind.${x.kind}`, { purpose: title })
}

/** One text: the draft's editable body, or the version in force. */
function TextItem({ x, data }: { x: PrivacyText; data: PrivacyAdmin }) {
  const { t } = useTranslation()
  const save = useSavePrivacyText()
  const doc = x.draft ?? x.current
  const [body, setBody] = useState(doc?.body ?? '')
  const changed = !!x.draft && x.draft.body !== x.current?.body
  const missing = !!x.draft && x.draft.body.trim() === ''
  const key = `${x.kind}|${x.purpose}|${x.locale}`
  const submit = (b: string) =>
    save.mutate({ kind: x.kind, purpose: x.purpose, locale: x.locale, body: b }, { onSuccess: () => saved(t) })
  return (
    <Accordion.Item value={key}>
      <Accordion.Control>
        <Group gap="xs">
          <Text size="sm">{textTitle(t, x, data)}</Text>
          {new Set(data.texts.map((d) => d.locale)).size > 1 && <Badge size="xs" variant="outline">{languageTag(x.locale)}</Badge>}
          {missing && <Badge size="xs" color="red">{t('admin.privacy.missing')}</Badge>}
          {changed && !missing && <Badge size="xs" color="orange">{t('admin.privacy.changed')}</Badge>}
          {doc?.edited && <Badge size="xs" color="grape" variant="light">{t('admin.privacy.edited')}</Badge>}
          {!x.draft && x.current && <Text size="xs" c="dimmed">{t('admin.privacy.version', { version: x.current.version })}</Text>}
        </Group>
      </Accordion.Control>
      <Accordion.Panel>
        <Stack gap="xs">
          <Textarea aria-label={textTitle(t, x, data)} autosize minRows={6} maxRows={24} value={body} onChange={(e) => setBody(e.currentTarget.value)}
            readOnly={!x.draft} styles={{ input: { fontFamily: 'var(--mantine-font-family-monospace)', fontSize: 13 } }} />
          {x.draft && (
            <Group justify="flex-end">
              {doc?.edited && (
                <Button variant="subtle" size="xs" loading={save.isPending} onClick={() => {
                  submit('')
                }}>
                  {t('admin.privacy.resetText')}
                </Button>
              )}
              <Button size="xs" loading={save.isPending} disabled={body === x.draft.body} onClick={() => submit(body)}>
                {t('common.save')}
              </Button>
            </Group>
          )}
          {save.error && <Alert color="red">{errorText(t, save.error)}</Alert>}
        </Stack>
      </Accordion.Panel>
    </Accordion.Item>
  )
}

function Texts({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  return (
    <Card withBorder>
      <Stack>
        <Title order={3} size="h4">{t('admin.privacy.textsTitle')}</Title>
        <Text size="sm" c="dimmed">{t('admin.privacy.textsHint')}</Text>
        <Accordion variant="separated">
          {data.texts.map((x) => (
            // key: the editor starts over when the text it shows changes.
            <TextItem key={`${x.kind}|${x.purpose}|${x.locale}|${x.draft?.id ?? 0}|${x.draft?.body ?? x.current?.body ?? ''}`} x={x} data={data} />
          ))}
        </Accordion>
      </Stack>
    </Card>
  )
}

function Publish({ data }: { data: PrivacyAdmin }) {
  const { t } = useTranslation()
  const publish = usePublishPrivacy()
  const discard = useDiscardPrivacy()
  const [material, setMaterial] = useState(false)
  const { message, fields } = useApiErrors(publish.error)
  if (!data.draft) return null
  return (
    <Card withBorder>
      <Stack>
        <Title order={3} size="h4">{t('admin.privacy.publishTitle')}</Title>
        <Checkbox label={t('admin.privacy.material')} description={t('admin.privacy.materialHint')} checked={material}
          onChange={(e) => setMaterial(e.currentTarget.checked)} />
        {(fields.kind || fields.name) && <Alert color="red">{t('admin.privacy.needController')}</Alert>}
        {fields.contact && <Alert color="red">{t('admin.privacy.needContact')}</Alert>}
        {fields.texts && <Alert color="red">{t('admin.privacy.needTexts')}</Alert>}
        {message && <Alert color="red">{message}</Alert>}
        {discard.error && <Alert color="red">{errorText(t, discard.error)}</Alert>}
        <Group justify="flex-end">
          <ConfirmButton variant="default" loading={discard.isPending} message={t('admin.privacy.discardConfirm')} onConfirm={() => discard.mutate()}>
            {t('admin.privacy.discard')}
          </ConfirmButton>
          <ConfirmButton loading={publish.isPending} message={t('admin.privacy.publishConfirm')}
            onConfirm={() => publish.mutate(material, { onSuccess: () => saved(t) })}>
            {t('admin.privacy.publish')}
          </ConfirmButton>
        </Group>
      </Stack>
    </Card>
  )
}

export function PrivacyPage() {
  const { t, i18n } = useTranslation()
  const q = usePrivacyAdmin(i18n.language)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const data = q.data
  // key: the forms start over from a new draft (or none).
  const formKey = `${data.draft?.createdAt ?? 'none'}|${data.draft?.sourcePack ?? ''}|${data.ruleset.version}`
  return (
    <Stack>
      <PageHeader icon={IconShieldLock} title={t('admin.privacy.title')} description={t('admin.privacy.description')} />
      <Status data={data} />
      <Offsite data={data} />
      {data.draft && <Alert color="blue">{t('admin.privacy.draftOpen')}</Alert>}
      <Fill key={`fill|${formKey}`} data={data} />
      <RulesEditor key={`rules|${formKey}`} data={data} />
      <Texts data={data} />
      <Publish key={`publish|${formKey}`} data={data} />
    </Stack>
  )
}
