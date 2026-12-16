import { Alert, Button, Group, Select, Stack, TextInput } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import { useSaveProcess, type ProcessInfo } from '../../api/requests'
import { errorText } from '../../lib/errors'

/** The form that names a new process and picks what it starts from. */
export function NewProcessForm({ processes, onDone }: { processes: ProcessInfo[]; onDone(key?: string): void }) {
  const { t, i18n } = useTranslation()
  const save = useSaveProcess()
  const [name, setName] = useState('')
  const [from, setFrom] = useState<string>('basic')
  const src = processes.find((p) => p.key === from)
  return (
    <Stack>
      <TextInput label={t('requests.process.name')} required value={name} onChange={(e) => setName(e.currentTarget.value)} data-autofocus />
      <Select label={t('requests.process.startFrom')} value={from} allowDeselect={false} onChange={(x) => x && setFrom(x)}
        data={processes.filter((p) => p.published).map((p) => ({ value: p.key, label: pickText(p.name, i18n.language) || p.key }))} />
      {save.error && <Alert color="red">{errorText(t, save.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={() => onDone()}>{t('common.cancel')}</Button>
        <Button disabled={!name.trim() || !src?.published} loading={save.isPending} data-testid="create-process"
          onClick={() => src?.published && save.mutate({ name: { [i18n.language]: name.trim() }, graph: { nodes: src.published.nodes, edges: src.published.edges } },
            { onSuccess: (r) => onDone(r.process.key) })}>{t('requests.process.create')}</Button>
      </Group>
    </Stack>
  )
}
