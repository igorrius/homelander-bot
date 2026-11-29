import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { mockApi } from '../../test/api'
import { residentRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

describe('SimplePagesCard', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('lists the pages a resident may read', async () => {
    mockApi({
      ...residentRoutes,
      'GET /modules': { body: [{ code: 'pages', nav: [] }] },
      'GET /simple-pages/visible': { body: [{ slug: 'rules', title: 'Правила чату', url: '/p/rules' }] },
    })
    renderApp('/my')
    expect(await screen.findByRole('link', { name: 'Правила чату' })).toHaveAttribute('href', '/p/rules')
    expect(screen.getByText(uk.cabinet.pages.title)).toBeInTheDocument()
  })

  it('is hidden when there is nothing to read', async () => {
    mockApi({ ...residentRoutes, 'GET /modules': { body: [{ code: 'pages', nav: [] }] }, 'GET /simple-pages/visible': { body: [] } })
    renderApp('/my')
    expect(await screen.findByRole('heading', { name: uk.cabinet.myHome.title })).toBeInTheDocument()
    expect(screen.queryByText(uk.cabinet.pages.title)).not.toBeInTheDocument()
  })
})
