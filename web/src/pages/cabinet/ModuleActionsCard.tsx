import { Alert, Button, Card, Group, Modal, Stack, Text, Title } from '@mantine/core'
import { IconClick } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import { type MyAction, useMyActions, useRunAction } from '../../api/moduleActions'
import type { PageButton } from '../../api/modulePages'
import { ModuleSource } from '../../components/modulePage/ModuleSource'
import { ModuleForm } from '../../components/modulePage/ModuleForm'
import { pagePath } from '../../components/modulePage/pageKit'
import { useNavigate } from 'react-router'
import { type ActionOutcome, actionOutcome } from '../../cabinet/actionOutcome'

/** One module's widget: its name, current state, a button per action and the last call's result. */
function ModuleWidget({ code, actions }: { code: string; actions: MyAction[] }) {
  const { t, i18n } = useTranslation()
  const run = useRunAction()
  const [asking, setAsking] = useState<MyAction | null>(null)
  const [last, setLast] = useState<ActionOutcome | null>(null)
  const [next, setNext] = useState<PageButton[]>([])
  const [form, setForm] = useState<PageButton | null>(null)
  const navigate = useNavigate()
  const follow = (b: PageButton) => {
    if (b.form) setForm(b)
    else if (b.page) navigate(pagePath('cabinet', code, b.page, b.arg ?? ''))
    else if (b.url?.startsWith('/')) navigate(b.url)
    else if (b.url) window.open(b.url, '_blank', 'noopener')
  }
  const label = (a: MyAction) => pickText(a.label, i18n.language) || a.name
  const call = (a: MyAction) => {
    setAsking(null)
    setLast(null)
    setNext([])
    run.mutate({ module: code, name: a.name }, {
      onSuccess: (res) => {
        setLast(actionOutcome(t, label(a), res))
        setNext(res.buttons ?? [])
      },
      onError: (err) => setLast(actionOutcome(t, label(a), undefined, err)),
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
        {next.length > 0 && (
          <Group gap="xs" data-testid="action-next">
            {next.map((b, i) => (
              <Button key={i} size="xs" variant={b.style === 'primary' ? 'filled' : 'light'} color={b.style === 'danger' ? 'red' : undefined}
                onClick={() => follow(b)}>{b.label}</Button>
            ))}
          </Group>
        )}
        <ModuleSource code={code} name={first.moduleName} version={first.moduleVersion} />
      </Stack>
      <Modal opened={form !== null} onClose={() => setForm(null)} title={form?.label} size="lg" centered>
        {form && (
          <ModuleForm module={code} form={form.form ?? ''} values={form.values} arg={form.arg ?? ''} surface="cabinet"
            onCancel={() => setForm(null)}
            onDone={(r) => {
              setForm(null)
              setLast({ color: 'teal', text: r.text || t('modulePage.done') })
              setNext([])
            }} />
        )}
      </Modal>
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
