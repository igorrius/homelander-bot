import { screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes, site } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const routes = {
  ...adminRoutes,
  'GET /admin/site': { body: { ...site, availableLanguages: ['uk', 'en'] } },
  'GET /admin/languages': { body: [] },
}

describe('LanguagesPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('has its own item in the menu', async () => {
    mockApi(routes)
    renderApp('/admin/languages')
    expect(await screen.findByRole('link', { name: uk.admin.nav.languages })).toHaveAttribute('href', '/admin/languages')
    expect(await screen.findByText(uk.admin.languages.title)).toBeInTheDocument()
  })

  it('turns a language off, keeping the texts and the default language on', async () => {
    const { calls } = mockApi({ ...routes, 'PUT /admin/site': { body: site } })
    const { user } = renderApp('/admin/languages')
    expect(await screen.findByRole('checkbox', { name: uk.language.uk })).toBeDisabled()
    await user.click(screen.getByRole('checkbox', { name: uk.language.en }))
    await user.click(screen.getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/site')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/site')[0].body).toMatchObject({
      languages: ['uk'], defaultLocale: 'uk', communityName: { uk: 'Тестова громада', en: 'Test Community' },
    })
  })
})
