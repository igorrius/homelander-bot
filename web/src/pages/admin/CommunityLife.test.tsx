import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import type { CommunityLife } from '../../api/communityLife'
import { niceTop } from '../../lib/dayChart'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const tx = uk.admin.overview.life
const days = [{ day: '2026-12-21', n: 3 }, { day: '2026-12-22', n: 5 }]
const none: CommunityLife = { registration: null, chats: null, vehicles: null, requests: null }
const full: CommunityLife = {
  registration: { apartments: true, premises: 40, covered: 10, week: 2, days, sections: [{ name: 'Entrance 2', done: 1, of: 20 }, { name: 'Entrance 1', done: 9, of: 20 }], sectionsTotal: 2 },
  chats: { week: 8, days, topics: [{ name: 'Parking', n: 6 }], other: 2, writers: 4, unregistered: 1 },
  vehicles: { cars: 20, owners: 17, days, calls: 3, answered: 2, declined: 0, expired: 1 },
  requests: { open: 6, unassigned: 2, overdue: 1, weeks: days, medianCloseHours: 72 },
}

describe('CommunityLife', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows a card for each part, linked to its page', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/community/life': { body: full } })
    renderApp('/admin')
    const reg = within(await screen.findByTestId('life-registration'))
    expect(reg.getByText('+2')).toBeInTheDocument()
    expect(reg.getByText(/10 з 40/)).toBeInTheDocument()
    expect(reg.getByText('5%')).toBeInTheDocument()
    expect(reg.getByRole('link')).toHaveAttribute('href', '/admin/stock/reports')
    const chats = within(screen.getByTestId('life-chats'))
    expect(chats.getByText('Parking')).toBeInTheDocument()
    expect(chats.getByText(tx.chats.other)).toBeInTheDocument()
    const cars = within(screen.getByTestId('life-vehicles'))
    expect(cars.getByText(tx.vehicles.answered)).toBeInTheDocument()
    expect(cars.queryByText(tx.vehicles.declined)).toBeNull() // none: left out
    const reqs = within(screen.getByTestId('life-requests'))
    expect(reqs.getByText('Зазвичай закривають за 3 дн.')).toBeInTheDocument()
  })

  it('leaves out the parts with nothing in them, and the whole block when all are empty', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/community/life': { body: { ...none, vehicles: { ...full.vehicles, calls: 0, answered: 0, expired: 0 } } } })
    const { unmount } = renderApp('/admin')
    const cars = within(await screen.findByTestId('life-vehicles'))
    expect(cars.queryByText(/Виклики власника/)).toBeNull()
    expect(screen.queryByTestId('life-chats')).toBeNull()
    unmount()
    const { calls } = mockApi(adminRoutes)
    renderApp('/admin')
    await screen.findByText(uk.admin.overview.attention.none)
    await waitFor(() => expect(JSON.stringify(calls)).toContain('/admin/community/life'))
    expect(screen.queryByText(tx.title)).toBeNull()
  })

  it('lists who writes without being registered', async () => {
    mockApi({
      ...adminRoutes,
      'GET /admin/community/life': { body: full },
      'GET /admin/chats': { body: [{ id: 3, title: 'Yard' }] },
      'GET /admin/community/unregistered': { body: [{ name: 'Stranger', username: 'stranger', chatIds: [3], lastSeenAt: '2026-12-22T10:00:00Z' }] },
    })
    renderApp('/admin')
    await userEvent.click(await screen.findByRole('button', { name: tx.chats.who }))
    const dialog = within(await screen.findByRole('dialog'))
    expect(await dialog.findByText('Stranger')).toBeInTheDocument()
    expect(dialog.getByRole('link', { name: '@stranger' })).toHaveAttribute('href', 'https://t.me/stranger')
    expect(await dialog.findByText(/Yard/)).toBeInTheDocument()
  })

  it('rounds the top of the scale up', () => {
    expect([0, 2, 3, 5, 9, 41, 188, 213].map(niceTop)).toEqual([2, 2, 4, 6, 10, 50, 200, 300])
  })
})
