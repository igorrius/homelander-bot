import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const row = {
  id: 7, phone: '+380 50 ••• ••67', premise: { id: 3, houseName: 'House A', number: '478', type: 'apartment', entranceNumber: null, entranceName: '' },
  statusNames: { uk: 'Власник', en: 'Owner' }, note: 'сусід', state: 'registered', user: { id: 5, firstName: 'Olena', lastName: 'Test', status: 'active' },
  createdAt: '2026-12-10T10:00:00Z',
}
const counts = { waiting: 4, review: 1, registered: 1, rejected: 0, disabled: 0 }
const checked = { dryRun: true, added: 2, duplicates: 0, existing: 0, errors: 1, approved: 1,
  lines: [{ line: 3, phone: '', premise: '12', outcome: 'error', errors: { phone: 'invalid' } }] }
const routes = {
  ...adminRoutes,
  'GET /admin/resident-list': { body: { items: [row], total: 1, counts } },
  'POST /admin/resident-list/import': (req: { query: URLSearchParams }) =>
    ({ body: { ...checked, dryRun: req.query.get('dryRun') === 'true' } }),
  'POST /admin/resident-list/delete': { body: { deleted: 1 } },
}

describe('ResidentListPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows masked numbers with their state and person', async () => {
    mockApi(routes)
    renderApp('/admin/applications/auto-approve')
    expect(await screen.findByText('+380 50 ••• ••67')).toBeInTheDocument()
    expect(screen.getByText(/House A/)).toBeInTheDocument()
    expect(screen.getByText('Власник')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Olena Test' })).toHaveAttribute('href', '/admin/users/5')
    expect(screen.getAllByText(uk.admin.residentList.states.registered).length).toBeGreaterThan(0)
  })

  it('checks pasted cells first, then saves them', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications/auto-approve')
    await user.click(await screen.findByRole('button', { name: uk.admin.residentList.add }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText(uk.admin.residentList.paste), 'Телефон;Квартира{enter}0501234567;478')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.residentList.check.run }))
    const check = await within(dialog).findByTestId('list-check')
    expect(check).toHaveTextContent('Буде додано: 2.')
    expect(within(check).getByText(uk.admin.residentList.reasons.phone.invalid)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/resident-list/import')[0].query.get('dryRun')).toBe('true')
    await user.click(within(dialog).getByRole('button', { name: uk.admin.residentList.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/resident-list/import')).toHaveLength(2))
    expect(callsTo(calls, 'POST /admin/resident-list/import')[1].query.get('dryRun')).toBeNull()
    expect(await screen.findByTestId('list-done')).toHaveTextContent('Схвалено заявок: 1.')
  })

  it('lives under Applications, not in the menu', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/applications')
    await user.click(await screen.findByRole('link', { name: uk.admin.residentList.open }))
    expect(await screen.findByRole('heading', { name: uk.admin.residentList.title })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: uk.admin.residentList.title })).toBeNull()
  })

  it('filters by state', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications/auto-approve')
    await user.click(await screen.findByRole('tab', { name: new RegExp(uk.admin.residentList.states.waiting) }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/resident-list').at(-1)?.query.get('state')).toBe('waiting'))
  })

  it('deletes a row after confirmation', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/applications/auto-approve')
    await user.click(await screen.findByRole('button', { name: uk.admin.residentList.delete }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/resident-list/delete')[0]?.body).toEqual({ ids: [7] }))
  })
})
