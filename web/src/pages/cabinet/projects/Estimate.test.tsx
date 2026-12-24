import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Estimate, Project } from '../../../api/projects'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import { callsTo, mockApi } from '../../../test/api'
import { residentRoutes } from '../../../test/fixtures'
import { project } from '../../../test/projects'
import { renderApp } from '../../../test/render'
import { choose } from '../../../test/select'

const estimate = (full: boolean): Estimate => ({
  full, files: full ? [{ id: 9, name: 'quote.pdf', contentType: 'application/pdf', size: 10, url: '/api/v1/projects/5/files/9' }] : [],
  lines: [
    { id: 1, stageId: 21, what: 'Battery', qty: 1000, unit: 'шт', price: 880000, sum: 880000, spent: 900000 },
    { id: 2, stageId: 22, what: 'Cable', qty: 12500, unit: 'м', price: 4000, sum: 50000, spent: 0 },
  ],
})

const base = project()
const withEstimate = (can: Partial<Project['can']>, over: Partial<Project> = {}) => project({
  estimateOn: true, showEstimate: true, expensesOn: true, spent: 910000,
  stages: [{ ...base.stages[0], spent: 900000 }, { ...base.stages[1], spent: 10000, targetFromEstimate: true, target: 50000 }],
  can: { ...base.can, seeEstimate: true, ...can }, ...over,
})
const team = { manage: true, edit: true, money: true, seeMoney: true, expenses: true, seeExpenses: true, estimate: true, stageStatus: true }

const routes = (p: Project, e: Estimate, extra: Record<string, unknown> = {}) => ({
  ...residentRoutes,
  'GET /modules': { body: [{ code: 'projects', nav: [{ key: 'projects', path: '/my/projects', labelKey: 'cabinet.nav.projects', icon: 'project' }] }] },
  'GET /projects/5': { body: p },
  'GET /projects/options': { body: { houses: [], entrances: [], polls: [], labels: [], feedLabelIds: [] } },
  'GET /projects/5/estimate': { body: e },
  'GET /projects/5/expenses': { body: { items: [], full: e.full } },
  'GET /projects/5/contributions': { body: { items: [], total: 0 } },
  'GET /projects/5/status': { body: { text: '', buttons: [], posted: null } },
  ...extra,
})

// Money has no-break spaces.
const text = (el: HTMLElement) => (el.textContent ?? '').replace(/\s/g, ' ')

describe('Project estimate', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows a resident the plan and the fact, without actions', async () => {
    mockApi(routes(withEstimate({}), estimate(false)))
    renderApp('/my/projects/5')
    const card = await screen.findByTestId('estimate-card')
    await waitFor(() => expect(text(card)).toContain('Витрачено 9 100 ₴ із запланованих 9 300 ₴'))
    expect(text(within(card).getByTestId('estimate-line-2'))).toContain('12,5 м')
    expect(text(within(card).getByTestId('estimate-outside'))).toContain('100 ₴')
    expect(within(card).queryByRole('button')).not.toBeInTheDocument()
  })

  it('shows nothing when the estimate is not shown to residents', async () => {
    const { calls } = mockApi(routes(withEstimate({ seeEstimate: false }), estimate(false)))
    renderApp('/my/projects/5')
    await screen.findByRole('heading', { name: 'Battery for the lights' })
    expect(screen.queryByTestId('estimate-card')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /projects/5/estimate')).toHaveLength(0)
  })

  it('adds a line with the sum counted, in thousandths and kopecks', async () => {
    const { calls } = mockApi(routes(withEstimate(team), estimate(true), { 'POST /projects/5/estimate/lines': { status: 201, body: estimate(true) } }))
    const { user } = renderApp('/my/projects/5/manage')
    await user.click(await screen.findByTestId('add-line'))
    const modal = await screen.findByTestId('estimate-line-modal')
    await user.type(within(modal).getByLabelText(new RegExp(`^${uk.manage.expenses.what}`)), 'Pipe')
    const qty = within(modal).getByLabelText(new RegExp(`^${uk.projects.estimate.qty}`))
    await user.clear(qty)
    await user.type(qty, '2,5')
    await user.type(within(modal).getByLabelText(/^Ціна/), '100.1')
    expect(text(within(modal).getByTestId('estimate-line-sum'))).toBe('250,25 ₴')
    await user.click(within(modal).getByTestId('estimate-line-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/estimate/lines')).toHaveLength(1))
    expect(callsTo(calls, 'POST /projects/5/estimate/lines')[0].body).toEqual({ stageId: 22, what: 'Pipe', qty: 2500, unit: '', price: 10010 })
  })

  it('ties an expense to a line of its stage', async () => {
    const { calls } = mockApi(routes(withEstimate(team), estimate(true), { 'POST /projects/5/expenses': { status: 201, body: {} } }))
    const { user } = renderApp('/my/projects/5/manage')
    await user.click(await screen.findByTestId('add-expense'))
    const modal = await screen.findByTestId('expense-modal')
    await user.type(within(modal).getByLabelText(new RegExp(`^${uk.manage.expenses.what}`)), 'Cable')
    await user.type(within(modal).getByLabelText(/^Сума/), '90')
    await choose(user, uk.manage.expenses.line, 'Cable')
    await user.click(within(modal).getByTestId('expense-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /projects/5/expenses')).toHaveLength(1))
    expect((callsTo(calls, 'POST /projects/5/expenses')[0].body as FormData).get('estimateLineId')).toBe('2')
  })

  it('lets a stage’s target stop following the estimate, starting from the same number', async () => {
    const p = withEstimate(team)
    const { calls } = mockApi(routes(p, estimate(true), { 'PATCH /projects/5/stages/22': { body: p } }))
    const { user } = renderApp('/my/projects/5/manage')
    await user.click(within(await screen.findByTestId('manage-stage-22')).getByRole('button', { name: uk.manage.stages.edit }))
    const target = await screen.findByLabelText(/^Ціль, /)
    expect(target).toBeDisabled()
    await user.click(screen.getByTestId('target-from-estimate'))
    expect(target).toBeEnabled()
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /projects/5/stages/22')).toHaveLength(1))
    expect(callsTo(calls, 'PATCH /projects/5/stages/22')[0].body).toMatchObject({ target: 50000, targetFromEstimate: false })
  })
})
