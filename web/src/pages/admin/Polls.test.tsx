import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { admin, adminPoll, adminRoutes, chat, feedModule, labels, pollsModule, yard } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [feedModule(), pollsModule()] },
  'GET /admin/chats': { body: [chat(), yard] },
  'GET /admin/labels': { body: labels },
  'GET /admin/polls': { body: { items: [adminPoll()], total: 1 } },
  'GET /admin/polls/7': { body: adminPoll() },
  'GET /admin/polls/7/ballots': {
    body: {
      total: 1,
      items: [{ unit: 'h1a3', houseName: '1', apartment: 3, person: '', options: [1], castBy: { id: 5, name: 'Olena K' }, castAt: '2026-12-01T16:40:00Z',
        via: 'telegram', history: [
          { from: [], to: [0], by: { id: 4, name: 'Taras K' }, via: 'telegram', at: '2026-12-01T10:00:00Z' },
          { from: [0], to: [1], by: { id: 5, name: 'Olena K' }, via: 'telegram', at: '2026-12-01T16:40:00Z' },
        ] }],
    },
  },
}

describe('Polls in the admin panel', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists polls under Community and opens one', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/polls')
    const nav = await screen.findByRole('navigation')
    expect(await within(nav).findByRole('link', { name: uk.admin.nav.polls })).toHaveAttribute('href', '/admin/modules/polls')
    await user.click(await screen.findByRole('link', { name: 'Cameras in the yard?' }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/polls/7'))
  })

  const qItem = { id: 4, title: 'Parking census', audience: 'premise', state: 'open', stats: { audience: 10, submitted: 4, drafts: 0 }, createdAt: '2026-12-07T10:00:00Z', closedAt: null, endsAt: null, createdBy: null }
  const viewer = (...permissions: string[]) => ({ ...routes, 'GET /me': { body: { ...admin, permissions, roles: [{ id: 2, key: 'r', name: 'R' }] } },
    'GET /admin/questionnaires': { body: { items: [qItem], total: 1 } } })

  it('shows a questionnaires-only viewer the entry and the advanced polls, no simple polls', async () => {
    const { calls } = mockApi(viewer('questionnaires.manage', 'staff'))
    renderApp('/admin/modules/questionnaires')
    const nav = await screen.findByRole('navigation')
    expect(await within(nav).findByRole('link', { name: uk.admin.nav.polls })).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Parking census' })).toBeInTheDocument()
    expect(currentLocation()).toBe('/admin/modules/polls')
    expect(screen.queryByRole('link', { name: 'Cameras in the yard?' })).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/polls')).toHaveLength(0)
  })

  it('shows a results-only viewer no advanced polls', async () => {
    const { calls } = mockApi(viewer('polls.results.view', 'staff'))
    renderApp('/admin/modules/polls')
    expect(await screen.findByRole('link', { name: 'Cameras in the yard?' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Parking census' })).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/questionnaires')).toHaveLength(0)
  })

  it('creates a standard For/Against poll with every status ticked', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/polls': { status: 201, body: adminPoll({ id: 9, state: 'draft', result: null }) },
      'GET /admin/polls/9': { body: adminPoll({ id: 9, state: 'draft', result: null }) } })
    const { user } = renderApp('/admin/modules/polls/new')
    const question = await screen.findByLabelText(new RegExp(uk.admin.polls.form.question))
    await user.type(question, 'Battery for the lift?')
    // The standard answers are shown, with no "abstain".
    expect(screen.getByText(uk.admin.polls.form.standardAnswers)).toBeInTheDocument()
    expect(screen.queryByText(/утрима/i)).not.toBeInTheDocument()
    for (const s of ['Власник', 'Орендар']) expect(screen.getByRole('checkbox', { name: s })).toBeChecked()
    await user.type(screen.getByLabelText(new RegExp(uk.admin.polls.form.endsAt)), '10.12.2026 20:00')
    await user.click(screen.getByRole('button', { name: uk.admin.polls.form.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/polls')).toHaveLength(1))
    const body = callsTo(calls, 'POST /admin/polls')[0].body as Record<string, unknown>
    expect(body).toMatchObject({ question: 'Battery for the lift?', standard: true, count: 'apartment', statusIds: [1, 2] })
    expect(new Date(body.endsAt as string).getTime()).toBe(new Date('2026-12-10T20:00').getTime())
    await waitFor(() => expect(currentLocation()).toBe('/admin/modules/polls/9'))
  })

  it('limits a poll to entrances next to houses', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/polls': { status: 201, body: adminPoll({ id: 9, state: 'draft', result: null }) },
      'GET /admin/polls/9': { body: adminPoll({ id: 9, state: 'draft', result: null }) },
      'GET /admin/entrances': { body: [{ id: 3, houseId: 2, houseName: 'House B', number: 2, name: '', premises: 9 }] } })
    const { user } = renderApp('/admin/modules/polls/new')
    await user.type(await screen.findByLabelText(new RegExp(uk.admin.polls.form.question)), 'Paint the hall?')
    await user.type(screen.getByLabelText(new RegExp(uk.admin.polls.form.endsAt)), '10.12.2026 20:00')
    const field = await screen.findByRole('combobox', { name: uk.admin.polls.form.entrances })
    await user.click(field)
    await user.click(await screen.findByRole('option', { name: "House B · під'їзд 2" }))
    await user.click(screen.getByRole('button', { name: uk.admin.polls.form.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/polls')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/polls')[0].body).toMatchObject({ houseIds: [], entranceIds: [3] })
  }, 20000)

  it('shows an open poll: turnout, results, ballots with history, CSV', async () => {
    mockApi(routes)
    renderApp('/admin/modules/polls/7')
    expect(await screen.findByRole('heading', { name: 'Cameras in the yard?' })).toBeInTheDocument()
    expect(screen.getByTestId('poll-turnout')).toHaveTextContent('4 / 10')
    const ballots = await screen.findByTestId('poll-ballots')
    expect(within(ballots).getByText('Olena K')).toBeInTheDocument()
    expect(within(ballots).getByRole('cell', { name: 'Проти' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: uk.admin.polls.page.exportCsv })).toHaveAttribute('href', '/api/v1/admin/polls/7/export.csv')
    // Options are frozen once open: no option inputs.
    expect(screen.queryByLabelText(new RegExp(uk.admin.polls.form.question))).not.toBeInTheDocument()
  })

  it('copies the poll\'s bot link to share it', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/polls/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.polls.share.button }))
    await user.click(await screen.findByRole('menuitem', { name: uk.admin.polls.share.bot }))
    await waitFor(async () => expect(await navigator.clipboard.readText()).toBe('https://t.me/test_bot?start=poll_7'))
  })

  it('copies a poll\'s cabinet link right from the list', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/modules/polls?tab=open')
    const row = await screen.findByTestId('poll-7')
    await user.click(within(row).getByRole('button', { name: uk.admin.polls.share.button }))
    await user.click(await screen.findByRole('menuitem', { name: uk.admin.polls.share.cabinet }))
    await waitFor(async () => expect(await navigator.clipboard.readText()).toBe(window.location.origin + '/my/polls/7'))
  })

  it('moves an open poll\'s end, shown and typed as dd.mm.yyyy hh:mm', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/polls/7': (req) => ({ body: { ...adminPoll(), ...(req.body as object) } }) })
    const { user } = renderApp('/admin/modules/polls/7')
    const field = await screen.findByRole('textbox', { name: uk.admin.polls.page.extend })
    const shown = new Date('2026-12-05T18:00:00Z')
    const p2 = (n: number) => String(n).padStart(2, '0')
    expect(field).toHaveValue(`${p2(shown.getDate())}.${p2(shown.getMonth() + 1)}.${shown.getFullYear()} ${p2(shown.getHours())}:${p2(shown.getMinutes())}`)
    await user.clear(field)
    await user.type(field, '07.12.2026 21:30')
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/polls/7')).toHaveLength(1))
    const body = callsTo(calls, 'PATCH /admin/polls/7')[0].body as Record<string, unknown>
    expect(body.endsAt).toBe(new Date('2026-12-07T21:30').toISOString())
  })

  it('cancels an open poll only with a reason', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/polls/7/cancel': { body: adminPoll({ state: 'cancelled', cancelReason: 'Wrong date' }) } })
    const { user } = renderApp('/admin/modules/polls/7')
    await user.click(await screen.findByRole('button', { name: uk.admin.polls.page.cancel }))
    const dialog = await screen.findByRole('dialog')
    const confirm = within(dialog).getByRole('button', { name: uk.admin.polls.page.cancelConfirm })
    expect(confirm).toBeDisabled()
    await user.type(within(dialog).getByLabelText(uk.admin.polls.page.cancelReason), 'Wrong date')
    await user.click(confirm)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/polls/7/cancel')[0]?.body).toEqual({ reason: 'Wrong date' }))
  })

  it('pages and filters the votes on the server', async () => {
    const many = Array.from({ length: 50 }, (_, i) => ({ unit: `h1a${i + 1}`, houseId: 1, houseName: '1', apartment: i + 1, person: '', options: [i % 2],
      castBy: { id: i + 10, name: `Person ${i + 1}` }, castAt: '2026-12-01T10:00:00Z', via: 'telegram', history: [] }))
    const { calls } = mockApi({ ...routes, 'GET /admin/polls/7/ballots': { body: { items: many, total: 120 } } })
    const { user } = renderApp('/admin/modules/polls/7')
    const ballots = await screen.findByTestId('poll-ballots')
    expect(await within(ballots).findByText('Person 50')).toBeInTheDocument()
    expect(within(ballots).getByText(/50 \/ 120/)).toBeInTheDocument()
    await user.click(within(ballots).getByRole('button', { name: '2' }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/polls/7/ballots').some((c) => c.query.get('page') === '2')).toBe(true))
    await user.type(within(ballots).getByRole('textbox', { name: uk.admin.polls.page.search }), '81')
    await waitFor(() => {
      const last = callsTo(calls, 'GET /admin/polls/7/ballots').at(-1)!
      expect(last.query.get('q')).toBe('81')
      expect(last.query.get('page')).toBe('1')
    })
  })
})
