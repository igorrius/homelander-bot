import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../../i18n'
import uk from '../../../locales/uk.json'
import type { Owner, Ownership, PowerOfAttorney, PremiseProperty, PropertyDocument, QueueItem } from '../../../api/property'
import type { AdminModule } from '../../../api/types'
import { callsTo, mockApi } from '../../../test/api'
import { admin as meAdmin, adminRoutes, houses, premiseOf } from '../../../test/fixtures'
import { renderApp } from '../../../test/render'

const p = uk.admin.property

function propertyModule(over: Partial<AdminModule> = {}): AdminModule {
  return { code: 'property', nameKey: 'modules.property.name', descriptionKey: 'modules.property.description', enabled: true,
    defaultEnabled: true, updatedAt: null, updatedBy: null, ...over }
}

const premise = premiseOf({ id: 21, houseId: 1, houseName: 'House A', number: '21', type: 'apartment' }, { floor: 3, origin: 'rule' })
const ivan: Owner = { id: 1, kind: 'person', name: 'Ivan Sample', userId: null, userName: '', notes: 'lives abroad', premises: 1, hasTaxId: false, createdAt: '2026-11-01T10:00:00Z' }
const olena: Owner = { ...ivan, id: 2, name: 'Olena Sample', notes: '' }
const check = { verifiedBy: null, verifiedAt: null, rejectReason: '', source: 'admin' as const, createdBy: { id: 1, name: 'Adam Admin' }, createdAt: '2026-11-30T10:00:00Z',
  updatedAt: '2026-11-30T10:00:00Z' }
const own = (id: number, owner: Owner, num: number, den: number, over: Partial<Ownership> = {}): Ownership => ({
  id, premiseId: 21, ownerId: owner.id, share: `${num}/${den}`, shareNum: num, shareDen: den, validFrom: '2020-01-01', validTo: null,
  state: 'verified', documentIds: [5], ...check, ...over,
})
const doc = (id: number, over: Partial<PropertyDocument> = {}): PropertyDocument => ({
  id, premiseId: 21, kind: 'extract', fileName: `extract-${id}.pdf`, contentType: 'application/pdf', size: 120000, uploadedBy: { id: 1, name: 'Adam Admin' },
  uploadedAt: '2026-11-30T10:00:00Z', deleted: null, backedUp: true, backupDest: 's3', ownershipIds: [11], poaIds: [], ...over,
})
const queueItem = (over: Partial<QueueItem> = {}): QueueItem => ({
  kind: 'ownership', ownership: own(12, olena, 1, 3, { state: 'pending', documentIds: [6] }), poa: null, premise, owner: olena,
  documents: [doc(6, { ownershipIds: [12] })], shares: { day: '2026-12-01', sum: '1/3', ok: false }, grantorOwns: true, ...over,
})

const routes = {
  ...adminRoutes,
  'GET /admin/modules': { body: [propertyModule()] },
  'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, disabledUsers: 0, rejectedUsers: 0, pendingProperty: 3 } },
}

describe('Property', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows Property in the menu with the number to check, and hides it when the module is off', async () => {
    mockApi({ ...routes, 'GET /admin/property/queue': { body: { items: [], total: 0 } } })
    // Not on the Overview, whose own list names the ownership checks too.
    const { unmount } = renderApp('/admin/users')
    const link = await screen.findByRole('link', { name: new RegExp(uk.admin.nav.property) })
    expect(link).toHaveTextContent('3')
    unmount()
    mockApi({ ...routes, 'GET /admin/modules': { body: [propertyModule({ enabled: false })] } })
    renderApp('/admin/users')
    await screen.findByRole('link', { name: new RegExp(uk.admin.nav.stock) })
    expect(screen.queryByRole('link', { name: new RegExp(uk.admin.nav.property) })).toBeNull()
  })

  it('opens a queue item next to its document and verifies it', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/queue': { body: { items: [queueItem()], total: 1 } },
      'POST /admin/property/ownerships/12/verify': { body: own(12, olena, 1, 3) } })
    const { user } = renderApp('/admin/property')
    await user.click(await screen.findByTestId('queue-item'))
    const detail = await screen.findByTestId('queue-detail')
    expect(within(detail).getByText('1/3')).toBeInTheDocument()
    expect(within(detail).getByText(/1\/3, а не 1/)).toBeInTheDocument()
    expect(within(screen.getByTestId('document-viewer')).getByText(/extract-6\.pdf/)).toBeInTheDocument()
    await user.click(within(detail).getByTestId('verify'))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/property/ownerships/12/verify')).toHaveLength(1))
  })

  it('marks a power of attorney a resident sent from the cabinet and warns when its owner is not on record', async () => {
    const poa: PowerOfAttorney = { id: 4, premiseId: 21, ownerId: olena.id, repUserId: 9, repUserName: 'Ivan Resident', repName: '', scope: 'voting',
      validFrom: '2025-01-01', validTo: null, documentIds: [6], ...check, state: 'pending', source: 'cabinet' }
    mockApi({ ...routes, 'GET /admin/property/queue': { body: { items: [queueItem({ kind: 'poa', ownership: null, poa, grantorOwns: false })], total: 1 } } })
    const { user } = renderApp('/admin/property')
    const row = await screen.findByTestId('queue-item')
    expect(within(row).getByText(p.fromCabinet)).toBeInTheDocument()
    await user.click(row)
    const detail = await screen.findByTestId('queue-detail')
    expect(within(detail).getByTestId('from-cabinet')).toBeInTheDocument()
    expect(within(detail).getByTestId('grantor-warning')).toHaveTextContent(p.grantorNotOnRecord)
  })

  it('cannot verify without a document', async () => {
    mockApi({ ...routes, 'GET /admin/property/queue': { body: { items: [queueItem({ documents: [] })], total: 1 } } })
    const { user } = renderApp('/admin/property')
    await user.click(await screen.findByTestId('queue-item'))
    expect(await screen.findByTestId('verify')).toBeDisabled()
  })

  it('rejects with a reason only', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/queue': { body: { items: [queueItem()], total: 1 } },
      'POST /admin/property/ownerships/12/reject': { body: own(12, olena, 1, 3, { state: 'rejected' }) } })
    const { user } = renderApp('/admin/property?item=o12')
    await user.click(await screen.findByRole('button', { name: p.reject }))
    const dialog = await screen.findByTestId('reason-modal')
    const confirm = within(dialog).getByRole('button', { name: p.reject.replace('…', '') })
    expect(confirm).toBeDisabled()
    await user.type(within(dialog).getByRole('textbox'), 'The extract says 1/2')
    await user.click(confirm)
    await waitFor(() => expect(callsTo(calls, 'POST /admin/property/ownerships/12/reject')[0]?.body).toEqual({ reason: 'The extract says 1/2' }))
  })

  const card: PremiseProperty = {
    ownerships: [own(11, ivan, 1, 3), own(13, olena, 1, 3, { validTo: '2023-06-15' })],
    poas: [{ id: 3, premiseId: 21, ownerId: 1, repUserId: null, repUserName: '', repName: 'Petro Sample', scope: 'voting', validFrom: '2024-01-01',
      validTo: '2024-12-31', state: 'verified', documentIds: [], ...check }],
    documents: [doc(5), doc(7, { deleted: { by: { id: 1, name: 'Adam Admin' }, at: '2026-11-30T11:00:00Z', reason: 'a passport' }, ownershipIds: [] })],
    owners: [ivan, olena],
    shares: { day: '2026-12-01', sum: '1/3', ok: false },
  }
  const premiseRoutes = {
    ...routes,
    'GET /admin/premises/21': { body: { premise, residents: [] } },
    'GET /admin/stock/1': { body: { house: houses[0], rules: [], premises: [premise], entrances: [] } },
    'GET /admin/premises/21/property': { body: card },
    'GET /admin/property/owners': { body: { items: [ivan, olena], total: 2 } },
  }

  it('shows owners with shares, the shares warning, the history, powers of attorney and documents on the premise card', async () => {
    mockApi(premiseRoutes)
    const { user } = renderApp('/admin/premises/21')
    const owners = await screen.findByTestId('owners-card')
    expect(within(owners).getByText('Ivan Sample')).toBeInTheDocument()
    expect(within(owners).getByTestId('shares-warning')).toHaveTextContent('1/3')
    expect(await within(owners).findByText('Olena Sample')).not.toBeVisible() // closed: in the collapsed history
    await user.click(within(owners).getByRole('button', { name: /Історія \(1\)/ }))
    await waitFor(() => expect(within(owners).getByText('Olena Sample')).toBeVisible())
    // Owners on a date, typed as Ukrainians write dates: both held in 2021 (Olena sold in 2023).
    await user.type(await within(owners).findByRole('textbox', { name: p.onDate }), '01.03.2021')
    const onDate = await within(owners).findByTestId('owners-on-date')
    expect(onDate).toHaveTextContent('Ivan Sample · 1/3')
    expect(onDate).toHaveTextContent('Olena Sample · 1/3')
    expect(onDate).toHaveTextContent('2/3')
    expect(within(screen.getByTestId('poas-card')).getByRole('button', { name: /Закінчилися \(1\)/ })).toBeInTheDocument()
    const docs = screen.getByTestId('documents-card')
    expect(within(docs).getByRole('link', { name: 'extract-5.pdf' })).toHaveAttribute('href', '/api/v1/admin/property/documents/5/file')
    expect(within(docs).getByText(/a passport/)).toBeInTheDocument()
  })

  it('warns that changing the share of a verified record sends it back to checking', async () => {
    const { calls } = mockApi({ ...premiseRoutes, 'PATCH /admin/property/ownerships/11': { body: own(11, ivan, 1, 2, { state: 'pending' }) } })
    const { user } = renderApp('/admin/premises/21')
    const row = await screen.findByTestId('record-ownership-11')
    await user.click(within(row).getByRole('button', { name: p.edit }))
    await user.click(await screen.findByRole('menuitem', { name: p.edit }))
    const dialog = await screen.findByTestId('ownership-modal')
    expect(within(dialog).queryByText(p.resetWarning)).toBeNull()
    const den = within(dialog).getByRole('textbox', { name: `${p.share} 2` })
    await user.clear(den)
    await user.type(den, '2')
    expect(within(dialog).getByText(p.resetWarning)).toBeInTheDocument()
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/property/ownerships/11')[0]?.body).toMatchObject({ ownerId: 1, shareNum: 1, shareDen: 2 }))
  })

  it('records a power of attorney on a premise with nobody on record, naming its grantor', async () => {
    const empty: PremiseProperty = { ownerships: [], poas: [], documents: [], owners: [], shares: { day: '2026-12-01', sum: '0/1', ok: false } }
    const { calls } = mockApi({ ...premiseRoutes, 'GET /admin/premises/21/property': { body: empty },
      'POST /admin/property/poas': { status: 201, body: { ...card.poas[0], id: 4, state: 'pending' } } })
    const { user } = renderApp('/admin/premises/21')
    const add = await screen.findByTestId('add-poa')
    expect(add).toBeEnabled()
    await user.click(add)
    const dialog = await screen.findByTestId('poa-modal')
    expect(within(dialog).queryByTestId('grantor-mode')).toBeNull()
    expect(within(dialog).getByText(p.poaRightsHint)).toBeInTheDocument()
    await user.type(within(dialog).getByTestId('poa-grantor'), 'John Owner Sample')
    await user.type(within(dialog).getByRole('textbox', { name: p.repName }), 'Petro Sample')
    await user.type(within(dialog).getByRole('textbox', { name: p.scope }), 'manage the flat')
    await user.type(within(dialog).getByRole('textbox', { name: p.from }), '01.03.2026')
    await user.click(within(dialog).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/property/poas')[0]?.body).toMatchObject({
      premiseId: 21, grantor: 'John Owner Sample', repName: 'Petro Sample', scope: 'manage the flat', validFrom: '2026-03-01' }))
    expect(callsTo(calls, 'POST /admin/property/poas')[0]?.body).not.toHaveProperty('ownerId')
  })

  it('uploads a document with its kind and the records it backs', async () => {
    const { calls } = mockApi({ ...premiseRoutes, 'POST /admin/premises/21/documents': { status: 201, body: doc(9) } })
    const { user } = renderApp('/admin/premises/21')
    await user.click(await screen.findByRole('button', { name: p.upload }))
    const dialog = await screen.findByTestId('upload-modal')
    const file = new File(['%PDF-1.4'], 'scan.pdf', { type: 'application/pdf' })
    await user.upload(dialog.querySelector('input[type=file]') as HTMLInputElement, file)
    await user.click(within(dialog).getByRole('checkbox', { name: 'Ivan Sample · 1/3' }))
    await user.click(within(dialog).getByRole('button', { name: p.upload }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/premises/21/documents')).toHaveLength(1))
    const body = callsTo(calls, 'POST /admin/premises/21/documents')[0].body as FormData
    expect(body.get('kind')).toBe('extract')
    expect(body.get('ownershipIds')).toBe('11')
    expect((body.get('file') as File).name).toBe('scan.pdf')
  })

  it('asks the admin to attest before uploading someone else\'s papers', async () => {
    const { calls } = mockApi({ ...premiseRoutes, 'POST /admin/premises/21/documents': { status: 201, body: doc(9) },
      'GET /me/attestations/property.verification': { body: { documentId: 31, version: 1, html: '<p>The person knows.</p>' } } })
    const { user } = renderApp('/admin/premises/21')
    await user.click(await screen.findByRole('button', { name: p.upload }))
    const dialog = await screen.findByTestId('upload-modal')
    await user.upload(dialog.querySelector('input[type=file]') as HTMLInputElement, new File(['%PDF-1.4'], 'scan.pdf', { type: 'application/pdf' }))
    await user.click(within(dialog).getByRole('checkbox', { name: 'Ivan Sample · 1/3' }))
    const attest = await within(dialog).findByRole('checkbox', { name: p.attest })
    await user.click(within(dialog).getByRole('button', { name: p.upload }))
    expect(await within(dialog).findByText(uk.validation.required)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /admin/premises/21/documents')).toHaveLength(0)
    await user.click(attest)
    await user.click(within(dialog).getByRole('button', { name: p.upload }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/premises/21/documents')).toHaveLength(1))
    expect((callsTo(calls, 'POST /admin/premises/21/documents')[0].body as FormData).get('attestationDocumentId')).toBe('31')
  })

  it('colours the floor grid by ownership', async () => {
    const { calls } = mockApi({ ...premiseRoutes, 'GET /admin/property/states': { body: { 21: 'pending' } } })
    const { user } = renderApp('/admin/stock/1')
    await user.click(await screen.findByRole('radio', { name: uk.admin.stock.byOwnership }))
    await waitFor(() => expect(callsTo(calls, 'GET /admin/property/states')[0]?.query.get('house')).toBe('1'))
    expect(await within(screen.getByTestId('grid-legend')).findByText(p.grid.pending)).toBeInTheDocument()
  })

  it('links an owner to a suggested user', async () => {
    const { calls } = mockApi({ ...routes,
      'GET /admin/property/owners/1': { body: { owner: ivan, ownerships: [own(11, ivan, 1, 3)], poas: [], premises: { 21: premise } } },
      'GET /admin/property/owners/1/suggestions': { body: [{ id: 8, name: 'Ivan Sample', phone: '+380500000008' }] },
      'PATCH /admin/property/owners/1': { body: { owner: { ...ivan, userId: 8, userName: 'Ivan Sample' }, ownerships: [], poas: [], premises: {} } },
    })
    const { user } = renderApp('/admin/property/owners/1')
    const records = await screen.findByTestId('owner-records')
    expect(within(records).getByText(/1\/3/)).toBeInTheDocument()
    await user.click(within(await screen.findByTestId('owner-suggestions')).getByRole('button', { name: /\+380500000008/ }))
    await waitFor(() => expect(callsTo(calls, 'PATCH /admin/property/owners/1')[0]?.body).toEqual({ userId: 8 }))
  })

  it('searches owners', async () => {
    const { calls } = mockApi({ ...routes, 'GET /admin/property/owners': (req) => ({ body: req.query.get('q') === 'olena'
      ? { items: [olena], total: 1 } : { items: [ivan, olena], total: 2 } }) })
    const { user } = renderApp('/admin/property/owners')
    expect(await screen.findByRole('link', { name: 'Ivan Sample' })).toBeInTheDocument()
    await user.type(screen.getByRole('textbox', { name: p.search }), 'olena')
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Ivan Sample' })).toBeNull())
    expect(callsTo(calls, 'GET /admin/property/owners').some((c) => c.query.get('q') === 'olena')).toBe(true)
  })
  it('keeps rejected and ended records in the owner card history', async () => {
    mockApi({ ...routes,
      'GET /admin/property/owners/1': { body: { owner: ivan, premises: { 21: premise }, poas: [], ownerships: [own(11, ivan, 1, 1),
        own(14, ivan, 1, 1, { state: 'rejected', rejectReason: 'duplicate' }), own(15, ivan, 1, 2, { validTo: '2019-12-31', validFrom: '2010-01-01' })] } },
      'GET /admin/property/owners/1/suggestions': { body: [] },
    })
    const { user } = renderApp('/admin/property/owners/1')
    const records = await screen.findByTestId('owner-records')
    expect(within(records).getByTestId('owner-record-11')).toBeInTheDocument()
    // The collapsed history is in the page but hidden; React adds it a moment after the rest.
    expect(await within(records).findByTestId('owner-record-14')).not.toBeVisible()
    expect(screen.queryByTestId('delete-owner')).toBeNull() // records name the card
    await user.click(within(records).getByRole('button', { name: /Історія \(2\)/ }))
    await waitFor(() => expect(within(records).getByText(/duplicate/)).toBeVisible())
    expect(within(records).getByTestId('owner-record-15')).toBeVisible()
  })

  it('deletes an owner card no record names, with a reason, and filters such cards', async () => {
    const empty: Owner = { ...olena, premises: 0 }
    const { calls } = mockApi({ ...routes,
      'GET /admin/property/owners/2': { body: { owner: empty, ownerships: [], poas: [], premises: {} } },
      'GET /admin/property/owners/2/suggestions': { body: [] },
      'DELETE /admin/property/owners/2': { status: 204 },
      'GET /admin/property/owners': (req) => ({ body: req.query.get('records') === 'none' ? { items: [empty], total: 1 } : { items: [ivan, empty], total: 2 } }),
      'GET /admin/fields': { body: { items: [], max: 100 } },
    })
    const { user } = renderApp('/admin/property/owners/2')
    await user.click(await screen.findByTestId('delete-owner'))
    const dialog = await screen.findByTestId('reason-modal')
    await user.type(within(dialog).getByRole('textbox', { name: p.reason }), 'moved to the real owner')
    await user.click(within(dialog).getByRole('button', { name: uk.common.delete }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /admin/property/owners/2')[0]?.body).toEqual({ reason: 'moved to the real owner' }))
    expect(await screen.findByRole('link', { name: 'Ivan Sample' })).toBeInTheDocument() // back on the list
    await user.click(screen.getByTestId('owners-field-filter'))
    await user.click(await screen.findByRole('option', { name: p.filterNoRecords }))
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Ivan Sample' })).toBeNull())
    expect(callsTo(calls, 'GET /admin/property/owners').some((c) => c.query.get('records') === 'none')).toBe(true)
  })

  it('shows an owner\'s tax number only on «Показати», and enters one', async () => {
    const withTax: Owner = { ...ivan, hasTaxId: true }
    const { calls } = mockApi({ ...routes,
      'GET /admin/property/owners/1': { body: { owner: withTax, premises: { 21: premise }, poas: [], ownerships: [own(11, ivan, 1, 1)] } },
      'GET /admin/property/owners/1/suggestions': { body: [] },
      'GET /admin/property/owners/1/tax-id': { body: { taxId: '1234567899' } },
      'PUT /admin/property/owners/1/tax-id': { status: 422, body: { error: { code: 'validation', fields: { taxId: 'taken' } } } },
    })
    const { user } = renderApp('/admin/property/owners/1')
    const box = await screen.findByTestId('owner-tax-id')
    expect(within(box).getByTestId('owner-tax-id-value')).toHaveTextContent('••••••••••')
    expect(callsTo(calls, 'GET /admin/property/owners/1/tax-id')).toHaveLength(0) // not fetched with the card
    await user.click(within(box).getByTestId('owner-tax-id-show'))
    expect(await within(box).findByText('1234567899')).toBeInTheDocument()
    await user.click(within(box).getByTestId('owner-tax-id-edit'))
    await user.type(await screen.findByTestId('owner-tax-id-input'), '1234567890')
    await user.click(screen.getByTestId('owner-tax-id-save'))
    expect(await screen.findByText(p.taxIdError.taken)).toBeInTheDocument()
    expect(callsTo(calls, 'PUT /admin/property/owners/1/tax-id')[0]?.body).toEqual({ taxId: '1234567890' })
  })

  it('shows only that a tax number is entered without property.sensitive', async () => {
    const me = { ...meAdmin, roles: [{ id: 4, key: 'r_p', name: 'Property' }], permissions: ['people.view', 'property.manage', 'staff'] }
    const { calls } = mockApi({ ...routes, 'GET /me': { body: me },
      'GET /admin/property/owners/1': { body: { owner: { ...ivan, hasTaxId: true }, premises: { 21: premise }, poas: [], ownerships: [own(11, ivan, 1, 1)] } },
      'GET /admin/property/owners/1/suggestions': { body: [] },
    })
    renderApp('/admin/property/owners/1')
    const box = await screen.findByTestId('owner-tax-id')
    expect(box).toHaveTextContent(p.taxIdSet)
    expect(within(box).queryByRole('button')).toBeNull()
    expect(callsTo(calls, 'GET /admin/property/owners/1/tax-id')).toHaveLength(0)
  })

  it('adds an owner who is not a user from the owners list and opens their card', async () => {
    const made: Owner = { ...olena, id: 3, name: 'Petro Sample', notes: 'abroad', premises: 0 }
    const { calls } = mockApi({ ...routes,
      'GET /admin/fields': { body: { items: [], max: 100 } },
      'POST /admin/property/owners': { body: { owner: made, ownerships: [], poas: [], premises: {} } },
      'GET /admin/property/owners/3': { body: { owner: made, ownerships: [], poas: [], premises: {} } },
      'GET /admin/property/owners/3/suggestions': { body: [] },
    })
    const { user } = renderApp('/admin/property/owners')
    await user.click(await screen.findByTestId('create-owner'))
    const dialog = await screen.findByTestId('owner-modal')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(p.ownerName) }), 'Petro Sample')
    await user.type(within(dialog).getByRole('textbox', { name: new RegExp(p.notes) }), 'abroad')
    await user.click(within(dialog).getByRole('button', { name: uk.common.add }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/property/owners')[0]?.body).toEqual({ kind: 'person', name: 'Petro Sample', notes: 'abroad' }))
    expect(await screen.findByTestId('add-record-hint')).toHaveTextContent(p.addRecordHint)
  })
})
