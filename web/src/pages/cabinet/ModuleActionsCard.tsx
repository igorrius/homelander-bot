import { Alert, Button, Card, Group, Modal, Stack, Text, Title } from '@mantine/core'
import { IconClick } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'
import type { ApiError } from '../../api/client'
import { pickText } from '../../api/installedModules'
import { type ActionResult, type MyAction, useMyActions, useRunAction } from '../../api/moduleActions'

type Outcome = { color: string; text: string }

/** What a call came to, in words: the module's answer or the core's reason. */
function outcome(t: TFunction, label: string, res?: ActionResult, err?: ApiError | null): Outcome | null {
  if (err) {
    if (err.code === 'action_forbidden') return { color: 'gray', text: t('cabinet.actions.noAccess') }
    if (err.code === 'action_unavailable') return { color: 'gray', text: t('cabinet.actions.gone') }
    return { color: 'red', text: t('cabinet.actions.failed', { action: label }) }
  }
  if (!res) return null
  switch (res.error) {
    case 'cooldown':
      return { color: 'yellow', text: t('cabinet.actions.cooldown', { action: label, count: res.wait ?? 0 }) }
    case 'limited':
      return { color: 'yellow', text: t('cabinet.actions.limited') }
    case 'failed':
    case 'timeout':
      return { color: 'red', text: t('cabinet.actions.failed', { action: label }) }
  }
  const text = res.text || t('cabinet.actions.done')
  return res.ok ? { color: 'teal', text: `${label}: ${text}` } : { color: 'orange', text: `${label}: ${text}` }
}

/** One module's widget: its name, current state, a button per action and the last call's result. */
function ModuleWidget({ code, actions }: { code: string; actions: MyAction[] }) {
  const { t, i18n } = useTranslation()
  const run = useRunAction()
  const [asking, setAsking] = useState<MyAction | null>(null)
  const [last, setLast] = useState<Outcome | null>(null)
  const label = (a: MyAction) => pickText(a.label, i18n.language) || a.name
  const call = (a: MyAction) => {
    setAsking(null)
    setLast(null)
    run.mutate({ module: code, name: a.name }, {
      onSuccess: (res) => setLast(outcome(t, label(a), res)),
      onError: (err) => setLast(outcome(t, label(a), undefined, err)),
    })
  }
  const first = actions[0]
  return (
    <Card data-testid={`actions-${code}`}>
      <Stack gap="sm">
        <Group gap="xs" wrap="nowrap">
          <IconClick size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
          <Title order={2} size="h4">{pickText(first.moduleName, i18n.language) || code}</Title>
        </Group>
        {first.state && <Text size="sm" data-testid="action-state">{t('cabinet.actions.state', { state: first.state })}</Text>}
        <Group gap="xs">
          {actions.map((a) => (
            <Button key={a.name} variant="light" loading={run.isPending && run.variables?.name === a.name} disabled={run.isPending}
              title={pickText(a.description, i18n.language) || undefined} onClick={() => (a.confirm ? setAsking(a) : call(a))}>
              {label(a)}
            </Button>
          ))}
        </Group>
        {last && <Alert color={last.color} variant="light" data-testid="action-result">{last.text}</Alert>}
      </Stack>
      <Modal opened={asking !== null} onClose={() => setAsking(null)} title={asking ? label(asking) : ''} centered>
        <Stack>
          <Text>{t('cabinet.actions.confirm')}</Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setAsking(null)}>{t('cabinet.actions.cancel')}</Button>
            <Button onClick={() => asking && call(asking)}>{t('cabinet.actions.yes')}</Button>
          </Group>
        </Stack>
      </Modal>
    </Card>
  )
}

/** The module actions a resident may use, a widget per module; nothing when there are none. */
export function ModuleActionsCard() {
  const q = useMyActions()
  const byModule = new Map<string, MyAction[]>()
  for (const a of q.data ?? []) byModule.set(a.module, [...(byModule.get(a.module) ?? []), a])
  if (byModule.size === 0) return null
  return (
    <>
      {[...byModule.entries()].map(([code, actions]) => (
        <ModuleWidget key={code} code={code} actions={actions} />
      ))}
    </>
  )
}
