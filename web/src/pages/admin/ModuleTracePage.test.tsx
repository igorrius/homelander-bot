import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import type { ModuleTrace, ModuleTraceStep } from '../../api/installedModules'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const step = (over: Partial<ModuleTraceStep>): ModuleTraceStep => ({
  step: 'a', parent: '', module: 'meter', event: 'webhook:level', at: '2026-12-27T17:42:10Z', durationMs: 12, attempts: 1, state: 'ok', error: '', did: [], ...over,
})
const chain: ModuleTrace = { id: 7, trace: 't1', at: '2026-12-27T17:42:10Z', state: 'failed', steps: [
  step({ did: [{ call: 'bus.publish', on: 'meter.low', times: 1 }, { call: 'table.upsert', on: 'meter.rows', times: 3 }] }),
  step({ step: 'b', parent: 'a', module: 'camera', event: 'bus:meter.low', state: 'failed', attempts: 4, durationMs: 1300, error: 'no answer' }),
] }
const modules = { items: [{ code: 'meter', name: { uk: 'Лічильник' } }, { code: 'camera', name: { uk: 'Камера' } }] }

describe('ModuleTracePage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows a chain as steps under the one that caused them', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/installed-modules': { body: modules }, 'GET /admin/module-traces': { body: { items: [chain], more: false } } })
    renderApp('/admin/modules/trace')
    const row = await screen.findByTestId('trace')
    expect(within(row).getByText('Сигнал ззовні «level»', { selector: 'button *' })).toBeInTheDocument()
    expect(within(row).getByText(uk.admin.trace.state.failed)).toBeInTheDocument()
    expect(within(row).getByText(/2 модулі/)).toBeInTheDocument()
    await userEvent.click(within(row).getByRole('button'))
    const [first, second] = screen.getAllByTestId('trace-step')
    expect(within(first).getByText('Лічильник')).toBeInTheDocument()
    expect(within(first).getByText('Надіслано подію meter.low')).toBeInTheDocument()
    expect(within(first).getByText('Записано рядки в таблицю meter.rows × 3')).toBeInTheDocument()
    expect(second).toHaveAttribute('data-depth', '1')
    expect(within(second).getByText('no answer')).toBeInTheDocument()
    expect(within(second).getByText('Спроб: 4')).toBeInTheDocument()
    expect(within(second).getByText(/1,3/)).toBeInTheDocument()
  })

  it('asks only for failed chains and says when there are none', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/installed-modules': { body: modules }, 'GET /admin/module-traces': { body: { items: [], more: false } } })
    renderApp('/admin/modules/trace')
    expect(await screen.findByText(uk.admin.trace.empty)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('switch', { name: uk.admin.trace.onlyFailed }))
    expect(await screen.findByText(uk.admin.trace.noFailed)).toBeInTheDocument()
    await waitFor(() => expect(callsTo(calls, 'GET /admin/module-traces').at(-1)?.query.get('failed')).toBe('1'))
  })
})
