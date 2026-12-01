import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { AreasView, ImportResult } from '../../../api/stock'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes, premiseOf } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const p = (id: number, number: string, over = {}) => premiseOf({ id, houseId: 1, houseName: 'House A', number, type: 'apartment' }, over)
const lines: ImportResult['lines'] = [
  { line: 2, houseId: 1, houseName: 'House A', number: '1', outcome: 'update', errors: {}, before: p(1, '1'), after: p(1, '1', { areaTotal: 4550 }), changed: ['areaTotal'] },
  { line: 3, houseId: 1, houseName: 'House A', number: 'Н-1', outcome: 'create', errors: {}, before: null,
    after: p(0, 'Н-1', { type: 'nonresidential', floor: 1, areaTotal: 12000 }), changed: [] },
  { line: 4, houseId: null, houseName: 'Nowhere', number: '5', outcome: 'error', errors: { house: 'unknown' }, before: null, after: p(0, '5'), changed: [] },
  ...Array.from({ length: 30 }, (_, i) => ({
    line: 5 + i, houseId: 1, houseName: 'House A', number: String(100 + i), outcome: 'unchanged' as const, errors: {}, before: p(100 + i, String(100 + i)),
    after: p(100 + i, String(100 + i)), changed: [],
  })),
]
const result = (dryRun: boolean): ImportResult => ({ dryRun, created: 1, updated: 1, unchanged: 30, skipped: 1, lines })
const areas: AreasView = {
  houses: [
    { houseId: 1, houseName: 'House A', premises: 40, withArea: 2, areaTotal: 16550, areaLiving: 3000, apartments: 39, apartmentsWithArea: 1, apartmentAverage: 4550 },
    { houseId: null, houseName: '', premises: 1, withArea: 0, areaTotal: 0, areaLiving: 0, apartments: 0, apartmentsWithArea: 0, apartmentAverage: 0 },
  ],
  total: { premises: 41, withArea: 2, areaTotal: 16550, areaLiving: 3000, apartments: 39, apartmentsWithArea: 1, apartmentAverage: 4550 },
}

describe('Import and areas pages', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('checks the chosen file, shows the plan by page and filter, then applies it', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'POST /admin/premises/import': (req) => ({ body: result(req.query.get('dryRun') === 'true') }),
    })
    const { user } = renderApp('/admin/stock/import')
    expect(await screen.findByRole('link', { name: uk.admin.import.downloadAll })).toHaveAttribute('href', '/api/v1/admin/premises/export.csv?lang=uk')
    const input = document.querySelector('input[type=file]') as HTMLInputElement
    expect(input).not.toBeNull()
    await user.upload(input, new File(['house;number\nHouse A;1\nHouse A;Н-1\nNowhere;5\n'], 'stock.csv', { type: 'text/csv' }))
    const preview = await screen.findByTestId('import-preview')
    expect(callsTo(calls, 'POST /admin/premises/import')[0].query.get('dryRun')).toBe('true')
    expect(within(preview).getByText(`${uk.admin.import.create} · 1`)).toBeInTheDocument()
    expect(within(preview).getAllByTestId('import-line')).toHaveLength(10)
    expect(within(preview).getByText(/загальна площа: — → 45,5\s?м²/)).toBeInTheDocument()
    await user.click(within(preview).getByText(`${uk.admin.import.error} · 1`))
    const errorLines = within(preview).getAllByTestId('import-line')
    expect(errorLines).toHaveLength(1)
    expect(errorLines[0]).toHaveTextContent(`будинок: ${uk.validation.unknown}`)
    expect(within(preview).getByText(i18n.t('admin.import.skipHint', { count: 1 }))).toBeInTheDocument()
    await user.click(within(preview).getByRole('button', { name: uk.admin.import.apply }))
    expect(await screen.findByTestId('import-done')).toHaveTextContent(i18n.t('admin.import.done', { created: 1, updated: 1, unchanged: 30, skipped: 1 }))
    expect(callsTo(calls, 'POST /admin/premises/import').map((c) => c.query.get('dryRun'))).toEqual(['true', null])
    expect(screen.queryByTestId('import-preview')).not.toBeInTheDocument()
    // The skipped line stays on screen with its reason, and downloads as a file to fix.
    const skipped = screen.getByTestId('import-skipped')
    expect(within(skipped).getByText(i18n.t('admin.import.skippedAfter', { count: 1 }))).toBeInTheDocument()
    expect(within(skipped).getAllByTestId('import-line')).toHaveLength(1)
    expect(within(skipped).getByTestId('import-line')).toHaveTextContent(`будинок: ${uk.validation.unknown}`)
    const saved: Blob[] = []
    URL.createObjectURL = vi.fn((b: Blob) => { saved.push(b); return 'blob:x' })
    URL.revokeObjectURL = vi.fn()
    await user.click(within(skipped).getByRole('button', { name: uk.admin.import.downloadSkipped }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(await saved[0].text()).toBe('house;number\nNowhere;5\n')
  })

  it('lists the entrances an import creates', async () => {
    const withEntrance = (dryRun: boolean): ImportResult => ({ ...result(dryRun), newEntrances: [{ houseId: 1, houseName: 'House A', number: 5 }] })
    mockApi({ ...adminRoutes, 'POST /admin/premises/import': (req) => ({ body: withEntrance(req.query.get('dryRun') === 'true') }) })
    const { user } = renderApp('/admin/stock/import')
    await screen.findByRole('link', { name: uk.admin.import.downloadAll })
    await user.upload(document.querySelector('input[type=file]') as HTMLInputElement,
      new File(["house;entrance;number\nHouse A;5;1\n"], 'stock.csv', { type: 'text/csv' }))
    expect(await screen.findByTestId('import-new-entrances')).toHaveTextContent(i18n.t('admin.import.newEntrances', { list: "House A · під'їзд 5" }))
  })

  it('shows a file problem under the input', async () => {
    mockApi({
      ...adminRoutes,
      'POST /admin/premises/import': { status: 422, body: { error: { code: 'validation', fields: { file: 'columns' } } } },
    })
    const { user } = renderApp('/admin/stock/import')
    const input = await waitFor(() => {
      const el = document.querySelector<HTMLInputElement>('input[type=file]')
      expect(el).not.toBeNull()
      return el as HTMLInputElement
    })
    await user.upload(input, new File(['a,b\n'], 'x.csv', { type: 'text/csv' }))
    expect(await screen.findByText(uk.validation.columns)).toBeInTheDocument()
    expect(screen.queryByTestId('import-preview')).not.toBeInTheDocument()
  })

  it('lists the areas per house with a total row', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/stock/areas': { body: areas } })
    renderApp('/admin/stock/areas')
    const table = await screen.findByTestId('areas-table')
    expect(within(table).getByText(uk.premise.common)).toBeInTheDocument()
    const total = screen.getByTestId('areas-total')
    expect(total).toHaveTextContent(uk.admin.areas.sum)
    expect(total).toHaveTextContent(/165,5\s?м²/)
    expect(screen.getByRole('tab', { name: uk.admin.stock.areas })).toHaveAttribute('aria-selected', 'true')
  })
})
