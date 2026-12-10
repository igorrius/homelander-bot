import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyAction } from '../../api/moduleActions'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const gates: MyAction[] = [
  { module: 'gates', moduleName: { uk: 'Ворота' }, name: 'open', label: { uk: 'Відчинити' }, confirm: true, state: 'зачинено' },
  { module: 'gates', moduleName: { uk: 'Ворота' }, name: 'status', label: { uk: 'Стан' }, confirm: false, state: 'зачинено' },
]

const fill = (s: string, v: Record<string, string | number>) => s.replace(/\{\{(\w+)\}\}/g, (_, k: string) => String(v[k]))

describe('ModuleActionsCard', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows a widget per module with its state and runs an action after confirming', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/actions': { body: gates },
      'POST /me/actions/gates/open': { body: { ok: true, text: 'Відчиняю', state: 'open' } },
    })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('actions-gates')
    expect(within(card).getByText('Ворота')).toBeInTheDocument()
    expect(within(card).getByTestId('action-state')).toHaveTextContent(fill(uk.cabinet.actions.state, { state: 'зачинено' }))
    await user.click(within(card).getByRole('button', { name: 'Відчинити' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(uk.cabinet.actions.confirm)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/actions/gates/open')).toHaveLength(0)
    await user.click(within(dialog).getByRole('button', { name: uk.cabinet.actions.yes }))
    expect(await within(card).findByTestId('action-result')).toHaveTextContent('Відчинити: Відчиняю')
    expect(callsTo(calls, 'POST /me/actions/gates/open')).toHaveLength(1)
  })

  it('cancelling the question runs nothing', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /me/actions': { body: gates } })
    const { user } = renderApp('/my')
    await user.click(await screen.findByRole('button', { name: 'Відчинити' }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.cabinet.actions.cancel }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(callsTo(calls, 'POST /me/actions/gates/open')).toHaveLength(0)
  })

  it('says why an action did not work: timeout, cooldown, no access', async () => {
    let answer: { status?: number; body: unknown } = { body: { ok: false, text: '', error: 'timeout' } }
    mockApi({ ...residentRoutes, 'GET /me/actions': { body: gates }, 'POST /me/actions/gates/status': () => answer })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('actions-gates')
    const press = async () => user.click(within(card).getByRole('button', { name: 'Стан' }))
    await press()
    expect(await within(card).findByTestId('action-result')).toHaveTextContent(fill(uk.cabinet.actions.failed, { action: 'Стан' }))
    answer = { body: { ok: false, text: '', error: 'cooldown', wait: 7 } }
    await press()
    await waitFor(() => expect(within(card).getByTestId('action-result')).toHaveTextContent(fill(uk.cabinet.actions.cooldown, { action: 'Стан', count: 7 })))
    answer = { status: 403, body: { error: { code: 'action_forbidden' } } }
    await press()
    await waitFor(() => expect(within(card).getByTestId('action-result')).toHaveTextContent(uk.cabinet.actions.noAccess))
  })

  it('is hidden without actions', async () => {
    mockApi({ ...residentRoutes, 'GET /me/actions': { body: [] } })
    renderApp('/my')
    expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
    expect(screen.queryByTestId('actions-gates')).not.toBeInTheDocument()
  })
})
