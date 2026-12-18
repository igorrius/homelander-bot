import { Alert, Badge, Button, Card, Checkbox, Group, Modal, MultiSelect, NumberInput, Select, Stack, Text, Textarea, TextInput } from '@mantine/core'
import { IconArrowsShuffle, IconBriefcase, IconCheck, IconCopy, IconCopyOff, IconGavel, IconUserPlus, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import { ApiError } from '../../api/client'
import { useDebouncedValue } from '@mantine/hooks'
import { useAssign, useAssignable, useBoardRequests, useMerge, useMove, useRequestCatalog, useTransition, useUnmerge, useVote, type RequestItem, type RequestEdge, type RequestFile, type RequestView, type RequestVote } from '../../api/requests'
import { errorText, fieldErrors } from '../../lib/errors'
import { FilePicker } from './parts'
import { ProjectModals } from './ProjectLink'
import { isFinal, personName, placeText, stateName } from '../../lib/requests'

/** Edges that end in a final step (close, reject, cancel) look like a warning. */
function edgeColor(v: RequestView, e: RequestEdge): string | undefined {
  if (!isFinal(v.processGraph, e.to)) return undefined
  return e.to === 'closed' ? 'teal' : 'red'
}

/** The buttons of the moves the viewer may take now; a move that asks for something opens its form. */
export function EdgeButtons({ v, isPublicView }: { v: RequestView; isPublicView: boolean }) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState<RequestEdge | null>(null)
  const go = useTransition(v.id)
  if (v.edges.length === 0) return null
  return (
    <>
      <Group gap="xs">
        {v.edges.map((e) => (
          <Button key={e.id} size="sm" variant={isFinal(v.processGraph, e.to) ? 'light' : 'filled'} color={edgeColor(v, e)} data-testid={`edge-${e.id}`}
            loading={go.isPending && go.variables?.edge === e.id}
            onClick={() => (e.require.length ? setOpen(e) : go.mutate({ edge: e.id }))}>
            {pickText(e.label, i18n.language) || e.id}
          </Button>
        ))}
      </Group>
      {go.error && !open && <Alert color="red" mt="xs">{errorText(t, go.error)}</Alert>}
      <Modal opened={open !== null} onClose={() => setOpen(null)} title={open ? pickText(open.label, i18n.language) : ''}>
        {open && <EdgeForm v={v} e={open} isPublicView={isPublicView} onDone={() => setOpen(null)} />}
      </Modal>
    </>
  )
}

function EdgeForm({ v, e, isPublicView, onDone }: { v: RequestView; e: RequestEdge; isPublicView: boolean; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const go = useTransition(v.id)
  const needsAssignee = e.require.some((f) => f.type === 'assignee')
  const people = useAssignable(v.categoryId, needsAssignee)
  const [assignees, setAssignees] = useState<string[]>(v.assignees.map(String))
  const [texts, setTexts] = useState<Record<string, string>>({})
  const [files, setFiles] = useState<Record<string, RequestFile[]>>({})
  const [values, setValues] = useState<Record<string, string>>({})
  const needsUrgency = e.require.some((f) => f.type === 'urgency')
  const catalog = useRequestCatalog(needsUrgency)
  const [urgency, setUrgency] = useState<string | null>(String(v.urgencyId))
  const fields = fieldErrors(t, go.error)
  const setValue = (k: string, x: string) => setValues((m) => ({ ...m, [k]: x }))
  const submit = () => go.mutate({
    edge: e.id, assignees: needsAssignee ? assignees.map(Number) : undefined, texts, values,
    urgencyId: needsUrgency && urgency ? Number(urgency) : undefined,
    files: Object.fromEntries(Object.entries(files).map(([k, fs]) => [k, fs.map((f) => f.id)])),
  }, { onSuccess: onDone })
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.edgeTo', { to: stateName(v.processGraph, e.to, i18n.language, isPublicView) })}</Text>
      {e.require.map((f) => {
        const label = pickText(f.label, i18n.language) || f.key
        const hint = f.public ? t('requests.field.public') : t('requests.field.team')
        if (f.type === 'assignee') {
          return (
            <MultiSelect key={f.key} label={label} required={f.required} searchable data={(people.data ?? []).map((p) => ({ value: String(p.id), label: p.name }))}
              value={assignees} onChange={setAssignees} error={fields[f.key]} nothingFoundMessage={t('requests.noAssignable')} />
          )
        }
        if (f.type === 'files') {
          return (
            <Stack key={f.key} gap={4}>
              <Text size="sm" fw={500}>{label}</Text>
              <FilePicker files={files[f.key] ?? []} onChange={(fs) => setFiles((m) => ({ ...m, [f.key]: fs }))} />
              <Text size="xs" c="dimmed">{hint}</Text>
            </Stack>
          )
        }
        if (f.type === 'urgency') {
          return (
            <Select key={f.key} label={label} required={f.required} description={hint} value={urgency} onChange={setUrgency} error={fields[f.key]}
              data={(catalog.data?.urgencies ?? []).filter((u) => !u.archived).map((u) => ({ value: String(u.id), label: u.name }))} />
          )
        }
        if (f.type === 'number') {
          return (
            <NumberInput key={f.key} label={label} required={f.required} description={hint} value={values[f.key] ?? ''} error={fields[f.key]}
              onChange={(x) => setValue(f.key, x === '' ? '' : String(x))} decimalSeparator="." />
          )
        }
        if (f.type === 'select') {
          return (
            <Select key={f.key} label={label} required={f.required} description={hint} value={values[f.key] ?? null} error={fields[f.key]}
              onChange={(x) => setValue(f.key, x ?? '')} data={(f.options ?? []).map((o) => ({ value: o.value, label: pickText(o.label, i18n.language) || o.value }))} />
          )
        }
        if (f.type === 'checkbox') {
          return (
            <Checkbox key={f.key} label={label} description={hint} checked={values[f.key] === 'true'} error={fields[f.key]}
              onChange={(ev) => setValue(f.key, ev.currentTarget.checked ? 'true' : 'false')} />
          )
        }
        if (f.type === 'date') {
          return (
            <TextInput key={f.key} type="date" label={label} required={f.required} description={hint} value={values[f.key] ?? ''} error={fields[f.key]}
              onChange={(ev) => setValue(f.key, ev.currentTarget.value)} />
          )
        }
        if (f.type === 'text') {
          return (
            <TextInput key={f.key} label={label} required={f.required} description={hint} value={texts[f.key] ?? ''} error={fields[f.key]}
              onChange={(ev) => { const x = ev.currentTarget.value; setTexts((m) => ({ ...m, [f.key]: x })) }} />
          )
        }
        return (
          <Textarea key={f.key} label={label} required={f.required} description={hint} autosize minRows={3}
            value={texts[f.key] ?? ''} onChange={(ev) => { const s = ev.currentTarget.value; setTexts((m) => ({ ...m, [f.key]: s })) }}
            error={fields[f.key]} />
        )
      })}
      {go.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, go.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button onClick={submit} loading={go.isPending} color={edgeColor(v, e)}>{pickText(e.label, i18n.language)}</Button>
      </Group>
    </Stack>
  )
}

/** The dispatcher's tools: move to any step with a comment, change the assignees, mark a duplicate (or undo it). */
export function DispatcherTools({ v }: { v: RequestView }) {
  const { t } = useTranslation()
  const [moving, setMoving] = useState(false)
  const [assigning, setAssigning] = useState(false)
  const [merging, setMerging] = useState(false)
  const [project, setProject] = useState<'link' | null>(null)
  const unmerge = useUnmerge(v.id)
  return (
    <>
      <Group gap="xs">
        {v.canAssign && <Button size="sm" variant="default" leftSection={<IconUserPlus size={16} />} onClick={() => setAssigning(true)}>{t('requests.assign')}</Button>}
        {v.canMove && <Button size="sm" variant="default" leftSection={<IconArrowsShuffle size={16} />} onClick={() => setMoving(true)}>{t('requests.move.button')}</Button>}
        {v.canLinkProject && <Button size="sm" variant="default" leftSection={<IconBriefcase size={16} />} onClick={() => setProject('link')}
          data-testid="to-project">{v.project ? t('requests.project.change') : t('requests.project.button')}</Button>}
        {v.canMerge && <Button size="sm" variant="default" leftSection={<IconCopy size={16} />} onClick={() => setMerging(true)} data-testid="merge">{t('requests.merge.button')}</Button>}
        {v.canUnmerge && <Button size="sm" variant="default" leftSection={<IconCopyOff size={16} />} loading={unmerge.isPending} title={t('requests.merge.unmergeHint')}
          onClick={() => unmerge.mutate()} data-testid="unmerge">{t('requests.merge.unmerge')}</Button>}
      </Group>
      {unmerge.error && <Alert color="red" mt="xs">{errorText(t, unmerge.error)}</Alert>}
      <ProjectModals requests={[v]} current={v.project} mode={project} onClose={() => setProject(null)} />
      <Modal opened={merging} onClose={() => setMerging(false)} title={t('requests.merge.title')}>
        {merging && <MergeForm v={v} onDone={() => setMerging(false)} />}
      </Modal>
      <Modal opened={moving} onClose={() => setMoving(false)} title={t('requests.move.title')}>
        {moving && <MoveForm v={v} onDone={() => setMoving(false)} />}
      </Modal>
      <Modal opened={assigning} onClose={() => setAssigning(false)} title={t('requests.assign')}>
        {assigning && <AssignForm v={v} onDone={() => setAssigning(false)} />}
      </Modal>
    </>
  )
}

function MoveForm({ v, onDone }: { v: RequestView; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const move = useMove(v.id)
  const [to, setTo] = useState<string | null>(null)
  const [text, setText] = useState('')
  const [pub, setPub] = useState(false)
  const fields = fieldErrors(t, move.error)
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.move.hint')}</Text>
      <Select label={t('requests.move.to')} required value={to} onChange={setTo}
        error={move.error instanceof ApiError && move.error.fields.to === 'needs_approval' ? t('requests.move.needsApproval') : fields.to}
        data={v.processGraph.nodes.filter((n) => n.id !== v.state).map((n) => ({ value: n.id, label: stateName(v.processGraph, n.id, i18n.language) }))} />
      <Textarea label={t('requests.move.comment')} required autosize minRows={3} value={text} onChange={(e) => setText(e.currentTarget.value)} error={fields.text} />
      <Checkbox label={t('requests.comment.public')} description={t('requests.comment.publicHint')} checked={pub} onChange={(e) => setPub(e.currentTarget.checked)} />
      {move.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, move.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button disabled={!to || !text.trim()} loading={move.isPending} onClick={() => to && move.mutate({ to, text: text.trim(), public: pub }, { onSuccess: onDone })}>
          {t('requests.move.submit')}
        </Button>
      </Group>
    </Stack>
  )
}

function AssignForm({ v, onDone }: { v: RequestView; onDone(): void }) {
  const { t } = useTranslation()
  const people = useAssignable(v.categoryId)
  const assign = useAssign(v.id)
  const [ids, setIds] = useState<string[]>(v.assignees.map(String))
  return (
    <Stack>
      <MultiSelect label={t('requests.assignees')} description={t('requests.assigneesHint')} searchable value={ids} onChange={setIds}
        data={(people.data ?? []).map((p) => ({ value: String(p.id), label: p.name }))} nothingFoundMessage={t('requests.noAssignable')} />
      {assign.error && <Alert color="red">{errorText(t, assign.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button loading={assign.isPending} onClick={() => assign.mutate(ids.map(Number), { onSuccess: onDone })}>{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

/**
 * Pick the main request: searched by number or words; with nothing typed, the open requests of the same category
 * come first, those about the same place on top. Each option shows the number, title, place and step.
 */
function MergeForm({ v, onDone }: { v: RequestView; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const merge = useMerge(v.id)
  const [typed, setTyped] = useState('')
  const [q] = useDebouncedValue(typed.trim(), 250)
  const [main, setMain] = useState<string | null>(null)
  const list = useBoardRequests(q ? { q, limit: 20 } : { open: true, categoryId: v.categoryId, limit: 50 })
  const samePlace = (r: RequestItem) => placeText(t, r.place) === placeText(t, v.place)
  const items = (list.data?.items ?? []).filter((r) => r.id !== v.id && !r.duplicateOf && !isFinal(v.processGraph, r.state))
    .sort((a, b) => Number(samePlace(b)) - Number(samePlace(a)))
  const byNumber = new Map(items.map((r) => [String(r.number), r]))
  const reason = merge.error instanceof ApiError ? merge.error.fields.main : undefined
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.merge.hint')}</Text>
      <Select label={t('requests.merge.main')} placeholder={t('requests.merge.search')} required searchable data-autofocus
        searchValue={typed} onSearchChange={setTyped} value={main} onChange={setMain} filter={({ options }) => options}
        nothingFoundMessage={list.isFetching ? t('common.loading') : t('requests.merge.none')} maxDropdownHeight={320}
        data={items.map((r) => ({ value: String(r.number), label: `№${r.number} · ${r.title}` }))}
        renderOption={({ option }) => {
          const r = byNumber.get(option.value)
          return r ? (
            <Stack gap={0}>
              <Text size="sm">№{r.number} · {r.title}</Text>
              <Text size="xs" c="dimmed">{placeText(t, r.place)} · {stateName(v.processGraph, r.state, i18n.language)}
                {r.duplicates ? ` · ${t('requests.board.duplicatesHint', { count: r.duplicates })}` : ''}</Text>
            </Stack>
          ) : option.label
        }}
        error={reason && t(`requests.merge.errors.${reason}`, { defaultValue: t('validation.invalid') })} data-testid="merge-main" />
      {merge.error && !reason && <Alert color="red">{errorText(t, merge.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button disabled={!main} loading={merge.isPending} onClick={() => main && merge.mutate(Number(main), { onSuccess: onDone })} data-testid="merge-submit">
          {t('requests.merge.submit')}
        </Button>
      </Group>
    </Stack>
  )
}

/** The votes a request waits on: who approved so far, and the viewer's approve and reject buttons. */
export function Votes({ v }: { v: RequestView }) {
  const { t, i18n } = useTranslation()
  const [rejecting, setRejecting] = useState<RequestVote | null>(null)
  const vote = useVote(v.id)
  if (v.approvals.length === 0) return null
  return (
    <Stack gap="xs" data-testid="votes">
      {v.approvals.map((a) => (
        <Card key={a.edge} withBorder p="sm" bg="var(--mantine-color-violet-light)">
          <Group justify="space-between" wrap="wrap" gap="xs">
            <Stack gap={2}>
              <Group gap={6}><IconGavel size={16} /><Text size="sm" fw={600}>{t('requests.votes.waiting', { step: pickText(a.label, i18n.language) || a.edge })}</Text>
                <Badge size="sm" variant="default" tt="none">{t('requests.votes.count', { n: a.approved.length, need: a.need })}</Badge></Group>
              {a.approved.length > 0 && <Text size="xs" c="dimmed">{t('requests.votes.approvedBy', { names: a.approved.map((id) => personName(v, id, t)).join(', ') })}</Text>}
              {a.voted && <Text size="xs" c="dimmed">{t('requests.votes.voted')}</Text>}
            </Stack>
            {a.canVote && (
              <Group gap="xs">
                <Button size="xs" color="teal" leftSection={<IconCheck size={14} />} loading={vote.isPending && vote.variables?.approve}
                  onClick={() => vote.mutate({ edge: a.edge, approve: true, text: '' })} data-testid={`approve-${a.edge}`}>{t('requests.votes.approve')}</Button>
                <Button size="xs" color="red" variant="light" leftSection={<IconX size={14} />} onClick={() => setRejecting(a)}
                  data-testid={`reject-${a.edge}`}>{t('requests.votes.reject')}</Button>
              </Group>
            )}
          </Group>
        </Card>
      ))}
      {vote.error && !rejecting && <Alert color="red">{errorText(t, vote.error)}</Alert>}
      <Modal opened={rejecting !== null} onClose={() => setRejecting(null)} title={t('requests.votes.rejectTitle')}>
        {rejecting && <RejectForm v={v} a={rejecting} onDone={() => setRejecting(null)} />}
      </Modal>
    </Stack>
  )
}

function RejectForm({ v, a, onDone }: { v: RequestView; a: RequestVote; onDone(): void }) {
  const { t } = useTranslation()
  const vote = useVote(v.id)
  const [text, setText] = useState('')
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.votes.rejectHint')}</Text>
      <Textarea label={t('requests.votes.why')} required autosize minRows={3} value={text} onChange={(e) => setText(e.currentTarget.value)} />
      {vote.error && <Alert color="red">{errorText(t, vote.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button color="red" disabled={!text.trim()} loading={vote.isPending}
          onClick={() => vote.mutate({ edge: a.edge, approve: false, text: text.trim() }, { onSuccess: onDone })}>{t('requests.votes.reject')}</Button>
      </Group>
    </Stack>
  )
}
