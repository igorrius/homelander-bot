import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Link } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { BUILD_HEADER, resetRelease } from '../lib/release'
import { resetStaleReload } from '../lib/staleBuild'
import { renderWithProviders } from '../test/render'
import { NewRelease } from './NewRelease'

let build: string | null
const reload = vi.fn()

beforeEach(() => {
  build = 'v1.64.0 aaa'
  reload.mockClear()
  resetStaleReload(reload)
  vi.stubGlobal('fetch', async () => new Response('{}', { headers: build ? { [BUILD_HEADER]: build } : {} }))
})

afterEach(() => {
  act(() => resetRelease())
  resetStaleReload()
})

async function show() {
  renderWithProviders(<><NewRelease /><input aria-label="note" /><Link to="/other">go</Link></>)
  await act(() => api('/a'))
}

describe('NewRelease', () => {
  it('reloads an untouched page once the server answers with another build', async () => {
    await show()
    await act(() => api('/a'))
    expect(reload).not.toHaveBeenCalled()
    build = 'v1.65.0 bbb'
    await act(() => api('/a'))
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('waits for the next page when something was done on this one', async () => {
    await show()
    const user = userEvent.setup()
    await user.type(screen.getByLabelText('note'), 'hello')
    build = 'v1.65.0 bbb'
    await act(() => api('/a'))
    expect(reload).not.toHaveBeenCalled()
    await user.click(screen.getByText('go'))
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1))
  })

  it('takes no notice of an answer that names no build', async () => {
    await show()
    build = null
    await act(() => api('/a'))
    expect(reload).not.toHaveBeenCalled()
  })
})
