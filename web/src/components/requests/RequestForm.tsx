import { Alert, Badge, Button, Card, Group, SegmentedControl, Select, SimpleGrid, Stack, Text, TextInput, Textarea, UnstyledButton } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useFileRequest, useFollow, useMyRequests, usePremisePeople, type RequestItem, type NewRequestInput, type PremisePerson, type RequestCatalog, type RequestFile, type RequestPlace, type RequestScope } from '../../api/requests'
import { searchAdminPremises } from '../../api/stock'
import { errorText, fieldErrors } from '../../lib/errors'
import { PremisePicker } from '../PremisePicker'
import { CategoryIcon, FilePicker } from './parts'
import { placeText } from '../../lib/requests'
import { PageLink } from '../PageLink'
import { IconBell, IconCheck } from '@tabler/icons-react'

const masked = (p: PremisePerson) => p.phone.includes('•')
const personLabel = (p: PremisePerson) => [p.name, p.status, p.phone].filter(Boolean).join(' · ')

const placeKey = (p: RequestPlace) => `${p.scope}:${p.premiseId ?? p.entranceId ?? p.houseId ?? 0}`

/** "Me too" on a neighbour's open request: the person follows it and gets its news. */
function SameRow({ r }: { r: RequestItem }) {
  const { t } = useTranslation()
  const follow = useFollow(r.id)
  return (
    <Group justify="space-between" wrap="nowrap" gap="xs">
      <Group gap={6} wrap="nowrap" style={{ minWidth: 0 }}>
        <Text size="sm" c="dimmed">№{r.number}</Text>
        <PageLink to={`/my/requests/${r.id}`} size="sm" truncate>{r.title}</PageLink>
      </Group>
      {r.own ? <Badge variant="default">{t('requests.same.own')}</Badge>
        : follow.isSuccess ? <Badge color="teal" variant="light" leftSection={<IconCheck size={12} />}>{t('requests.same.following')}</Badge>
          : <Button size="xs" variant="light" leftSection={<IconBell size={14} />} loading={follow.isPending} onClick={() => follow.mutate(true)}
            data-testid={`same-${r.id}`}>{t('requests.same.follow')}</Button>}
    </Group>
  )
}

/** Open requests about a shared place (entrance, house, community), shown before a resident files the same again. */
function SameProblem({ place }: { place: RequestPlace }) {
  const { t } = useTranslation()
  const list = useMyRequests({ open: true, limit: 200 })
  const same = (list.data?.items ?? []).filter((r) => r.place.scope === place.scope && !r.duplicateOf
    && (r.place.entranceId ?? 0) === (place.entranceId ?? 0) && (r.place.houseId ?? 0) === (place.houseId ?? 0))
  if (same.length === 0) return null
  return (
    <Card withBorder bg="var(--mantine-color-blue-light)" data-testid="same-problem">
      <Stack gap={6}>
        <Text size="sm" fw={600}>{t('requests.same.title')}</Text>
        <Text size="xs" c="dimmed">{t('requests.same.hint')}</Text>
        {same.slice(0, 5).map((r) => <SameRow key={r.id} r={r} />)}
      </Stack>
    </Card>
  )
}

/**
 * A new request. A resident picks a category open to residents and one of their own places; staff filing for
 * others (the dispatcher's intake) also pick the urgency, any place and the caller.
 */
export function RequestForm({ catalog, staff, onDone, onCancel }: {
  catalog: RequestCatalog
  staff: boolean
  onDone(r: { id: number; number: number }): void
  onCancel?(): void
}) {
  const { t } = useTranslation()
  const file = useFileRequest(staff)
  const cats = catalog.categories.filter((c) => !c.archived)
  const [categoryId, setCategoryId] = useState<number | null>(cats.length === 1 ? cats[0].id : null)
  const category = cats.find((c) => c.id === categoryId)
  const [urgencyId, setUrgencyId] = useState<string | null>(null)
  const [scope, setScope] = useState<RequestScope>('premise')
  const [premiseId, setPremiseId] = useState<number | null>(null)
  const ownPlaces = catalog.places
  const [place, setPlace] = useState<string | null>(ownPlaces.length === 1 || !staff ? (ownPlaces[0] ? placeKey(ownPlaces[0]) : null) : null)
  const [title, setTitle] = useState('')
  const [text, setText] = useState('')
  const [files, setFiles] = useState<RequestFile[]>([])
  const [callerName, setCallerName] = useState('')
  const [callerPhone, setCallerPhone] = useState('')
  // Intake for a flat: its residents are offered; picking one files for them and fills their name and phone (still
  // editable: a relative may call, or from another number). "other" is a caller who is not in the system.
  const people = usePremisePeople(staff && scope === 'premise' ? premiseId : null)
  const [who, setWho] = useState<string | null>(null)
  const person = people.data?.find((p) => String(p.id) === who)
  const pickWho = (value: string | null) => {
    setWho(value)
    const p = people.data?.find((x) => String(x.id) === value)
    setCallerName(p?.name ?? '')
    setCallerPhone(p && !masked(p) ? p.phone : '')
  }
  const fields = fieldErrors(t, file.error)

  const submit = () => {
    if (!categoryId) return
    const v: NewRequestInput = { categoryId, title: title.trim(), text: text.trim(), fileIds: files.map((f) => f.id), scope }
    if (staff) {
      if (urgencyId) v.urgencyId = Number(urgencyId)
      if (callerName.trim()) v.callerName = callerName.trim()
      if (callerPhone.trim()) v.callerPhone = callerPhone.trim()
      if (person && scope === 'premise') v.onBehalfUserId = person.id
    }
    if (staff && scope === 'premise') {
      v.premiseId = premiseId ?? 0
    } else {
      const p = ownPlaces.find((x) => placeKey(x) === place)
      if (p) {
        v.scope = p.scope
        v.premiseId = p.premiseId
        v.entranceId = p.entranceId
        v.houseId = p.houseId
      }
    }
    file.mutate(v, { onSuccess: onDone })
  }

  // The places on offer: a resident's own; staff choose the kind first, then the place (a premise is searched).
  const placeOptions = (staff ? ownPlaces.filter((p) => p.scope === scope) : ownPlaces).map((p) => ({ value: placeKey(p), label: placeText(t, p) }))
  const chosen = ownPlaces.find((x) => placeKey(x) === place)
  const ready = categoryId !== null && title.trim() !== '' && (staff && scope === 'premise' ? premiseId !== null : place !== null)

  return (
    <Stack>
      <Stack gap={6}>
        <Text size="sm" fw={500}>{t('requests.form.category')}</Text>
        <SimpleGrid cols={{ base: 2, sm: 3 }} spacing="xs">
          {cats.map((c) => (
            <UnstyledButton key={c.id} onClick={() => setCategoryId(c.id)} data-testid={`category-${c.id}`}
              style={{
                border: `1px solid ${c.id === categoryId ? 'var(--mantine-primary-color-filled)' : 'var(--mantine-color-default-border)'}`,
                background: c.id === categoryId ? 'var(--mantine-primary-color-light)' : undefined, borderRadius: 8, padding: '10px 12px',
              }}>
              <Group gap={8} wrap="nowrap"><CategoryIcon icon={c.icon} size={20} /><Text size="sm" fw={500}>{c.name}</Text></Group>
            </UnstyledButton>
          ))}
        </SimpleGrid>
        {fields.categoryId && <Text size="sm" c="red">{fields.categoryId}</Text>}
      </Stack>
      {staff && (
        <Select label={t('requests.form.urgency')} placeholder={t('requests.form.urgencyDefault')} clearable value={urgencyId} onChange={setUrgencyId}
          data={catalog.urgencies.filter((u) => !u.archived).map((u) => ({ value: String(u.id), label: u.name }))} error={fields.urgencyId} />
      )}
      {staff ? (
        <Stack gap={6}>
          <Text size="sm" fw={500}>{t('requests.form.place')}</Text>
          <SegmentedControl value={scope} onChange={(s) => { setScope(s as RequestScope); setPlace(null) }} data={(['premise', 'entrance', 'house', 'community'] as const).map((s) => ({ value: s, label: t(`requests.scope.${s}`) }))} />
          {scope === 'premise' ? (
            <PremisePicker label={t('requests.form.premise')} placeholder={t('register.apartmentPlaceholder')} value={premiseId}
              onChange={(id) => { setPremiseId(id); pickWho(null) }} search={searchAdminPremises} error={fields.premiseId} />
          ) : (
            <Select aria-label={t('requests.form.place')} value={place} onChange={setPlace} data={placeOptions} error={fields.entranceId ?? fields.houseId}
              placeholder={t('requests.form.placePick')} />
          )}
        </Stack>
      ) : (
        <Select label={t('requests.form.place')} description={t('requests.form.placeHint')} value={place} onChange={setPlace} data={placeOptions}
          error={fields.premiseId ?? fields.entranceId ?? fields.houseId ?? fields.scope} allowDeselect={false} />
      )}
      {!staff && chosen && chosen.scope !== 'premise' && <SameProblem place={chosen} />}
      {staff && scope === 'premise' && premiseId !== null && (
        <Select label={t('requests.form.who')} data-testid="request-who" value={who} onChange={pickWho} allowDeselect={false}
          placeholder={people.isLoading ? t('common.loading') : t('requests.form.whoPick')} error={fields.onBehalfUserId}
          description={people.data?.length === 0 ? t('requests.form.whoNone') : t('requests.form.whoHint')}
          data={[...(people.data ?? []).map((p) => ({ value: String(p.id), label: personLabel(p) })),
            { value: 'other', label: t('requests.form.whoOther') }]} />
      )}
      {staff && (
        <Group grow align="flex-start">
          <TextInput label={t('requests.form.callerName')} value={callerName} onChange={(e) => setCallerName(e.currentTarget.value)} error={fields.callerName} />
          <TextInput label={t('requests.form.callerPhone')} type="tel" value={callerPhone} onChange={(e) => setCallerPhone(e.currentTarget.value)} error={fields.callerPhone}
            description={person && masked(person) ? t('requests.form.phoneInProfile', { phone: person.phone }) : undefined} />
        </Group>
      )}
      <TextInput label={t('requests.form.title')} placeholder={t('requests.form.titlePlaceholder')} required maxLength={120}
        value={title} onChange={(e) => setTitle(e.currentTarget.value)} error={fields.title} />
      <Textarea label={t('requests.form.text')} placeholder={t('requests.form.textPlaceholder')} autosize minRows={4} maxRows={12}
        value={text} onChange={(e) => setText(e.currentTarget.value)} error={fields.text} />
      <FilePicker files={files} onChange={setFiles} label={t('requests.form.photos')} />
      {category && !staff && <Text size="xs" c="dimmed">{t('requests.form.whoSees')}</Text>}
      {file.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, file.error)}</Alert>}
      <Group justify="flex-end">
        {onCancel && <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>}
        <Button onClick={submit} loading={file.isPending} disabled={!ready} data-testid="file-request">{t('requests.form.submit')}</Button>
      </Group>
    </Stack>
  )
}
