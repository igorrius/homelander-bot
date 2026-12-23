import { Modal } from '@mantine/core'
import { act, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderWithProviders } from '../test/render'
import { installBackClosesDialogs, useCloseOnBack } from './closeOnBack'

/** The browser's CloseWatcher: back reaches the newest one, which is then used up. */
let watchers: FakeWatcher[] = []
class FakeWatcher {
  onclose: (() => void) | null = null
  constructor() {
    watchers.push(this)
  }
  destroy() {
    watchers = watchers.filter((w) => w !== this)
  }
}
/** Presses back; false when nothing took it, so the browser would leave the page. */
function back(): boolean {
  const top = watchers.at(-1)
  if (!top) return false
  top.destroy()
  act(() => top.onclose?.())
  return true
}

let uninstall = () => {}
beforeEach(() => {
  watchers = []
  vi.stubGlobal('CloseWatcher', FakeWatcher)
  const real = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((q: string) => ({ ...real(q), matches: q.includes('coarse') }))
  uninstall = installBackClosesDialogs()
})
afterEach(() => {
  uninstall()
  vi.restoreAllMocks()
})

function Dialogs({ strict = false }: { strict?: boolean }) {
  const [one, setOne] = useState(true)
  const [two, setTwo] = useState(!strict)
  return (
    <>
      <Modal opened={one} onClose={() => setOne(false)} closeOnEscape={!strict} withCloseButton={!strict} title="one" />
      <Modal opened={two} onClose={() => setTwo(false)} title="two" />
    </>
  )
}

describe('back with something open on top', () => {
  it('closes dialogs one by one and only then leaves the page', async () => {
    renderWithProviders(<Dialogs />)
    await waitFor(() => expect(watchers).toHaveLength(1))
    expect(back()).toBe(true)
    await waitFor(() => expect(screen.queryByText('two')).not.toBeInTheDocument())
    expect(screen.getByText('one')).toBeInTheDocument()
    await waitFor(() => expect(watchers).toHaveLength(1))
    expect(back()).toBe(true)
    await waitFor(() => expect(screen.queryByText('one')).not.toBeInTheDocument())
    expect(back()).toBe(false)
  })

  it('keeps a dialog that offers no way to close it, and the page under it', async () => {
    renderWithProviders(<Dialogs strict />)
    await waitFor(() => expect(watchers).toHaveLength(1))
    expect(back()).toBe(true)
    expect(screen.getByText('one')).toBeInTheDocument()
    await waitFor(() => expect(watchers).toHaveLength(1))
  })

  it('closes the side menu while it is open', () => {
    const close = vi.fn()
    const Menu = ({ opened }: { opened: boolean }) => {
      useCloseOnBack(opened, close)
      return null
    }
    const { rerender } = renderWithProviders(<Menu opened />)
    expect(back()).toBe(true)
    expect(close).toHaveBeenCalledOnce()
    rerender(<Menu opened={false} />)
    expect(back()).toBe(false)
  })
})
