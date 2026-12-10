import { describe, expect, it, vi } from 'vitest'
import { onTelegramEvent } from './telegram'

type Receiver = { Telegram?: { WebView?: { receiveEvent?: (n: string, d: unknown) => void } } }

describe('onTelegramEvent', () => {
  it('hears the apps through Telegram.WebView.receiveEvent, keeping a receiver set before', () => {
    const w = window as unknown as Receiver
    const before = vi.fn()
    w.Telegram = { WebView: { receiveEvent: before } }
    const got = vi.fn()
    const stop = onTelegramEvent('phone_requested', got)
    w.Telegram.WebView?.receiveEvent?.('phone_requested', { status: 'sent' })
    w.Telegram.WebView?.receiveEvent?.('popup_closed', {})
    expect(got).toHaveBeenCalledExactlyOnceWith({ status: 'sent' })
    expect(before).toHaveBeenCalledTimes(2)
    stop()
    w.Telegram.WebView?.receiveEvent?.('phone_requested', { status: 'cancelled' })
    expect(got).toHaveBeenCalledTimes(1)
    delete w.Telegram
  })

  it('hears Telegram Web through messages from its origin only', () => {
    const got = vi.fn()
    const stop = onTelegramEvent('phone_requested', got)
    const data = JSON.stringify({ eventType: 'phone_requested', eventData: { status: 'cancelled' } })
    window.dispatchEvent(new MessageEvent('message', { data, origin: 'https://evil.example' }))
    expect(got).not.toHaveBeenCalled()
    window.dispatchEvent(new MessageEvent('message', { data, origin: 'https://web.telegram.org' }))
    expect(got).toHaveBeenCalledExactlyOnceWith({ status: 'cancelled' })
    stop()
  })
})
