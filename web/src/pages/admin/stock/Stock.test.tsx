import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { ApplyPlan, StockView } from '../../../api/stock'
import type { Entrance, Premise, PremiseRule } from '../../../api/types'
import { callsTo, mockApi } from '../../../test/api'
import { admin, adminRoutes, adminUser, houses, premiseOf, resident } from '../../../test/fixtures'
import { currentLocation, renderApp } from '../../../test/render'
import { choose } from '../../../test/select'
import { entranceLabel } from '../../../lib/premises'

// House A: parking on −1, two apartments on floor 1, 1000 added by hand on floor 3, a migrated 99 without a floor.
const noEntrances = { entranceFrom: null, entranceTo: null, exceptions: [] }
const rules: PremiseRule[] = [{ id: 5, floorFrom: 1, floorTo: 1, perFloor: 2, type: 'apartment', prefix: '', start: 1, ...noEntrances }]
const premises: Premise[] = [
  premiseOf({ id: 31, houseId: 1, houseName: 'House A', number: 'П-1', type: 'parking' }, { floor: -1, origin: 'manual' }),
  premiseOf({ id: 1, houseId: 1, houseName: 'House A', number: '1', type: 'apartment' }, { floor: 1, origin: 'rule', ruleId: 5, residents: 2 }),
  premiseOf({ id: 2, houseId: 1, houseName: 'House A', number: '2', type: 'apartment' }, { floor: 1, origin: 'rule', ruleId: 5 }),
  premiseOf({ id: 3, houseId: 1, houseName: 'House A', number: '1000', type: 'apartment' }, { floor: 3, origin: 'manual' }),
  premiseOf({ id: 4, houseId: 1, houseName: 'House A', number: '99', type: 'apartment' }),
]
const stock: StockView = { house: houses[0], rules, premises, entrances: [] }
const routes = {
  ...adminRoutes,
  'GET /admin/stock/1': { body: stock },
  'GET /admin/stock/common': { body: { house: null, rules: [], premises: [], entrances: [] } },
}
const cell = (label: string, count: number) => i18n.t('admin.stock.cell', { label, count })

// House B: entrances 1 and 2 ("Секція Б", empty), flats 1–2 in entrance 1, 3 in no entrance, all on floor 1.
const entrances: Entrance[] = [
  { id: 7, houseId: 2, number: 1, name: '', premises: 2 },
  { id: 8, houseId: 2, number: 2, name: 'Секція Б', premises: 0 },
]
const inB = (id: number, number: string, entrance: Entrance | null) =>
  premiseOf({ id, houseId: 2, houseName: 'House B', number, type: 'apartment' },
    { floor: 1, origin: 'rule', entranceId: entrance?.id ?? null, entranceNumber: entrance?.number ?? null, entranceName: entrance?.name ?? '' })
const stockB: StockView = { house: houses[1], rules: [], entrances,
  premises: [inB(51, '1', entrances[0]), inB(52, '2', entrances[0]), inB(53, '3', null)] }

describe('Housing stock', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('opens the first house and lists the houses and "Common" as chips', async () => {
    mockApi(routes)
    renderApp('/admin/stock')
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/1'))
    expect(await screen.findByRole('radio', { name: 'House A' })).toBeChecked()
    expect(screen.getByRole('radio', { name: 'House B' })).not.toBeChecked()
    expect(screen.getByRole('radio', { name: uk.premise.common })).toBeInTheDocument()
  })

  it('draws floors top first, a row without a floor, and marks hand-made premises', async () => {
    mockApi(routes)
    renderApp('/admin/stock/1')
    const grid = await screen.findByRole('grid', { name: uk.admin.stock.grid })
    const floors = within(grid).getAllByRole('rowheader').map((r) => r.textContent)
    expect(floors).toEqual(['Поверх 4', 'Поверх 3', 'Поверх 2', 'Поверх 1', 'Поверх -1'])
    expect(screen.getByRole('group', { name: uk.admin.stock.noFloor })).toHaveTextContent('99')
    expect(screen.getByRole('button', { name: cell('кв. 1000', 0) }).className).toMatch(/manual/)
    expect(screen.getByRole('button', { name: cell('кв. 1', 2) }).className).not.toMatch(/manual/)
  })

  it('edits a premise in a popover anchored to its cell', async () => {
    const { calls } = mockApi({ ...routes, 'PATCH /admin/premises/2': { body: { premise: premises[2], residents: [] } } })
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: cell('кв. 2', 0) }))
    const popover = await screen.findByTestId('premise-popover')
    expect(within(popover).getByLabelText(uk.admin.stock.number)).toHaveValue('2')
    expect(within(popover).getByRole('link', { name: uk.admin.stock.card })).toHaveAttribute('href', '/admin/premises/2')
    const number = within(popover).getByLabelText(uk.admin.stock.number)
    await user.clear(number)
    await user.type(number, '1')
    expect(within(popover).getByText(uk.admin.stock.numberTaken)).toBeInTheDocument()
    expect(within(popover).getByRole('button', { name: uk.common.save })).toBeDisabled()
    await user.type(number, 'а')
    await user.click(within(popover).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/premises/2')[0]?.body).toEqual({ number: '1а', type: 'apartment', floor: 1, notes: '', areaTotal: null }))
  })

  it('"+" proposes the next free number; Esc closes without creating anything', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: i18n.t('admin.stock.addHere', { floor: 1 }) }))
    const popover = await screen.findByTestId('premise-popover')
    expect(within(popover).getByLabelText(uk.admin.stock.number)).toHaveValue('3')
    expect(within(popover).getByLabelText(uk.admin.stock.floor)).toHaveValue('1')
    await user.keyboard('{Escape}')
    await waitFor(() => expect(screen.queryByTestId('premise-popover')).not.toBeInTheDocument())
    expect(callsTo(calls, 'POST /admin/premises')).toHaveLength(0)
  })

  it('colours by registration on demand', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByText(uk.admin.stock.byRegistration))
    const legend = screen.getByTestId('grid-legend')
    expect(within(legend).getByText(uk.admin.stock.registered)).toBeInTheDocument()
    expect(within(legend).getByText(uk.admin.stock.emptyPremise)).toBeInTheDocument()
  })

  it('previews the rules, then applies them', async () => {
    const plan: ApplyPlan = {
      dryRun: true, create: [premiseOf({ id: 0, houseId: 1, houseName: 'House A', number: '3', type: 'apartment' }, { floor: 2 })],
      update: [{ before: premises[4], after: { ...premises[4], floor: 2, origin: 'rule' } }], remove: [],
      kept: [{ premise: premises[3], reason: 'manual' }], newEntrances: [],
    }
    const { calls } = mockApi({
      ...routes,
      'POST /admin/houses/1/premises/apply': (req) => ({ body: { ...plan, dryRun: (req.body as { dryRun: boolean }).dryRun } }),
    })
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: uk.admin.stock.editRules }))
    expect(await screen.findByTestId('rule-summary')).toHaveTextContent('Квартири: 2')
    await user.click(screen.getByRole('button', { name: uk.admin.stock.addRule }))
    expect(screen.getAllByTestId('rule-row')).toHaveLength(2)
    expect(screen.getByTestId('rule-summary')).toHaveTextContent('Квартири: 4')
    await user.click(screen.getByRole('button', { name: uk.admin.stock.preview }))
    const dialog = await screen.findByRole('dialog', { name: uk.admin.stock.previewTitle })
    expect(within(dialog).getByTestId('preview-create')).toHaveTextContent('1')
    expect(within(dialog).getByTestId('preview-kept')).toHaveTextContent('1')
    await user.click(within(dialog).getByTestId('preview-kept'))
    expect(await within(dialog).findByText(`кв. 1000 · Поверх 3 — ${uk.admin.stock.keptManual}`)).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.admin.stock.apply }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/houses/1/premises/apply').map((c) => (c.body as { dryRun: boolean }).dryRun)).toEqual([true, false]))
    const sent = callsTo(calls, 'POST /admin/houses/1/premises/apply')[1].body as { rules: PremiseRule[] }
    expect(sent.rules).toEqual([rules[0], { id: 0, floorFrom: 2, floorTo: 2, perFloor: 2, type: 'apartment', prefix: '', start: 3, ...noEntrances }])
  })

  it('numbers entrances with an exception and shows the numbers of each entrance', async () => {
    const plan: ApplyPlan = { dryRun: true, create: [], update: [], remove: [], kept: [], newEntrances: [1, 2, 3, 4] }
    const { calls } = mockApi({ ...routes, 'POST /admin/houses/1/premises/apply': { body: plan } })
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: uk.admin.stock.editRules }))
    const row = (await screen.findAllByTestId('rule-row'))[0]
    const fill = async (label: string, value: string, nth = 0) => {
      const input = within(row).getAllByLabelText(label)[nth]
      await user.clear(input)
      await user.type(input, value)
    }
    await fill(uk.admin.stock.floorTo, '5')
    await fill(uk.admin.stock.entranceFrom, '1')
    await fill(uk.admin.stock.entranceTo, '4', 1)
    expect(screen.getByTestId('entrance-ranges')).toHaveTextContent("Під'їзд 2: 11–20")
    await user.click(within(row).getByRole('button', { name: uk.admin.stock.addException }))
    const exception = within(row).getByTestId('rule-exception')
    expect(within(exception).getByLabelText(uk.admin.stock.entrance)).toHaveValue('1')
    await fill(uk.admin.stock.entrance, '2')
    expect(within(exception).getByLabelText(uk.admin.stock.exceptionCount)).toHaveValue('1')
    expect(screen.getByTestId('entrance-ranges')).toHaveTextContent("Під'їзд 2: 11–19")
    expect(screen.getByTestId('entrance-ranges')).toHaveTextContent("Під'їзд 3: 20–29")
    expect(screen.getByTestId('rule-summary')).toHaveTextContent('Квартири: 39')
    await user.click(screen.getByRole('button', { name: uk.admin.stock.preview }))
    const dialog = await screen.findByRole('dialog', { name: uk.admin.stock.previewTitle })
    expect(within(dialog).getByText(i18n.t('admin.stock.newEntrances', { list: '1, 2, 3, 4' }))).toBeInTheDocument()
    const sent = callsTo(calls, 'POST /admin/houses/1/premises/apply')[0].body as { rules: PremiseRule[] }
    expect(sent.rules[0]).toMatchObject({ floorTo: 5, entranceFrom: 1, entranceTo: 4, exceptions: [{ entrance: 2, floor: 1, count: 1 }] })
  })

  it('draws entrances side by side, with a group for premises without one', async () => {
    mockApi({ ...routes, 'GET /admin/stock/2': { body: stockB } })
    renderApp('/admin/stock/2')
    const grid = await screen.findByRole('grid', { name: uk.admin.stock.grid })
    expect(within(grid).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(["Під'їзд 1", 'Секція Б', uk.premise.noEntrance])
    expect(within(grid).getAllByRole('rowheader').map((r) => r.textContent)).toEqual(['Поверх 2', 'Поверх 1'])
    const floor1 = within(grid).getAllByRole('row')[2]
    const [first, second, none] = within(floor1).getAllByRole('gridcell')
    expect(within(first).getAllByRole('button').map((b) => b.textContent)).toEqual(['1', '2', '+'])
    expect(within(second).getAllByRole('button').map((b) => b.textContent)).toEqual(['+'])
    expect(within(none).getAllByRole('button').map((b) => b.textContent)).toEqual(['3', '+'])
  })

  it('shows one entrance at a time from the switcher, kept in the address, with arrows to the next', async () => {
    mockApi({ ...routes, 'GET /admin/stock/2': { body: stockB } })
    const { user } = renderApp('/admin/stock/2')
    const chips = await screen.findByRole('group', { name: uk.admin.stock.sections })
    expect(within(chips).getAllByRole('radio').map((r) => r.closest('div')?.textContent))
      .toEqual([uk.admin.stock.allSections, "Під'їзд 1 · 2", 'Секція Б · 0', `${uk.premise.noEntrance} · 1`])
    expect(within(chips).getByRole('radio', { name: uk.admin.stock.allSections })).toBeChecked()
    expect(screen.getByRole('button', { name: uk.admin.stock.prevSection })).toBeDisabled()

    await user.click(within(chips).getByRole('radio', { name: "Під'їзд 1 · 2" }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/2?section=1'))
    const grid = screen.getByRole('grid', { name: uk.admin.stock.grid })
    expect(within(grid).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(["Під'їзд 1"])
    // The section switcher sticks on top together with the headers' row; the rows hold the headers and cells.
    expect(within(grid).getAllByRole('rowgroup').flatMap((g) => within(g).getAllByRole('button')).map((b) => b.textContent))
      .toEqual(["Під'їзд 1", '+', '1', '2', '+'])

    await user.click(screen.getByRole('button', { name: uk.admin.stock.nextSection }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/2?section=2'))
    expect(within(grid).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Секція Б'])
    await user.click(screen.getByRole('button', { name: uk.admin.stock.nextSection }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/2?section=none'))
    expect(screen.getByRole('button', { name: uk.admin.stock.nextSection })).toBeDisabled()

    await user.click(within(chips).getByRole('radio', { name: uk.admin.stock.allSections }))
    await waitFor(() => expect(currentLocation()).toBe('/admin/stock/2'))
    expect(within(grid).getAllByRole('columnheader')).toHaveLength(3)
  })

  it('an entrance shown alone ends at its own top floor', async () => {
    const tall = { ...entrances[0], premises: 1 }
    const low = { ...entrances[1], premises: 1 }
    const at = (id: number, number: string, floor: number, e: Entrance) =>
      premiseOf({ id, houseId: 2, houseName: 'House B', number, type: 'apartment' },
        { floor, origin: 'manual', entranceId: e.id, entranceNumber: e.number, entranceName: e.name })
    const view: StockView = { house: houses[1], rules: [], entrances: [tall, low],
      premises: [at(61, '9', 5, tall), at(62, '1', 1, low)] }
    mockApi({ ...routes, 'GET /admin/stock/2': { body: view } })
    const whole = renderApp('/admin/stock/2')
    const all = await screen.findByRole('grid', { name: uk.admin.stock.grid })
    // In the whole house the low section offers "+" only one floor above its top.
    const plus = (e: Entrance, floor: number) => within(all).queryByRole('button',
      { name: i18n.t('admin.stock.addHereEntrance', { entrance: entranceLabel(i18n.t, e), floor }) })
    expect(plus(low, 2)).toBeInTheDocument()
    expect(plus(low, 5)).not.toBeInTheDocument()
    expect(plus(tall, 5)).toBeInTheDocument()
    whole.unmount()
    renderApp('/admin/stock/2?section=2')
    const grid = await screen.findByRole('grid', { name: uk.admin.stock.grid })
    expect(within(grid).getAllByRole('rowheader').map((r) => r.textContent)).toEqual(['Поверх 2', 'Поверх 1'])
    // Without rules the hand-made mark means nothing: neither on the cells nor in the legend.
    expect(screen.getByRole('button', { name: cell('кв. 1', 0) }).className).not.toMatch(/manual/)
    expect(within(screen.getByTestId('grid-legend')).queryByText(uk.admin.stock.manualMark)).not.toBeInTheDocument()
  })

  it('renames an entrance from its header; one with premises cannot be removed', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/stock/2': { body: stockB },
      'PATCH /admin/entrances/7': { body: { ...entrances[0], name: 'Секція А' } } })
    const { user } = renderApp('/admin/stock/2')
    await user.click(await screen.findByRole('button', { name: i18n.t('admin.stock.entranceRename', { label: "Під'їзд 1" }) }))
    const popover = await screen.findByTestId('entrance-popover')
    expect(within(popover).getByRole('button', { name: uk.common.delete })).toBeDisabled()
    await user.type(within(popover).getByLabelText(uk.admin.stock.entranceName), 'Секція А')
    await user.click(within(popover).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/entrances/7')[0]?.body).toEqual({ name: 'Секція А' }))
  })

  it('moves a premise to another entrance in the popover, and "+" adds into an entrance', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/stock/2': { body: stockB },
      'PATCH /admin/premises/51': { body: { premise: stockB.premises[0], residents: [] } } })
    const { user } = renderApp('/admin/stock/2')
    await user.click(await screen.findByRole('button', { name: cell('кв. 1', 0) }))
    const popover = await screen.findByTestId('premise-popover')
    await user.click(within(popover).getByRole('combobox', { name: uk.admin.stock.entrance }))
    await user.click(await screen.findByRole('option', { name: 'Секція Б' }))
    await user.click(within(popover).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/premises/51')[0]?.body).toMatchObject({ entranceId: 8 }))
    await user.click(screen.getByRole('button', { name: i18n.t('admin.stock.addHereEntrance', { entrance: 'Секція Б', floor: 1 }) }))
    const add = await screen.findByTestId('premise-popover')
    expect(within(add).getByRole('combobox', { name: uk.admin.stock.entrance })).toHaveValue('Секція Б')
    expect(within(add).getByLabelText(uk.admin.stock.number)).toHaveValue('4')
  })

  it('shows the community premises without rules', async () => {
    mockApi(routes)
    renderApp('/admin/stock/common')
    expect(await screen.findByText(uk.admin.stock.emptyCommon)).toBeInTheDocument()
    expect(screen.queryByText(uk.admin.stock.rules)).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.stock.addNoFloor })).toBeInTheDocument()
  })

  it('lists premises with filters and pages', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/premises': { body: { items: premises, total: 120 } } })
    const { user } = renderApp('/admin/stock/list')
    expect(await screen.findByRole('link', { name: 'кв. 1000' })).toHaveAttribute('href', '/admin/premises/3')
    expect(screen.getByText(i18n.t('admin.premises.total', { count: 120 }))).toBeInTheDocument()
    await user.click(screen.getByRole('combobox', { name: uk.admin.premises.type }))
    await user.click(await screen.findByRole('option', { name: uk.premise.type.parking }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/premises').at(-1)?.query.get('type')).toBe('parking'))
    expect(callsTo(calls, 'GET /admin/premises').at(-1)?.query.get('pageSize')).toBe('20')
  })

  it('lists the entrance and filters by it in a house with entrances', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/entrances': { body: entrances.map((e) => ({ ...e, houseName: 'House B' })) },
      'GET /admin/premises': { body: { items: stockB.premises, total: 3 } } })
    const { user } = renderApp('/admin/stock/list')
    expect(await screen.findByRole('columnheader', { name: uk.admin.premises.entrance })).toBeInTheDocument()
    expect(screen.getAllByRole('cell', { name: "Під'їзд 1" })).toHaveLength(2)
    expect(screen.queryByRole('combobox', { name: uk.admin.premises.entrance })).not.toBeInTheDocument()
    await choose(user, uk.admin.premises.house, 'House B')
    await choose(user, uk.admin.premises.entrance, 'Секція Б')
    await waitFor(() => expect(callsTo(calls, 'GET /admin/premises').at(-1)?.query.get('entrance')).toBe('8'))
  })

  it('shows a premise card with its residents', async () => {
    mockApi({ ...routes, 'GET /admin/premises/1': { body: { premise: premises[1], residents: [{ user: adminUser(), residency: resident.residencies[0] }] } } })
    renderApp('/admin/premises/1')
    expect(await screen.findByRole('heading', { name: 'кв. 1' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Olena Test' })).toHaveAttribute('href', '/admin/users/5')
    expect(screen.getByText(uk.premise.origin.rule)).toBeInTheDocument()
  })

  it('leaves the residents out for a viewer without people.view, and the premise read-only without stock.manage', async () => {
    mockApi({ ...routes, 'GET /me': { body: { ...admin, permissions: ['feed.publish', 'staff'] } },
      'GET /admin/premises/1': { body: { premise: premises[1], residents: [] } } })
    renderApp('/admin/premises/1')
    expect(await screen.findByRole('heading', { name: 'кв. 1' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: uk.admin.premises.residents })).toBeNull()
    expect(screen.queryByText(uk.admin.premises.noResidentsCard)).toBeNull()
    expect(screen.getByLabelText(uk.admin.stock.number)).toBeDisabled()
    expect(screen.queryByRole('button', { name: uk.common.save })).toBeNull()
  })

  it('hides the floor rules and new premises from a viewer without stock.manage', async () => {
    mockApi({ ...routes, 'GET /me': { body: { ...admin, permissions: ['feed.publish', 'staff'] } } })
    renderApp('/admin/stock/1')
    expect(await screen.findByRole('button', { name: /кв\. 1\b/ })).toBeInTheDocument()
    expect(screen.queryByTestId('rule-line')).toBeNull()
    expect(screen.queryByRole('button', { name: uk.admin.stock.addNoFloor })).toBeNull()
  })
  it('folds saved rules into lines and opens them to edit', async () => {
    mockApi(routes)
    const { user } = renderApp('/admin/stock/1')
    expect(await screen.findByTestId('rule-line')).toHaveTextContent('поверхи 1–1 · по 2')
    expect(screen.queryByTestId('rule-row')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.admin.stock.editRules }))
    expect(screen.getAllByTestId('rule-row')).toHaveLength(1)
    await user.click(screen.getByRole('button', { name: uk.admin.stock.collapseRules }))
    expect(screen.queryByTestId('rule-row')).not.toBeInTheDocument()
  })

  it('marks an exception outside its rule and holds the preview until it is fixed', async () => {
    const { calls } = mockApi(routes)
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('button', { name: uk.admin.stock.editRules }))
    const row = screen.getAllByTestId('rule-row')[0]
    await user.click(within(row).getByRole('button', { name: uk.admin.stock.addException }))
    const floor = within(within(row).getByTestId('rule-exception')).getByLabelText(uk.admin.stock.floor)
    await user.clear(floor)
    await user.type(floor, '4')
    expect(within(row).getByRole('alert')).toHaveTextContent(uk.admin.stock.exceptionOutside)
    expect(row).toHaveAttribute('data-invalid', 'true')
    expect(screen.getByTestId('rule-summary')).toHaveTextContent(uk.admin.stock.fixRows)
    expect(screen.getByRole('button', { name: uk.admin.stock.preview })).toBeDisabled()
    await user.clear(floor)
    await user.type(floor, '1')
    expect(within(row).queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: uk.admin.stock.preview })).toBeEnabled()
    expect(callsTo(calls, 'POST /admin/houses/1/premises/apply')).toHaveLength(0)
  })

  it('names the ground floor in the grid', async () => {
    mockApi({ ...routes, 'GET /admin/stock/1': { body: { house: houses[0], rules, entrances: [],
      premises: [...premises, premiseOf({ id: 40, houseId: 1, houseName: 'House A', number: '0-1', type: 'apartment' }, { floor: 0, origin: 'manual' })] } } })
    renderApp('/admin/stock/1')
    expect(await screen.findByRole('rowheader', { name: uk.admin.stock.groundFloor })).toBeInTheDocument()
  })
})
