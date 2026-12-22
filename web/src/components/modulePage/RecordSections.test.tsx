import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyPage, PageContent } from '../../api/modulePages'
import { i18n } from '../../i18n'
import { callsTo, mockApi } from '../../test/api'
import { renderWithProviders } from '../../test/render'
import { usePremise } from '../../api/stock'
import { OverviewModuleCards, RecordSections } from './RecordSections'

/** The card's own data, as the premise card reads it. */
function Card() {
  usePremise(37)
  return <RecordSections surface="premise" record={37} />
}

const register: MyPage = { module: 'register', moduleName: { en: 'Register' }, name: 'register', title: { en: 'State register' },
  icon: 'file-certificate', surfaces: ['premise'], adminGroup: 'affairs', card: false }
const journal: MyPage = { module: 'board', moduleName: { en: 'Board' }, name: 'journal', title: { en: 'Journal' }, icon: 'gavel',
  surfaces: ['admin', 'owner'], adminGroup: 'affairs', card: false }

const content: PageContent = {
  badge: { text: 'Mismatches: 1', tone: 'warning' },
  blocks: [
    { type: 'table', columns: [{ key: 'no', label: 'Record' }], rows: [{ cells: { no: '54009688' }, buttons: [{ label: 'Save number', call: 'save', arg: '2' }] }] },
  ],
}

describe('module sections on record cards', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en')
  })

  it('draws the pages of this card kind with the record and sends it with a call', async () => {
    const { calls } = mockApi({
      'GET /me/pages': { body: [register, journal] },
      'GET /me/pages/register/register': { body: content },
      'POST /me/pages/register/register/call': { body: { ok: true, text: 'Saved' } },
      'GET /admin/premises/37': { body: { premise: { id: 37 }, residents: [] } },
    })
    renderWithProviders(<Card />)
    const section = await screen.findByTestId('record-section-register-register')
    expect(within(section).getByRole('heading', { name: 'State register' })).toBeInTheDocument()
    expect(await within(section).findByText('Mismatches: 1')).toBeInTheDocument()
    expect(await within(section).findByText('54009688')).toBeInTheDocument()
    // Only pages on this kind of card: the owner-card page is not drawn here.
    expect(screen.queryByTestId('record-section-board-journal')).not.toBeInTheDocument()
    const open = callsTo(calls, 'GET /me/pages/register/register')[0]
    expect(open.query.get('surface')).toBe('premise')
    expect(open.query.get('record')).toBe('37')

    await userEvent.click(within(section).getByRole('button', { name: 'Save number' }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/pages/register/register/call')).toHaveLength(1))
    expect(callsTo(calls, 'POST /me/pages/register/register/call')[0].body).toMatchObject({ call: 'save', arg: '2', surface: 'premise', record: 37 })
    expect(await screen.findByText('Saved')).toBeInTheDocument()
    // The module may have changed what the card shows, so the card's own data is read again.
    await waitFor(() => expect(callsTo(calls, 'GET /admin/premises/37')).toHaveLength(2))
  })

  it('draws the cards of the Overview without a record, with a link to the whole page', async () => {
    const power: MyPage = { ...journal, module: 'power', name: 'now', title: { en: 'Power' }, surfaces: ['admin', 'overview'] }
    const { calls } = mockApi({
      'GET /me/pages': { body: [register, journal, power] },
      'GET /me/pages/power/now': { body: { blocks: [{ type: 'text', text: 'The power is on' }] } },
    })
    renderWithProviders(<OverviewModuleCards />)
    const card = await screen.findByTestId('record-section-power-now')
    expect(await within(card).findByText('The power is on')).toBeInTheDocument()
    expect(within(card).getByRole('link')).toHaveAttribute('href', '/admin/m/power/now')
    const open = callsTo(calls, 'GET /me/pages/power/now')[0]
    expect(open.query.get('surface')).toBe('overview')
    expect(open.query.has('record')).toBe(false)
    expect(screen.queryByTestId('record-section-register-register')).not.toBeInTheDocument()
  })

  it('draws nothing when no module adds a section', async () => {
    const { calls } = mockApi({ 'GET /me/pages': { body: [journal] } })
    renderWithProviders(<RecordSections surface="premise" record={37} />)
    await waitFor(() => expect(callsTo(calls, 'GET /me/pages')).toHaveLength(1))
    expect(screen.queryByTestId('record-sections-premise')).not.toBeInTheDocument()
  })
})
