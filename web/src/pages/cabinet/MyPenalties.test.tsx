import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyPenalty } from '../../api/myPenalties'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const recent = new Date(Date.now() - 2 * 24 * 3600 * 1000).toISOString()
const mine = (over: Partial<MyPenalty> = {}): MyPenalty => ({
  id: 7, kind: 'mute', state: 'active', annulled: false, chats: [{ title: 'Our yard', state: 'active', endsAt: null }],
  startsAt: recent, endsAt: null, rule: { anchor: '3.1', text: 'No insults', title: 'Rules', url: 'https://example.com/p/rules?v=2#3.1' },
  note: 'rude', appeal: null, appealable: true, appealUntil: null, ...over,
})
const on = { ...residentRoutes, 'GET /modules': { body: [{ code: 'penalties', nav: [] }] } }

describe('Cabinet penalties', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('submits an appeal', async () => {
    let item = mine()
    const { calls } = mockApi({ ...on, 'GET /me/penalties': () => ({ body: { items: [item] } }),
      'POST /me/penalties/7/appeal': (req) => {
        item = mine({ appealable: false, appeal: { state: 'open', text: (req.body as { text: string }).text, answer: '', createdAt: recent, decidedAt: null } })
        return { status: 201, body: item }
      } })
    const { user } = renderApp('/my/penalties')
    expect(await screen.findByText(/Our yard/)).toBeInTheDocument()
    expect(screen.getByText(/No insults/)).toBeInTheDocument()
    expect(screen.getByText(uk.cabinet.penalties.untilActive)).toBeInTheDocument()
    await user.type(screen.getByRole('textbox', { name: uk.cabinet.penalties.appeal.label }), 'It was a joke')
    await user.click(screen.getByRole('button', { name: uk.cabinet.penalties.appeal.submit }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/penalties/7/appeal')).toHaveLength(1))
    expect(callsTo(calls, 'POST /me/penalties/7/appeal')[0].body).toEqual({ text: 'It was a joke' })
    expect(await screen.findByText(uk.cabinet.penalties.appeal.open)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.cabinet.penalties.appeal.submit })).not.toBeInTheDocument()
  })

  it('says when the penalty can no longer be appealed', async () => {
    mockApi({ ...on, 'GET /me/penalties': { body: { items: [mine()] } },
      'POST /me/penalties/7/appeal': { status: 409, body: { error: { code: 'not_appealable' } } } })
    const { user } = renderApp('/my/penalties')
    await user.type(await screen.findByRole('textbox', { name: uk.cabinet.penalties.appeal.label }), 'Please')
    await user.click(screen.getByRole('button', { name: uk.cabinet.penalties.appeal.submit }))
    expect(await screen.findByText(uk.cabinet.penalties.appeal.notAppealable)).toBeInTheDocument()
  })

  it('shows a rejected appeal with the answer and no form', async () => {
    mockApi({ ...on, 'GET /me/penalties': { body: { items: [mine({ appealable: false,
      appeal: { state: 'rejected', text: 'x', answer: 'Rules are rules', createdAt: recent, decidedAt: recent } })] } } })
    renderApp('/my/penalties')
    expect(await screen.findByText(/Rules are rules/)).toBeInTheDocument()
    expect(screen.getByText(uk.cabinet.penalties.appeal.rejected)).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
  })

  it('says when there are no penalties', async () => {
    mockApi({ ...on, 'GET /me/penalties': { body: { items: [] } } })
    renderApp('/my/penalties')
    expect(await screen.findByText(uk.cabinet.penalties.empty)).toBeInTheDocument()
  })

  it('shows the home card with the latest penalty and a link', async () => {
    mockApi({ ...on, 'GET /me/penalties': { body: { items: [mine()] } } })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('cabinet-penalties')
    expect(within(card).getByText(/Our yard/)).toBeInTheDocument()
    await user.click(within(card).getByRole('link', { name: uk.cabinet.penalties.open }))
    await waitFor(() => expect(currentLocation()).toBe('/my/penalties'))
  })

  it('has no home card while the module is off', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /me/penalties': { body: { items: [mine()] } } })
    renderApp('/my')
    await screen.findByRole('heading', { name: uk.cabinet.myHome.title })
    expect(screen.queryByTestId('cabinet-penalties')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /me/penalties')).toHaveLength(0)
  })
})
