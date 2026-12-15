import { Alert, Button, Checkbox, Group, Modal, MultiSelect, Select, Stack, Text, Textarea } from '@mantine/core'
import { IconArrowsShuffle, IconCopy, IconCopyOff, IconUserPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import { ApiError } from '../../api/client'
import { useDebouncedValue } from '@mantine/hooks'
import { useAssign, useAssignable, useBoardRequests, useMerge, useMove, useTransition, useUnmerge, type RequestItem, type RequestEdge, type RequestFile, type RequestView } from '../../api/requests'
import { errorText, fieldErrors } from '../../lib/errors'
import { FilePicker } from './parts'
import { isFinal, placeText, stateName } from '../../lib/requests'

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
  const fields = fieldErrors(t, go.error)
  const submit = () => go.mutate({
    edge: e.id, assignees: needsAssignee ? assignees.map(Number) : undefined, texts,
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
  const unmerge = useUnmerge(v.id)
  return (
    <>
      <Group gap="xs">
        {v.canAssign && <Button size="sm" variant="default" leftSection={<IconUserPlus size={16} />} onClick={() => setAssigning(true)}>{t('requests.assign')}</Button>}
        {v.canMove && <Button size="sm" variant="default" leftSection={<IconArrowsShuffle size={16} />} onClick={() => setMoving(true)}>{t('requests.move.button')}</Button>}
        {v.canMerge && <Button size="sm" variant="default" leftSection={<IconCopy size={16} />} onClick={() => setMerging(true)} data-testid="merge">{t('requests.merge.button')}</Button>}
        {v.canUnmerge && <Button size="sm" variant="default" leftSection={<IconCopyOff size={16} />} loading={unmerge.isPending} title={t('requests.merge.unmergeHint')}
          onClick={() => unmerge.mutate()} data-testid="unmerge">{t('requests.merge.unmerge')}</Button>}
      </Group>
      {unmerge.error && <Alert color="red" mt="xs">{errorText(t, unmerge.error)}</Alert>}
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
      <Select label={t('requests.move.to')} required value={to} onChange={setTo} error={fields.to}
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
