import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, apiBlob } from '../api/client'
import { installOutageGuards, resetOutage, serviceBack } from '../lib/outage'
import { mockApi } from '../test/api'
import { site } from '../test/fixtures'
import { renderWithProviders } from '../test/render'
import { ServiceOutage } from './ServiceOutage'

/** What Railway's proxy answers while the service restarts. */
const gateway = { status: 502, body: { status: 'error', code: 502, message: 'Application failed to respond' } }

let away: boolean
let version: string
let removeGuards: () => void

function serve() {
  return mockApi({
    'GET /healthz': () => (away ? gateway : { body: { status: 'ok' } }),
    'GET /site': () => (away ? gateway : { body: { ...site, build: { ...site.build, version } } }),
    'GET /admin/audit': () => (away ? gateway : { body: {} }),
    'GET /polls/1/report': () => gateway,
    'GET /own': { status: 503, body: { error: { code: 'busy' } } },
  })
}

async function show() {
  const reload = vi.fn()
  renderWithProviders(<><ServiceOutage reload={reload} /><input aria-label="note" /></>)
  await waitFor(async () => expect(await api('/site')).toBeTruthy())
  return reload
}

const comeBack = () => act(() => vi.advanceTimersByTimeAsync(2100))

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
  away = false
  version = site.build.version
  removeGuards = installOutageGuards()
})

afterEach(() => {
  removeGuards()
  // Leaving the screen asks for the site again; an answer from a service still away would mark the next test.
  away = false
  act(() => resetOutage())
  vi.useRealTimers()
})

describe('ServiceOutage', () => {
  it('covers the page while a proxy answers for the service, and reloads it for a new version', async () => {
    const { calls } = serve()
    const reload = await show()
    expect(screen.queryByText('Система оновлюється')).not.toBeInTheDocument()
    away = true
    await expect(api('/admin/audit')).rejects.toThrow()
    expect(await screen.findByText('Система оновлюється')).toBeInTheDocument()
    await comeBack()
    expect(screen.getByText('Система оновлюється')).toBeInTheDocument()
    away = false
    version = 'v9.9.9'
    await comeBack()
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(screen.queryByText('Система оновлюється')).not.toBeInTheDocument())
    const checks = calls.filter((c) => c.path === '/healthz').length
    await act(() => vi.advanceTimersByTimeAsync(10_000))
    expect(calls.filter((c) => c.path === '/healthz')).toHaveLength(checks)
  })

  it('keeps what was typed: fetches the data again instead of reloading', async () => {
    const { calls } = serve()
    const reload = await show()
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).type(screen.getByLabelText('note'), 'hello')
    away = true
    await expect(apiBlob('/polls/1/report')).rejects.toThrow()
    expect(await screen.findByText('Система оновлюється')).toBeInTheDocument()
    away = false
    version = 'v9.9.9'
    const before = calls.filter((c) => c.path === '/site').length
    await comeBack()
    // One look at the version, one refetch by the page.
    await waitFor(() => expect(calls.filter((c) => c.path === '/site').length).toBeGreaterThanOrEqual(before + 2))
    expect(reload).not.toHaveBeenCalled()
    expect(screen.getByLabelText('note')).toHaveValue('hello')
  })

  it('stays on the page after a restart of the same version', async () => {
    serve()
    const reload = await show()
    away = true
    await expect(api('/admin/audit')).rejects.toThrow()
    await screen.findByText('Система оновлюється')
    away = false
    await comeBack()
    await waitFor(() => expect(screen.queryByText('Система оновлюється')).not.toBeInTheDocument())
    expect(reload).not.toHaveBeenCalled()
  })

  it('stops promising a minute when the service is away for long', async () => {
    serve()
    await show()
    away = true
    await expect(api('/admin/audit')).rejects.toThrow()
    await screen.findByText('Система оновлюється')
    await act(() => vi.advanceTimersByTimeAsync(121_000))
    expect(screen.getByText('Система тимчасово недоступна')).toBeInTheDocument()
  })

  it('leaves our own errors and a lost connection alone', async () => {
    const { calls } = serve()
    await show()
    await expect(api('/own')).rejects.toMatchObject({ code: 'busy' })
    expect(calls.some((c) => c.path === '/healthz')).toBe(false)
    vi.stubGlobal('fetch', async () => {
      throw new TypeError('Failed to fetch')
    })
    await expect(api('/admin/audit')).rejects.toThrow('Failed to fetch')
    await serviceBack()
    expect(screen.queryByText('Система оновлюється')).not.toBeInTheDocument()
  })

  it('holds a reload for a new release until the service is back', async () => {
    serve()
    await show()
    away = true
    const back = vi.fn()
    void serviceBack().then(back)
    await screen.findByText('Система оновлюється')
    expect(back).not.toHaveBeenCalled()
    away = false
    await comeBack()
    await waitFor(() => expect(back).toHaveBeenCalled())
  })
})
