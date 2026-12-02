import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { ExportEstimate, RegisterExport } from '../../../api/propertyExport'
import type { AdminModule } from '../../../api/types'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const x = uk.admin.property.export

const propertyModule: AdminModule = { code: 'property', nameKey: 'modules.property.name', descriptionKey: 'modules.property.description',
  enabled: true, defaultEnabled: true, updatedAt: null, updatedBy: null }

const counts = { premises: 40, ownerships: 52, poas: 3, deletedRecords: 1, documents: 61, deletedDocuments: 2, missingFiles: 0 }
const estimate = (over: Partial<ExportEstimate> = {}): ExportEstimate => ({
  ...counts, date: '2026-12-02', documentBytes: 4_000_000, size: 4_100_000, limit: 25 << 20, background: false, ...over,
})
const prepared = (over: Partial<RegisterExport> = {}): RegisterExport => ({
  token: 'a'.repeat(64), scope: 'all', houseId: null, houseName: '', date: '2026-12-02', status: 'ready', size: 80_000_000, error: '',
  counts, createdBy: { id: 1, name: 'Adam Admin' }, createdAt: '2026-12-02T10:00:00Z', finishedAt: '2026-12-02T10:01:00Z',
  expiresAt: '2026-12-03T10:01:00Z', ...over,
})

const routes = { ...adminRoutes, 'GET /admin/modules': { body: [propertyModule] } }

describe('Property export', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows the size and downloads a small export straight away', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/export/estimate': { body: estimate() },
      'GET /admin/property/exports': { body: { items: [] } } })
    renderApp('/admin/property/export')
    const est = await screen.findByTestId('export-estimate')
    expect(est).toHaveTextContent('Приміщень: 40')
    expect(est).toHaveTextContent('Приблизно 3.9 MB')
    expect(est).toHaveTextContent('видалених: 3')
    const link = within(est).getByTestId('export-download')
    const href = new URL(link.getAttribute('href') ?? '', 'http://localhost')
    expect(href.pathname).toBe('/api/v1/admin/property/export.zip')
    expect(href.searchParams.get('lang')).toBe('uk')
    expect(href.searchParams.get('date')).toMatch(/^\d{4}-\d{2}-\d{2}$/)
    expect(screen.getByText(x.none)).toBeInTheDocument()
    expect(callsTo(calls, 'GET /admin/property/export/estimate')[0].query.get('date')).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  })

  it('prepares a large export in the background and lists it', async () => {
    let items: RegisterExport[] = []
    const { calls } = mockApi({ ...routes, 'GET /admin/property/export/estimate': { body: estimate({ size: 90_000_000, background: true }) },
      'GET /admin/property/exports': () => ({ body: { items } }),
      'POST /admin/property/exports': (req) => {
        items = [prepared({ status: 'building', size: 0 })]
        return { status: 202, body: { ...items[0], body: req.body } }
      } })
    const { user } = renderApp('/admin/property/export')
    const est = await screen.findByTestId('export-estimate')
    expect(within(est).queryByTestId('export-download')).toBeNull()
    await user.click(within(est).getByRole('button', { name: x.prepare }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/property/exports')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/property/exports')[0].body).toMatchObject({ house: '', lang: 'uk' })
    const card = await screen.findByTestId('prepared-export')
    expect(card).toHaveTextContent(x.status.building)
    expect(within(est).getByRole('button', { name: x.prepare })).toBeDisabled()
  })

  it('offers a ready export for download and deletes it after a confirmation', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/export/estimate': { body: estimate() },
      'GET /admin/property/exports': { body: { items: [prepared(), prepared({ token: 'b'.repeat(64), status: 'failed', error: 'disk full', scope: 'house', houseId: 1, houseName: 'House A' })] } },
      [`DELETE /admin/property/exports/${'a'.repeat(64)}`]: { status: 204 } })
    const { user } = renderApp('/admin/property/export')
    const cards = await screen.findAllByTestId('prepared-export')
    const ready = cards[0]
    expect(within(ready).getByRole('link', { name: x.download })).toHaveAttribute('href', `/api/v1/admin/property/exports/${'a'.repeat(64)}/file`)
    expect(ready).toHaveTextContent('76.3 MB')
    expect(cards[1]).toHaveTextContent('disk full')
    expect(cards[1]).toHaveTextContent('House A')
    expect(within(cards[1]).queryByRole('link', { name: x.download })).toBeNull()
    await user.click(within(ready).getByRole('button', { name: x.delete }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, `DELETE /admin/property/exports/${'a'.repeat(64)}`)).toHaveLength(1))
  })

  it('says why a background export cannot start', async () => {
    mockApi({ ...routes, 'GET /admin/property/export/estimate': { body: estimate({ background: true }) },
      'GET /admin/property/exports': { body: { items: [] } },
      'POST /admin/property/exports': { status: 422, body: { error: { code: 'validation', fields: { export: 'too_many' } } } } })
    const { user } = renderApp('/admin/property/export')
    await user.click(await screen.findByRole('button', { name: x.prepare }))
    expect(await screen.findByText(x.error.too_many.replace('{{max}}', '3'))).toBeInTheDocument()
  })
})
