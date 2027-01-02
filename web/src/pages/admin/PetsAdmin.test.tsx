import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { AdminPet, AdminPetCall, PetSettings } from '../../api/pets'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, penaltiesModule } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const pet: AdminPet = { id: 4, kind: 'dog', about: 'Лара, руда такса', photoId: 0, photoUrl: '', tag: 'A40417', hasQr: true, showPhone: false, household: false,
  createdAt: '2027-01-01T10:00:00Z', owner: { id: 7, firstName: 'Олена', lastName: 'Коваль' } }
const call: AdminPetCall = { id: 9, via: 'photo', kind: 'dog', note: 'Біля арки', photoUrl: '/api/v1/files/3', mapLink: '', state: 'answered', answer: 'coming', announced: true,
  createdAt: '2027-01-01T10:00:00Z', expiresAt: '2027-01-02T10:00:00Z', finder: { id: 5, name: 'Іван Бондар', premises: 'кв. 40' },
  owners: [{ id: 7, name: 'Олена Коваль', premises: 'кв. 12', answer: 'coming' }] }
const settings: PetSettings = { qrCalls: true, personPerDay: 5, waitMinutes: 15, announceLabelId: 0, callHours: 24 }

describe('pets admin', () => {
  it('lists the pets, the found animals and saves the settings', async () => {
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/modules': { body: [penaltiesModule({ code: 'pets', nameKey: 'modules.pets.name', enabled: true })] },
      'GET /admin/pets': { body: { items: [pet], total: 1 } },
      'GET /admin/pet-calls': { body: { items: [call], total: 1 } },
      'GET /admin/pets/settings': { body: settings },
      'PUT /admin/pets/settings': (req) => ({ body: req.body }),
      'GET /admin/labels': { body: [] },
    })
    const { user } = renderApp('/admin/modules/pets')
    const row = await screen.findByTestId('admin-pet-4')
    expect(within(row).getByText('A40417')).toBeInTheDocument()
    expect(within(row).getByText('Олена Коваль')).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: uk.admin.pets.tabs.calls }))
    const found = await screen.findByTestId('admin-pet-call-9')
    expect(within(found).getByText(new RegExp(uk.admin.pets.calls.answers.mine))).toBeInTheDocument()
    expect(within(found).getByText(uk.admin.pets.calls.announced)).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: uk.admin.pets.tabs.settings }))
    await user.click(await screen.findByTestId('setting-qrCalls'))
    await user.click(screen.getByTestId('pet-settings-save'))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/pets/settings')[0]?.body).toEqual({ ...settings, qrCalls: false }))
    expect(await screen.findByText(uk.admin.pets.settings.saved)).toBeInTheDocument()
  }, 15000)
})
