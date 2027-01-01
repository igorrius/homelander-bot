import { act, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { captureTelegramLaunch } from '../lib/telegram'
import { callsTo, mockApi } from '../test/api'
import { publicRoutes } from '../test/fixtures'
import { currentLocation, renderApp } from '../test/render'
import { choose, pickPremise } from '../test/select'

type User = ReturnType<typeof renderApp>['user']

async function fillForm(user: User) {
  await user.type(await screen.findByLabelText(uk.register.phone), '+380500000002')
  await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
  await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
  await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
  await choose(user, uk.register.status, 'Власник')
  await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
}

/** On the web the first step is the bot; these tests fill the form here, as people without Telegram do. */
async function toForm(user: User) {
  await user.click(await screen.findByRole('button', { name: uk.register.noTelegram }))
  await user.click(await screen.findByRole('checkbox', { name: uk.register.without.understand }))
  await user.click(screen.getByRole('button', { name: uk.register.without.continue }))
}

const submit = () => screen.getByRole('button', { name: uk.register.submit })

describe('RegisterPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('submits an application and shows the bot link with a QR code', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'POST /register': { status: 202, body: { status: 'received' } } })
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(submit())
    expect(await screen.findByText(uk.register.doneTitle)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /register').map((c) => c.body)).toEqual([
      { phone: '+380500000002', firstName: 'Olena', lastName: 'Test', premises: [{ premiseId: 112, statusId: 1 }], consent: true, locale: 'uk' },
    ])
    expect(screen.getByRole('link', { name: uk.register.openBot })).toHaveAttribute('href', 'https://t.me/test_bot')
    expect(screen.getByTitle(uk.qr.title)).toBeInTheDocument()
  })

  it('sends the optional additional information for the admins', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'POST /register': { status: 202, body: { status: 'received' } } })
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    const note = screen.getByLabelText(uk.register.note)
    expect(note).toHaveAttribute('maxlength', '500')
    await user.type(note, '  The flat changed owner  ')
    await user.click(submit())
    expect(await screen.findByText(uk.register.doneTitle)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ note: 'The flat changed owner' })
  })

  it('sends several premises, each with its own status', async () => {
    const { calls } = mockApi({ ...publicRoutes, 'POST /register': { status: 202, body: { status: 'received' } } })
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(screen.getByRole('button', { name: uk.register.addPremise }))
    await pickPremise(user, 'Приміщення 2', 'п', 'Спільне · м/м П-1')
    await choose(user, 'Я (приміщення 2)', 'Орендар')
    await user.click(screen.getByRole('button', { name: uk.register.addPremise }))
    await pickPremise(user, 'Приміщення 3', '120', 'House A · кв. 120')
    await choose(user, 'Я (приміщення 3)', 'Власник')
    await user.click(screen.getByRole('button', { name: 'Прибрати приміщення 3' }))
    await user.click(submit())
    expect(await screen.findByText(uk.register.doneTitle)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({
      premises: [{ premiseId: 112, statusId: 1 }, { premiseId: 301, statusId: 2 }],
    })
  })

  it('does not submit the same premise twice', async () => {
    mockApi(publicRoutes)
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(screen.getByRole('button', { name: uk.register.addPremise }))
    await pickPremise(user, 'Приміщення 2', '12', 'House A · кв. 12')
    await choose(user, 'Я (приміщення 2)', 'Власник')
    expect(screen.getByText(uk.register.duplicatePremise)).toBeInTheDocument()
    expect(submit()).toBeDisabled()
  })

  it('finds premises by number with their house, without a house select', async () => {
    const { calls } = mockApi(publicRoutes)
    const { user } = renderApp('/register')
    await toForm(user)
    const box = await screen.findByRole('combobox', { name: uk.register.apartment })
    expect(screen.queryByRole('combobox', { name: /Будинок/ })).not.toBeInTheDocument()
    await user.type(box, '12')
    expect(await screen.findByRole('option', { name: 'House A · кв. 12' }, { timeout: 2000 })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'House B · кв. 12' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'House A · кв. 120' })).toBeInTheDocument()
    expect(callsTo(calls, 'GET /register/premises').at(-1)?.query.get('q')).toBe('12')
  })

  it('names a community premise "Common"', async () => {
    mockApi(publicRoutes)
    const { user } = renderApp('/register')
    await toForm(user)
    await user.type(await screen.findByRole('combobox', { name: uk.register.apartment }), 'п')
    expect(await screen.findByRole('option', { name: 'Спільне · м/м П-1' }, { timeout: 2000 })).toBeInTheDocument()
  })

  it('keeps submit disabled until consent is given', async () => {
    mockApi(publicRoutes)
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
    expect(submit()).toBeDisabled()
  })

  it('shows field errors from the server', async () => {
    mockApi({
      ...publicRoutes,
      'POST /register': { status: 422, body: { error: { code: 'validation', fields: { phone: 'invalid', 'premises.0.premiseId': 'taken' } } } },
    })
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(submit())
    expect(await screen.findByText(uk.validation.invalid)).toBeInTheDocument()
    expect(screen.getByText(uk.validation.taken)).toBeInTheDocument()
    expect(screen.getByLabelText(uk.register.phone)).toHaveAccessibleDescription(uk.validation.invalid)
    expect(screen.getByLabelText(uk.register.firstName)).toHaveValue('Olena')
  })

  it('says try later when the queue is full', async () => {
    mockApi({ ...publicRoutes, 'POST /register': { status: 503, body: { error: { code: 'try_later' } } } })
    const { user } = renderApp('/register')
    await toForm(user)
    await fillForm(user)
    await user.click(submit())
    expect(await screen.findByText(uk.errors.try_later)).toBeInTheDocument()
  })

  it('starts in the bot on the web, with the form still there for people without Telegram', async () => {
    const { calls } = mockApi(publicRoutes)
    const { user } = renderApp('/register')
    const start = await screen.findByTestId('start-in-bot')
    expect(within(start).getByRole('link', { name: uk.register.openBot })).toHaveAttribute('href', 'https://t.me/test_bot')
    expect(screen.queryByLabelText(uk.register.phone)).not.toBeInTheDocument()
    await toForm(user)
    expect(await screen.findByLabelText(uk.register.phone)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /register')).toHaveLength(0)
  })

  it('asks again before the form without Telegram, and opens it only once they tick that they understand', async () => {
    mockApi(publicRoutes)
    const { user } = renderApp('/register')
    await user.click(await screen.findByRole('button', { name: uk.register.noTelegram }))
    let dialog = await screen.findByRole('dialog', { name: uk.register.without.title })
    expect(within(dialog).getByText(uk.register.without.login)).toBeInTheDocument()
    expect(within(dialog).getByRole('link', { name: uk.register.openBot })).toHaveAttribute('href', 'https://t.me/test_bot')
    expect(within(dialog).getByRole('button', { name: uk.register.without.continue })).toBeDisabled()
    await user.click(within(dialog).getByRole('checkbox', { name: uk.register.without.understand }))

    // Closed and opened again, it asks from the start.
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(screen.queryByLabelText(uk.register.phone)).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.register.noTelegram }))
    dialog = await screen.findByRole('dialog', { name: uk.register.without.title })
    expect(within(dialog).getByRole('button', { name: uk.register.without.continue })).toBeDisabled()
    await user.click(within(dialog).getByRole('checkbox', { name: uk.register.without.understand }))
    await user.click(within(dialog).getByRole('button', { name: uk.register.without.continue }))
    expect(await screen.findByLabelText(uk.register.phone)).toBeInTheDocument()
  })

  it('says registration is unavailable without houses', async () => {
    mockApi({ ...publicRoutes, 'GET /register/options': { body: { houses: [], statuses: [] } } })
    renderApp('/register')
    expect(await screen.findByText(uk.register.unavailable)).toBeInTheDocument()
  })

  describe('with a link from the bot', () => {
    const fillRest = async (user: User) => {
      await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
    }

    it('locks the phone from a valid token and sends the token', async () => {
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': { body: { phone: '+380500000011' } },
        'POST /register': { status: 202, body: { status: 'received' } },
      })
      const { user } = renderApp('/register#t=tok123')
      const phone = await screen.findByDisplayValue('+380500000011')
      expect(phone).toHaveAttribute('readonly')
      expect(screen.getByText(uk.register.phoneConfirmed)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register/prefill')[0]?.body).toEqual({ token: 'tok123' })
      await fillRest(user)
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneTitle)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ phone: '+380500000011', token: 'tok123' })
    })

    it('falls back on an invalid token', async () => {
      mockApi({ ...publicRoutes, 'POST /register/prefill': { status: 422, body: { error: { code: 'token_invalid' } } } })
      renderApp('/register#t=old')
      expect(await screen.findByText(uk.register.linkExpired)).toBeInTheDocument()
      expect(screen.getByRole('link', { name: uk.register.openBot })).toHaveAttribute('href', 'https://t.me/test_bot')
      expect(screen.getByLabelText(uk.register.phone)).not.toHaveAttribute('readonly')
    })

    it('falls back when the token is refused on submit', async () => {
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': { body: { phone: '+380500000011' } },
        'POST /register': { status: 422, body: { error: { code: 'token_invalid' } } },
      })
      const { user } = renderApp('/register#t=tok123')
      await screen.findByDisplayValue('+380500000011')
      await fillRest(user)
      await user.click(submit())
      expect(await screen.findByText(uk.register.linkExpired)).toBeInTheDocument()
      expect(screen.getByLabelText(uk.register.phone)).not.toHaveAttribute('readonly')
      expect(callsTo(calls, 'POST /register')).toHaveLength(1)
    })

    it('removes the token from the address bar', async () => {
      mockApi({ ...publicRoutes, 'POST /register/prefill': { body: { phone: '+380500000011' } } })
      renderApp('/register#t=tok123')
      await screen.findByDisplayValue('+380500000011')
      expect(currentLocation()).toBe('/register')
    })

    it('without a token does not call prefill', async () => {
      const { calls } = mockApi(publicRoutes)
      const { user } = renderApp('/register')
      await toForm(user)
      await screen.findByLabelText(uk.register.phone)
      expect(callsTo(calls, 'POST /register/prefill')).toHaveLength(0)
    })
  })

  describe('as a Telegram Mini App', () => {
    const launch = '#' + new URLSearchParams({ tgWebAppData: 'user=%7B%22id%22%3A2001%7D&hash=ab', tgWebAppVersion: '8.0' }).toString()
    const postEvent = vi.fn()
    beforeEach(() => {
      captureTelegramLaunch(launch)
      ;(window as unknown as { TelegramWebviewProxy: unknown }).TelegramWebviewProxy = { postEvent }
    })
    afterEach(() => {
      sessionStorage.clear()
      delete (window as unknown as { TelegramWebviewProxy?: unknown }).TelegramWebviewProxy
      postEvent.mockReset()
    })

    it('locks the phone the bot proved and sends the launch data, then closes', async () => {
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': { body: { phone: '+380500000011' } },
        'POST /register': { status: 202, body: { status: 'received' } },
      })
      const { user } = renderApp('/register')
      const phone = await screen.findByDisplayValue('+380500000011')
      expect(phone).toHaveAttribute('readonly')
      expect(callsTo(calls, 'POST /register/prefill')[0]?.body).toEqual({ initData: 'user=%7B%22id%22%3A2001%7D&hash=ab' })
      expect(postEvent).toHaveBeenCalledWith('web_app_ready', '{}')
      await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneTelegram)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ phone: '+380500000011', initData: 'user=%7B%22id%22%3A2001%7D&hash=ab' })
      await user.click(screen.getByRole('button', { name: uk.register.backToChat }))
      expect(postEvent).toHaveBeenCalledWith('web_app_close', '{}')
    })

    // Opened after the bot's link outlived its hour (K7, 2026-12-15): a number typed by hand would leave the
    // application without the Telegram account, so the person shares it from the form instead.
    it('asks to share the number again when the link ran out, and takes no typed number', async () => {
      let proven = false
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': () => (proven ? { body: { phone: '+380500000011' } } : { status: 422, body: { error: { code: 'token_invalid' } } }),
        'POST /register': { status: 202, body: { status: 'received' } },
      })
      const { user } = renderApp('/register')
      const box = await screen.findByTestId('share-phone')
      expect(screen.getByLabelText(uk.register.phone)).toHaveAttribute('readonly')
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      expect(postEvent).toHaveBeenCalledWith('web_app_request_phone', '{}')
      proven = true
      expect(await screen.findByDisplayValue('+380500000011', {}, { timeout: 4000 })).toHaveAttribute('readonly')
      await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneTelegram)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ initData: 'user=%7B%22id%22%3A2001%7D&hash=ab' })
    })

    it('asks to share the number again when the link runs out while the form is filled in', async () => {
      let fresh = false
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': { body: { phone: '+380500000011' } },
        'POST /register': () => (fresh ? { status: 202, body: { status: 'received' } } : { status: 422, body: { error: { code: 'token_invalid' } } }),
      })
      const { user } = renderApp('/register')
      await screen.findByDisplayValue('+380500000011')
      await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
      await user.click(submit())
      const box = await screen.findByTestId('share-phone')
      expect(screen.getByLabelText(uk.register.phone)).toHaveAttribute('readonly')
      fresh = true
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      await waitFor(() => expect(screen.queryByTestId('share-phone')).not.toBeInTheDocument(), { timeout: 4000 })
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneTelegram)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[1]?.body).toMatchObject({ initData: 'user=%7B%22id%22%3A2001%7D&hash=ab' })
    })
  })

  describe('opened from a join request (Guard Mode)', () => {
    const initData = 'user=%7B%22id%22%3A2002%7D&chat_join_request_query_id=q9&hash=ab'
    const postEvent = vi.fn()
    beforeEach(() => {
      captureTelegramLaunch('#' + new URLSearchParams({ tgWebAppData: initData, tgWebAppVersion: '10.1' }).toString())
      ;(window as unknown as { TelegramWebviewProxy: unknown }).TelegramWebviewProxy = { postEvent }
    })
    afterEach(() => {
      sessionStorage.clear()
      delete (window as unknown as { TelegramWebviewProxy?: unknown }).TelegramWebviewProxy
      postEvent.mockReset()
    })

    it('asks a stranger to share their number, then locks it once the bot has it', async () => {
      let proven = false
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': () => (proven ? { body: { phone: '+380500000012' } } : { status: 422, body: { error: { code: 'token_invalid' } } }),
        'POST /register': { status: 202, body: { status: 'received' } },
      })
      const { user } = renderApp('/register')
      const box = await screen.findByTestId('share-phone')
      expect(screen.queryByText(uk.register.linkExpiredTelegram)).not.toBeInTheDocument()
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      expect(postEvent).toHaveBeenCalledWith('web_app_request_phone', '{}')
      proven = true
      const phone = await screen.findByDisplayValue('+380500000012', {}, { timeout: 4000 })
      expect(phone).toHaveAttribute('readonly')
      expect(screen.queryByTestId('share-phone')).not.toBeInTheDocument()
      await user.type(screen.getByLabelText(uk.register.firstName), 'Ivan')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consent }))
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneJoin)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ initData })
    })

    // Telegram answers web_app_request_phone with phone_requested (core.telegram.org/api/web-events).
    const telegramSays = (status: string) =>
      act(() => (window as unknown as { Telegram: { WebView: { receiveEvent(n: string, d: unknown): void } } }).Telegram.WebView.receiveEvent('phone_requested', { status }))

    it('stops waiting when the person declines to share, and lets them try again', async () => {
      mockApi({ ...publicRoutes, 'POST /register/prefill': { status: 422, body: { error: { code: 'token_invalid' } } } })
      const { user } = renderApp('/register')
      const box = await screen.findByTestId('share-phone')
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      expect(screen.getByText(uk.register.sharePhoneWaiting)).toBeInTheDocument()
      telegramSays('cancelled')
      expect(await screen.findByText(uk.register.sharePhoneCancelled)).toBeInTheDocument()
      expect(screen.queryByText(uk.register.sharePhoneWaiting)).not.toBeInTheDocument()
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      expect(postEvent).toHaveBeenCalledTimes(4) // ready, expand, and two requests
      expect(screen.queryByText(uk.register.sharePhoneCancelled)).not.toBeInTheDocument()
    })

    it('asks for the number again as soon as Telegram says it was sent', async () => {
      let proven = false
      const { calls } = mockApi({
        ...publicRoutes,
        'POST /register/prefill': () => (proven ? { body: { phone: '+380500000012' } } : { status: 422, body: { error: { code: 'token_invalid' } } }),
      })
      const { user } = renderApp('/register')
      const box = await screen.findByTestId('share-phone')
      await user.click(within(box).getByRole('button', { name: uk.register.sharePhone }))
      const before = callsTo(calls, 'POST /register/prefill').length
      proven = true
      telegramSays('sent')
      expect(await screen.findByDisplayValue('+380500000012', {}, { timeout: 1000 })).toHaveAttribute('readonly')
      expect(callsTo(calls, 'POST /register/prefill').length).toBeGreaterThan(before)
    })
  })

  describe('with consent rules', () => {
    const consent = { needed: true, documentId: 41, version: 2, lang: 'uk', html: '<p>Я даю згоду ОСББ</p>', minAge: 14, policyUrl: '/p/privacy' }

    it('shows the consent text and sends which one was agreed to', async () => {
      const { calls } = mockApi({
        ...publicRoutes,
        'GET /privacy/registration': { body: consent },
        'POST /register': { status: 202, body: { status: 'received' } },
      })
      const { user } = renderApp('/register')
      await toForm(user)
      await user.type(await screen.findByLabelText(uk.register.phone), '+380500000002')
      await user.type(screen.getByLabelText(uk.register.firstName), 'Olena')
      await user.type(screen.getByLabelText(uk.register.lastName), 'Test')
      await pickPremise(user, uk.register.apartment, '12', 'House A · кв. 12')
      await choose(user, uk.register.status, 'Власник')
      expect(screen.getByText('Я даю згоду ОСББ')).toBeInTheDocument()
      expect(screen.getByRole('link', { name: uk.register.policy })).toHaveAttribute('href', '/p/privacy')
      await user.click(screen.getByRole('checkbox', { name: uk.register.consentAgree }))
      expect(submit()).toBeDisabled()
      await user.click(screen.getByRole('checkbox', { name: uk.register.age.replace('{{age}}', '14') }))
      await user.click(submit())
      expect(await screen.findByText(uk.register.doneTitle)).toBeInTheDocument()
      expect(callsTo(calls, 'POST /register')[0]?.body).toMatchObject({ consent: true, consentDocumentId: 41, ageConfirmed: true })
    })
  })
})
