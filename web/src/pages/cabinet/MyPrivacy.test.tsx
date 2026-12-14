import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyConsent } from '../../api/consents'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const consent = (over: Partial<MyConsent> = {}): MyConsent => ({
  purpose: 'users.account', category: 'account', title: 'Участь у громаді', description: 'Щоб ви були учасником.', data: ['ім’я', 'телефон'],
  optional: false, given: false, renewal: false, last: null, documentId: 3, version: 1, html: '<p>Я погоджуюсь бути учасником.</p>', ...over,
})

const given = { id: 1, purpose: 'projects.contributions', action: 'given' as const, documentId: 8, target: '', via: 'bot' as const, byUser: null, evidence: {},
  at: '2026-12-01T10:00:00Z' }

describe('My data and consents', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists the consents, gives a missing one and withdraws a given one', async () => {
    const money = consent({ purpose: 'projects.contributions', title: 'Облік внесків', given: true, last: given, documentId: 8 })
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/consents': { body: { consents: [consent(), money], history: [given], policyUrl: '/p/privacy' } },
      'GET /me/consents/users.account': { body: consent() },
      'POST /me/consents': { status: 201, body: {} },
      'DELETE /me/consents/projects.contributions': { status: 204 },
    })
    const { user } = renderApp('/my/privacy')
    const account = await screen.findByTestId('consent-users.account')
    expect(within(account).getByText(uk.myPrivacy.state.none)).toBeInTheDocument()
    expect(within(screen.getByTestId('consent-projects.contributions')).getByText(uk.myPrivacy.state.given)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: new RegExp(uk.myPrivacy.export) })).toHaveAttribute('href', '/api/v1/me/export')
    // API tokens live here, at the bottom: a feature for the few.
    expect(screen.getByRole('link', { name: uk.myTokens.title })).toHaveAttribute('href', '/my/tokens')

    await user.click(within(account).getByRole('button', { name: uk.myPrivacy.agree }))
    const dialog = await screen.findByTestId('consent-dialog')
    expect(await within(dialog).findByText('Я погоджуюсь бути учасником.')).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.consent.agree }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/consents')[0]?.body).toEqual({ purpose: 'users.account', documentId: 3 }))

    await user.click(within(screen.getByTestId('consent-projects.contributions')).getByRole('button', { name: uk.myPrivacy.withdraw }))
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /me/consents/projects.contributions')).toHaveLength(1))
  })

  it('reminds a member without the membership consent on the cabinet home', async () => {
    mockApi({ ...residentRoutes, 'GET /me/consents/users.account': { body: consent() } })
    renderApp('/my')
    const reminder = await screen.findByTestId('consent-reminder')
    expect(reminder).toHaveTextContent(uk.myPrivacy.reminder.title)
    expect(within(reminder).getByRole('link', { name: uk.myPrivacy.title })).toHaveAttribute('href', '/my/privacy')
  })
  it('asks the admins to erase the data and takes the request back', async () => {
    let requested: string | null = null
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/consents': () => ({ body: { consents: [], history: [], policyUrl: '/p/privacy', eraseRequestedAt: requested } }),
      'POST /me/erase-request': () => { requested = '2026-12-12T10:00:00Z'; return { status: 204 } },
      'DELETE /me/erase-request': () => { requested = null; return { status: 204 } },
    })
    const { user } = renderApp('/my/privacy')
    const card = await screen.findByTestId('erase-card')
    await user.click(within(card).getByRole('button', { name: uk.myPrivacy.erase.ask }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await user.click(await within(card).findByRole('button', { name: uk.myPrivacy.erase.cancel }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /me/erase-request')).toHaveLength(1))
    expect(callsTo(calls, 'POST /me/erase-request')).toHaveLength(1)
    expect(await within(card).findByRole('button', { name: uk.myPrivacy.erase.ask })).toBeInTheDocument()
  })
})
