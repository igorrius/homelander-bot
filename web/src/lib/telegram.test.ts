import { afterEach, describe, expect, it, vi } from 'vitest'
import { captureTelegramLaunch, telegramLaunch, telegramPost } from './telegram'

const launchHash = (theme: object) =>
  '#' + new URLSearchParams({ tgWebAppData: 'user=%7B%22id%22%3A1%7D&hash=ab', tgWebAppVersion: '8.0',
    tgWebAppThemeParams: JSON.stringify(theme) }).toString()

describe('telegram launch', () => {
  afterEach(() => sessionStorage.clear())

  it('is null outside Telegram', () => {
    captureTelegramLaunch('#t=abc')
    expect(telegramLaunch()).toBeNull()
  })

  it('keeps the signed launch data and the scheme', () => {
    captureTelegramLaunch(launchHash({ bg_color: '#17212b' }))
    expect(telegramLaunch()).toEqual({ initData: 'user=%7B%22id%22%3A1%7D&hash=ab', dark: true })
    captureTelegramLaunch(launchHash({ bg_color: '#ffffff' }))
    expect(telegramLaunch()?.dark).toBe(false)
  })

  it('posts methods through the web view', () => {
    const postEvent = vi.fn()
    ;(window as unknown as { TelegramWebviewProxy: unknown }).TelegramWebviewProxy = { postEvent }
    telegramPost('web_app_close')
    expect(postEvent).toHaveBeenCalledWith('web_app_close', '{}')
    delete (window as unknown as { TelegramWebviewProxy?: unknown }).TelegramWebviewProxy
  })
})
