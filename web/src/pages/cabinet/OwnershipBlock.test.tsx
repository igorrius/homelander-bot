import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyPremise, MyRecord } from '../../api/myProperty'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const p = uk.cabinet.property
const propertyOn = { 'GET /modules': { body: [{ code: 'property', nav: [] }] } }

const rec = (over: Partial<MyRecord> = {}): MyRecord => ({
  kind: 'ownership', id: 7, state: 'verified', rejectReason: '', fromCabinet: false, share: '1/3', validFrom: '2019-03-12', validTo: null,
  documents: [{ id: 5, kind: 'extract', fileName: 'extract-12.pdf', size: 120000 }], withdrawable: false,
  createdAt: '2026-11-30T10:00:00Z', updatedAt: '2026-11-30T10:00:00Z', ...over,
})

const premise = (over: Partial<MyPremise> = {}): MyPremise => ({
  premiseId: 21, resident: true, houseName: 'House A', number: '12', type: 'apartment', records: [rec()], summary: { verified: 1, total: 2 }, ...over,
})

function routes(premises: MyPremise[], more: Record<string, unknown> = {}) {
  return { ...residentRoutes, ...propertyOn, 'GET /me/property': { body: { premises } }, ...more }
}

const pdf = (name: string, size = 2000, type = 'application/pdf') => {
  const f = new File(['%PDF-1.4'], name, { type })
  Object.defineProperty(f, 'size', { value: size })
  return f
}

describe('Ownership documents in My home', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists own records with states, the reason of a rejection and the co-owner count', async () => {
    mockApi(routes([premise({ records: [rec(), rec({ kind: 'poa', id: 8, share: undefined, grantor: 'Григорій Савчук', scope: 'Голосування',
      state: 'rejected', rejectReason: 'Скан нечитабельний', validFrom: '2025-01-15', validTo: '2027-12-31', documents: [] })] })]))
    renderApp('/my')
    const block = await screen.findByTestId('ownership-21')
    expect(within(block).getByText(p.title)).toBeInTheDocument()
    expect(within(block).getByText('Власник · частка 1/3')).toBeInTheDocument()
    expect(within(block).getByText('з 12.03.2019')).toBeInTheDocument()
    expect(within(block).getByText(p.state.verified)).toBeInTheDocument()
    expect(within(block).getByText('Довіреність від Григорій Савчук')).toBeInTheDocument()
    expect(within(block).getByText('15.01.2025 – 31.12.2027')).toBeInTheDocument()
    expect(within(block).getByText('Причина: Скан нечитабельний')).toBeInTheDocument()
    expect(within(block).getByText('extract-12.pdf')).toBeInTheDocument()
    expect(within(block).getByTestId('co-owners')).toHaveTextContent('Перевірено власників: 1 з 2')
    expect(within(block).queryByTestId('withdraw')).not.toBeInTheDocument()
  })

  it('is hidden while the Property module is off', async () => {
    const { calls } = mockApi({ ...residentRoutes, 'GET /me/property': { body: { premises: [premise()] } } })
    renderApp('/my')
    await screen.findByTestId('cabinet-home-11')
    expect(screen.queryByTestId('ownership-21')).not.toBeInTheDocument()
    expect(callsTo(calls, 'GET /me/property')).toHaveLength(0)
  })

  it('shows premises with records outside the residencies, without Submit', async () => {
    mockApi(routes([premise({ records: [], summary: null }), premise({ premiseId: 40, resident: false, houseName: 'House B', number: '7', summary: null })]))
    renderApp('/my')
    const other = await screen.findByTestId('cabinet-records-40')
    expect(within(other).getByText('House B · кв. 7')).toBeInTheDocument()
    expect(within(other).queryByTestId('submit-documents')).not.toBeInTheDocument()
    expect(within(screen.getByTestId('ownership-21')).getByText(p.empty)).toBeInTheDocument()
  })

  it('sends an owner submission with its files', async () => {
    const { calls } = mockApi(routes([premise({ records: [], summary: null })], {
      'POST /me/property/submissions': { status: 201, body: rec({ state: 'pending', fromCabinet: true, withdrawable: true }) },
    }))
    const { user } = renderApp('/my')
    await user.click(await screen.findByTestId('submit-documents'))
    const form = await screen.findByTestId('submit-modal')
    await user.click(within(form).getByTestId('submit-send'))
    expect(within(form).getByText(p.form.noFiles)).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/property/submissions')).toHaveLength(0)
    await user.type(within(form).getByLabelText(`${uk.admin.property.share} 2`), '{backspace}2')
    await user.type(within(form).getByRole('textbox', { name: new RegExp(p.form.ownerSince) }), '05.04.2021')
    const input = form.querySelector('input[type=file]') as HTMLInputElement
    await user.upload(input, [pdf('витяг.pdf'), pdf('стор-2.png', 3000, 'image/png')])
    expect(within(form).getByText('витяг.pdf')).toBeInTheDocument()
    await user.click(within(form).getByTestId('submit-send'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/property/submissions')).toHaveLength(1))
    const body = callsTo(calls, 'POST /me/property/submissions')[0].body as FormData
    expect(body.get('premiseId')).toBe('21')
    expect(body.get('kind')).toBe('ownership')
    expect(body.get('shareNum')).toBe('1')
    expect(body.get('shareDen')).toBe('2')
    expect(body.get('validFrom')).toBe('2021-04-05')
    expect(body.get('documentKind')).toBe('extract')
    expect(body.getAll('files').map((f) => (f as File).name)).toEqual(['витяг.pdf', 'стор-2.png'])
    await waitFor(() => expect(screen.queryByTestId('submit-modal')).not.toBeInTheDocument())
  })

  it('needs the grantor and refuses a file over 10 MB before sending a power of attorney', async () => {
    const { calls } = mockApi(routes([premise({ records: [], summary: null })]))
    const { user } = renderApp('/my')
    await user.click(await screen.findByTestId('submit-documents'))
    const form = await screen.findByTestId('submit-modal')
    await user.click(within(form).getByRole('radio', { name: p.form.kindPoa }))
    expect(within(form).getByDisplayValue(p.form.scopeDefault)).toBeInTheDocument()
    await user.upload(form.querySelector('input[type=file]') as HTMLInputElement, [pdf('big.pdf', 11 * 1024 * 1024)])
    await user.click(within(form).getByTestId('submit-send'))
    expect(within(form).getByText(p.form.fileSize)).toBeInTheDocument()
    expect(within(form).getAllByText(uk.validation.required).length).toBeGreaterThan(0)
    expect(callsTo(calls, 'POST /me/property/submissions')).toHaveLength(0)
  })

  it('sends a power of attorney with the attestation the representative confirmed', async () => {
    const { calls } = mockApi(routes([premise({ records: [], summary: null })], {
      'GET /me/attestations/property.verification': { body: { documentId: 31, version: 1, html: '<p>Довіритель погодився.</p>' } },
      'POST /me/property/submissions': { status: 201, body: rec({ kind: 'poa', state: 'pending' }) },
    }))
    const { user } = renderApp('/my')
    await user.click(await screen.findByTestId('submit-documents'))
    const form = await screen.findByTestId('submit-modal')
    await user.click(within(form).getByRole('radio', { name: p.form.kindPoa }))
    await user.type(within(form).getByRole('textbox', { name: new RegExp(p.form.grantor) }), 'Іван Зразок')
    await user.upload(form.querySelector('input[type=file]') as HTMLInputElement, [pdf('poa.pdf')])
    await user.click(within(form).getByTestId('submit-send'))
    expect(callsTo(calls, 'POST /me/property/submissions')).toHaveLength(0)
    await user.click(await within(form).findByRole('checkbox', { name: p.form.attest }))
    await user.click(within(form).getByTestId('submit-send'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/property/submissions')).toHaveLength(1))
    const body = callsTo(calls, 'POST /me/property/submissions')[0].body as FormData
    expect(body.get('attestationDocumentId')).toBe('31')
    expect(body.get('grantor')).toBe('Іван Зразок')
  })

  it('stops offering more files after five', async () => {
    mockApi(routes([premise({ records: [], summary: null })]))
    const { user } = renderApp('/my')
    await user.click(await screen.findByTestId('submit-documents'))
    const form = await screen.findByTestId('submit-modal')
    await user.upload(form.querySelector('input[type=file]') as HTMLInputElement, [1, 2, 3, 4, 5].map((i) => pdf(`p${i}.pdf`)))
    expect(within(form).queryByTestId('add-files')).not.toBeInTheDocument()
  })

  it('withdraws an own pending submission after confirming', async () => {
    const { calls } = mockApi(routes([premise({ summary: null, records: [rec({ state: 'pending', fromCabinet: true, withdrawable: true })] })], {
      'DELETE /me/property/ownership/7': { status: 204 },
    }))
    const { user } = renderApp('/my')
    const row = await screen.findByTestId('my-record-ownership-7')
    expect(within(row).getByText(/чекає на перевірку/)).toBeInTheDocument()
    await user.click(within(row).getByTestId('withdraw'))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /me/property/ownership/7')).toHaveLength(1))
  })
})
