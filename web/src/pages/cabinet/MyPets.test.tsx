import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { MyPet, MyPetCall, MyPetCalls } from '../../api/pets'
import { petTag } from '../../lib/petTag'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const nav = [{ code: 'pets', nav: [{ key: 'pets', path: '/my/pets', labelKey: 'cabinet.nav.pets', icon: 'paw' }] }]
const lara: MyPet = { id: 4, kind: 'dog', about: 'Лара, руда такса', photoId: 0, photoUrl: '', tag: 'A40417', hasQr: false, showPhone: false, household: false, owner: '',
  createdAt: '2027-01-01T10:00:00Z', qrOn: true, qrLink: '' }
const alone = { 'GET /me/pets/household': { body: { names: [] } } }
const none: MyPetCalls = { made: [], received: [], found: [], announces: false }
const call: MyPetCall = { id: 9, via: 'photo', kind: 'dog', note: 'Біля арки', photoUrl: '/api/v1/files/3', mapLink: '', state: 'open', answer: '', announced: false,
  createdAt: '2027-01-01T10:00:00Z', expiresAt: '2027-01-02T10:00:00Z', live: true, owners: 2, answeredBy: null, about: '', myAnswer: '',
  answers: ['coming', 'cant'], finder: null }

describe('my pets', () => {
  it('adds a pet with its photo and the code of its tag', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      ...alone,
      'GET /me/pets': { body: [] },
      'GET /me/pet-calls': { body: none },
      'POST /me/pets/photo': { status: 201, body: { photoId: 3, photoUrl: '/api/v1/files/3' } },
      'POST /me/pets': (req) => (req.body as { tag: string }).tag === '1'
        ? { status: 422, body: { error: { code: 'validation', fields: { tag: 'invalid' } } } } : { status: 201, body: lara },
    })
    const { user } = renderApp('/my/pets')
    await user.click(await screen.findByTestId('pet-add'))
    await user.type(await screen.findByTestId('pet-about'), ' Лара, руда такса ')
    const photo = document.querySelector<HTMLInputElement>('input[type=file][accept*="image/png"]')
    await user.upload(photo!, new File(['x'], 'lara.png', { type: 'image/png' }))
    expect(await screen.findByTestId('pet-photo')).toHaveAttribute('src', '/api/v1/files/3')
    await user.type(screen.getByTestId('pet-code'), '1')
    await user.click(screen.getByTestId('pet-save'))
    expect(await screen.findByText(uk.pets.code.invalid)).toBeInTheDocument()
    await user.clear(screen.getByTestId('pet-code'))
    await user.type(screen.getByTestId('pet-code'), 'A40417')
    await user.click(screen.getByTestId('pet-save'))
    await waitFor(() => expect(screen.queryByTestId('pet-save')).not.toBeInTheDocument())
    expect(callsTo(calls, 'POST /me/pets').at(-1)?.body).toEqual({ kind: 'dog', about: 'Лара, руда такса', photoId: 3, tag: 'A40417', showPhone: false, household: false })
  }, 15000)

  it('shares a pet with the people at home, and leaves the owner\'s choices to the owner', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/pets/household': { body: { names: ['Ірина'] } },
      'GET /me/pets': { body: [{ ...lara, household: true, owner: 'Ірина', qrLink: 'https://example.org/c/abc' }] },
      'GET /me/pet-calls': { body: none },
      'POST /me/pets': { status: 201, body: lara },
      'PATCH /me/pets/4': { body: lara },
    })
    const { user } = renderApp('/my/pets')
    const card = await screen.findByTestId('pet-4')
    expect(within(card).getByText(uk.pets.sharedBy.replace('{{name}}', 'Ірина'))).toBeInTheDocument()
    expect(within(card).queryByRole('button', { name: uk.pets.remove })).not.toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: uk.pets.edit }))
    await user.type(await screen.findByTestId('pet-about'), '!')
    expect(screen.queryByTestId('pet-household')).not.toBeInTheDocument()
    await user.click(screen.getByTestId('pet-save'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /me/pets/4')[0]?.body).toMatchObject({ about: `${lara.about}!`, household: true }))
    await waitFor(() => expect(screen.queryByTestId('pet-save')).not.toBeInTheDocument())
    // A new one is shared unless they say otherwise.
    await user.click(screen.getByTestId('pet-add'))
    await waitFor(() => expect(screen.getByTestId('pet-household')).toBeChecked())
    await user.type(screen.getByTestId('pet-about'), 'Рекс')
    await user.click(screen.getByTestId('pet-save'))
    await waitFor(() => expect(callsTo(calls, 'POST /me/pets')[0]?.body).toMatchObject({ about: 'Рекс', household: true }))
  }, 15000)

  it('tells an owner by the tag, and offers a photo when nobody registered it', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/pets': { body: [] },
      'GET /me/pet-calls': { body: { ...none, announces: true } },
      'POST /me/pets/photo': { status: 201, body: { photoId: 3, photoUrl: '/api/v1/files/3' } },
      'POST /me/pet-calls': (req) => 'code' in (req.body as object)
        ? { status: 422, body: { error: { code: 'validation', fields: { code: 'not_registered' } } } } : { status: 201, body: call },
    })
    const { user } = renderApp('/my/pets')
    await user.click(await screen.findByTestId('pet-found'))
    expect(await screen.findByTestId('found-send')).toBeDisabled()
    await user.type(screen.getByTestId('pet-code'), 'B11111')
    await user.click(screen.getByTestId('found-send'))
    expect(await screen.findByText(uk.pets.code.not_registered)).toBeInTheDocument()
    await user.click(screen.getByText(uk.pets.found.noTag))
    expect(screen.getByText(uk.pets.found.photoIntroChat)).toBeInTheDocument()
    await user.click(screen.getByText(uk.pets.kinds.cat))
    await user.upload(document.querySelector<HTMLInputElement>('input[type=file]')!, new File(['x'], 'cat.png', { type: 'image/png' }))
    await screen.findByTestId('pet-photo')
    await user.type(screen.getByTestId('found-note'), 'Біля арки')
    await user.click(screen.getByTestId('found-send'))
    await waitFor(() => expect(screen.queryByTestId('found-send')).not.toBeInTheDocument())
    expect(callsTo(calls, 'POST /me/pet-calls').map((c) => c.body)).toEqual([{ code: 'B11111', note: '' }, { kind: 'cat', photoId: 3, note: 'Біля арки' }])
  }, 15000)

  it('opens the form of a found animal by the link from the bot', async () => {
    mockApi({ ...residentRoutes, 'GET /me/pets': { body: [] }, 'GET /me/pet-calls': { body: none } })
    renderApp('/my/pets?found=1')
    expect(await screen.findByTestId('found-send')).toBeInTheDocument()
  })

  it('claims a found animal from the cabinet home', async () => {
    let mine = false
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /modules': { body: nav },
      'GET /me/pet-calls': () => ({ body: { ...none, received: [mine
        ? { ...call, state: 'answered', answer: 'coming', myAnswer: 'coming', answers: ['phone'], finder: { id: 5, name: 'Іван Бондар', premises: 'кв. 40' } } : call] } }),
      'POST /me/pet-calls/9/answer': () => { mine = true; return { status: 204 } },
    })
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('pet-call-9')
    expect(within(card).getByText(uk.pets.calls.isYours.dog)).toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: uk.pets.calls.answer.mine }))
    expect(await within(card).findByText('Іван Бондар, кв. 40')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /me/pet-calls/9/answer')[0]?.body).toEqual({ answer: 'coming' })
  }, 15000)

  it('makes a code, saves the round tag and shows the phone only when asked', async () => {
    const saved: Blob[] = []
    URL.createObjectURL = vi.fn((b: Blob) => { saved.push(b); return 'blob:qr' })
    URL.revokeObjectURL = vi.fn()
    let link = ''
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/pets': () => ({ body: [{ ...lara, qrLink: link }] }),
      'GET /me/pet-calls': { body: none },
      'POST /me/pets/4/qr': () => { link = 'https://example.org/c/abc'; return { body: { ...lara, qrLink: link } } },
      'PATCH /me/pets/4': { body: lara },
    })
    const { user } = renderApp('/my/pets')
    await user.click(await screen.findByTestId('pet-qr-4'))
    await user.click(await screen.findByTestId('pet-qr-make'))
    await user.click(await screen.findByTestId('pet-qr-tag-svg'))
    await waitFor(() => expect(saved.map((b) => b.type)).toEqual(['image/svg+xml']))
    await user.click(screen.getByTestId('pet-show-phone'))
    await waitFor(() => expect(callsTo(calls, 'PATCH /me/pets/4')[0]?.body).toEqual({ kind: 'dog', about: lara.about, photoId: 0, tag: 'A40417', showPhone: true, household: false }))
  }, 15000)

  it('draws the tag with its real size, a hole and the code inside', () => {
    const qr = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    qr.setAttribute('viewBox', '0 0 29 29')
    const tag = petTag(qr)
    expect(tag.svg).toContain('width="32mm"')
    expect(new DOMParser().parseFromString(tag.svg, 'image/svg+xml').querySelector('svg svg')?.getAttribute('viewBox')).toBe('0 0 29 29')
    expect(qr.hasAttribute('x')).toBe(false)
  })
})
