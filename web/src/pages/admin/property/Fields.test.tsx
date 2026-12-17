import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { FieldDef } from '../../../api/fields'
import type { Owner, Ownership, PremiseProperty } from '../../../api/property'
import type { AdminModule } from '../../../api/types'
import { callsTo, mockApi } from '../../../test/api'
import { adminRoutes, houses, premiseOf } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const f = uk.admin.fields

const property: AdminModule = { code: 'property', nameKey: 'modules.property.name', descriptionKey: 'modules.property.description', enabled: true,
  defaultEnabled: true, updatedAt: null, updatedBy: null }
const field = (id: number, code: string, over: Partial<FieldDef> = {}): FieldDef => ({
  id, code, entity: 'ownership', names: { uk: code === 'property_no' ? '№ майна' : '№ запису' }, hint: {}, type: 'text', options: [],
  rules: {}, visibility: 'admins', searchable: true, listColumn: false, sensitive: false, export: true, sortOrder: 0, archived: false, filled: 0,
  createdAt: '2026-12-11T10:00:00Z', updatedAt: '2026-12-11T10:00:00Z', ...over,
})
const defs = [field(1, 'property_no', { rules: { pattern: '\\d{13}' }, filled: 1 }), field(2, 'record_no')]
const premise = premiseOf({ id: 21, houseId: 1, houseName: 'House A', number: '21', type: 'apartment' }, { floor: 3, origin: 'rule' })
const ivan: Owner = { id: 1, kind: 'person', name: 'Ivan Sample', userId: null, userName: '', notes: '', premises: 1, hasTaxId: false, createdAt: '2026-11-01T10:00:00Z' }
const own: Ownership = { id: 11, premiseId: 21, ownerId: 1, share: '1/1', shareNum: 1, shareDen: 1, validFrom: '2020-01-01', validTo: null,
  state: 'verified', documentIds: [], verifiedBy: null, verifiedAt: null, rejectReason: '', source: 'admin', createdBy: null,
  createdAt: '2026-11-30T10:00:00Z', updatedAt: '2026-11-30T10:00:00Z', fields: { property_no: '2892570380000' } }
const card: PremiseProperty = { ownerships: [own], poas: [], documents: [], owners: [ivan], shares: { day: '2026-12-01', sum: '1/1', ok: true } }

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [property] },
  'GET /admin/fields': { body: { items: defs, max: 100 } },
}

describe('Additional fields', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists the fields and creates one', async () => {
    const { calls } = mockApi({ ...routes, 'POST /admin/fields': { status: 201, body: field(3, 'contract_no') } })
    const { user } = renderApp('/admin/property/fields') // the old address leads to the module's settings
    const list = await screen.findByTestId('fields-list')
    expect(screen.getByRole('heading', { name: uk.admin.property.settingsTitle })).toBeInTheDocument()
    await user.click(within(list).getAllByRole('button', { name: f.edit })[0])
    expect(await screen.findByTestId('field-list-column')).toBeInTheDocument()
    await user.keyboard('{Escape}')
    expect(within(list).getByText('№ майна')).toBeInTheDocument()
    expect(within(list).getByText('property_no')).toBeInTheDocument()
    await user.click(screen.getByTestId('add-field'))
    const modal = await screen.findByTestId('field-modal')
    await user.type(within(modal).getAllByLabelText(new RegExp(`^${f.name}`))[0], "№ договору")
    await user.type(within(modal).getByLabelText(new RegExp(`^${f.code}`)), 'contract_no')
    await user.click(within(modal).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/fields')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/fields')[0].body).toMatchObject({ code: 'contract_no', entity: 'ownership', type: 'text',
      names: { uk: '№ договору' } })
  })

  it('previews an import of pasted cells before writing', async () => {
    const line = { newOwner: false, share: '', warning: '', taxId: false }
    const result = { fields: ['property_no'], ignored: [], created: 1, newOwners: 1, updated: 1, same: 0, errors: 2, values: 1, lines: [
      { ...line, line: 2, premise: '21', owner: 'Ivan Sample', outcome: 'update', changes: [{ code: 'property_no', before: '', after: '2892570380000' }], errors: {} },
      { ...line, line: 3, premise: '99', owner: '', outcome: 'error', changes: [], errors: { premise: 'unknown' } },
      { ...line, line: 4, premise: '22', owner: 'Olena Nova', outcome: 'create', newOwner: true, share: '1/2', warning: 'shares_over', changes: [], errors: {} },
      { ...line, line: 5, premise: '23', owner: 'Petro', outcome: 'error', changes: [], errors: { share: 'required' } },
    ] }
    const { calls } = mockApi({ ...routes, 'GET /admin/property/owners': { body: { items: [ivan], total: 1 } },
      'POST /admin/fields/import': (req) => ({ body: { ...result, dryRun: req.query.get('dryRun') === 'true' } }) })
    const { user } = renderApp('/admin/property/owners')
    await screen.findByTestId('owners-list')
    await user.click(screen.getByTestId('import-fields'))
    const modal = await screen.findByTestId('fields-import')
    await user.type(within(modal).getByLabelText(f.importPaste), 'Квартира;№ майна{enter}21;2892570380000')
    await user.click(within(modal).getByRole('button', { name: f.importCheck }))
    const preview = await screen.findByTestId('fields-import-preview')
    expect(within(preview).getByText('№ майна: — → 2892570380000')).toBeInTheDocument()
    expect(within(preview).getByText(new RegExp(f.importWhy.unknown))).toBeInTheDocument()
    // A line whose record is not there adds it, for checking.
    expect(within(preview).getByTestId('import-created')).toHaveTextContent('Нових записів: 1 · нових власників: 1')
    expect(within(preview).getByText('Новий запис, частка 1/2 · новий власник')).toBeInTheDocument()
    expect(within(preview).getByText(/частки на приміщенні разом більші за 1/)).toBeInTheDocument()
    expect(within(preview).getByText('Частка: не вказано')).toBeInTheDocument()
    await user.click(within(modal).getByRole('button', { name: 'Записати (2)' }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/fields/import')).toHaveLength(2))
    expect(callsTo(calls, 'POST /admin/fields/import').map((c) => c.query.get('dryRun'))).toEqual(['true', null])
  })

  it('shows a record\'s values on the premise card and changes only what was edited', async () => {
    const { calls } = mockApi({ ...routes,
      'GET /admin/premises/21': { body: { premise, residents: [] } },
      'GET /admin/stock/1': { body: { house: houses[0], rules: [], premises: [premise], entrances: [] } },
      'GET /admin/premises/21/property': { body: card },
      'PUT /admin/property/ownerships/11/fields': { body: { fields: { property_no: '2892570380000', record_no: '54009687' } } },
    })
    const { user } = renderApp('/admin/premises/21')
    expect(await screen.findByText('№ майна: 2892570380000')).toBeInTheDocument()
    const row = screen.getByTestId('record-ownership-11')
    await user.click(within(row).getByRole('button', { name: uk.admin.property.edit }))
    await user.click(await screen.findByRole('menuitem', { name: f.values }))
    const modal = await screen.findByTestId('field-values-modal')
    await user.type(within(modal).getByLabelText('№ запису'), '54009687')
    await user.click(within(modal).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/property/ownerships/11/fields')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/property/ownerships/11/fields')[0].body).toEqual({ fields: { record_no: '54009687' } })
  })

  it('filters owners by an empty field', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/owners': { body: { items: [ivan], total: 1 } } })
    const { user } = renderApp('/admin/property/owners')
    await screen.findByTestId('owners-list')
    await user.click(screen.getByTestId('owners-field-filter'))
    await user.click(await screen.findByRole('option', { name: '№ запису: порожнє' }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/property/owners').some((c) => c.query.get('field') === '2' &&
      c.query.get('fieldOp') === 'missing')).toBe(true))
  })
  it('shows the fields marked for lists next to the record, in the queue and in the owners list, a dash when empty', async () => {
    const shown = [field(1, 'property_no', { listColumn: true }), field(2, 'record_no', { listColumn: true })]
    const pending: Ownership = { ...own, id: 12, state: 'pending', documentIds: [6], fields: { record_no: '54009687' } }
    mockApi({ ...routes, 'GET /admin/fields': { body: { items: shown, max: 100 } },
      'GET /admin/premises/21': { body: { premise, residents: [] } },
      'GET /admin/stock/1': { body: { house: houses[0], rules: [], premises: [premise], entrances: [] } },
      'GET /admin/premises/21/property': { body: card },
      'GET /admin/property/queue': { body: { items: [{ kind: 'ownership', ownership: pending, poa: null, premise, owner: ivan, documents: [],
        shares: { day: '2026-12-01', sum: '0/1', ok: false }, grantorOwns: true }], total: 1 } },
      'GET /admin/property/owners': { body: { items: [{ ...ivan, records: [{ id: 11, premise, share: '1/1', fields: { property_no: '2892570380000' } }] }], total: 1 } },
    })
    const { unmount } = renderApp('/admin/premises/21')
    expect(await screen.findByTestId('columns-11')).toHaveTextContent('№ майна: 2892570380000 · № запису: —')
    expect(screen.getByTestId('edit-fields-11')).toBeInTheDocument()
    unmount()
    const queue = renderApp('/admin/property')
    await queue.user.click(await screen.findByTestId('queue-item'))
    const detail = await screen.findByTestId('queue-detail')
    expect(within(detail).getByText('54009687')).toBeInTheDocument()
    expect(within(detail).getByText('—')).toBeInTheDocument()
    expect(within(detail).getByTestId('edit-fields-12')).toHaveTextContent(f.values) // fill the numbers next to the scan
    queue.unmount()
    renderApp('/admin/property/owners')
    const tree = await screen.findByTestId('owner-records-1')
    expect(tree).toHaveTextContent('21')
    expect(tree).toHaveTextContent('№ майна: 2892570380000')
    expect(tree).toHaveTextContent('№ запису: —')
  })
  it('lists an owner of many premises in address order, folding all but the first three', async () => {
    const recs = ['12', '3', '40', '7', '1'].map((n, i) => ({ id: 30 + i, premise: { ...premise, id: 50 + i, number: n }, share: '1/1', fields: {} }))
    mockApi({ ...routes, 'GET /admin/fields': { body: { items: [], max: 100 } },
      'GET /admin/property/owners': { body: { items: [{ ...ivan, records: recs }], total: 1 } } })
    const { user } = renderApp('/admin/property/owners')
    const tree = await screen.findByTestId('owner-records-1')
    const shown = () => within(tree).getAllByTestId(/^owner-record-/).map((e) => e.getAttribute('data-testid'))
    expect(shown()).toEqual(['owner-record-34', 'owner-record-31', 'owner-record-33']) // кв. 1, 3, 7
    await user.click(within(tree).getByTestId('owner-records-more-1'))
    expect(shown()).toEqual(['owner-record-34', 'owner-record-31', 'owner-record-33', 'owner-record-30', 'owner-record-32'])
  })
})
