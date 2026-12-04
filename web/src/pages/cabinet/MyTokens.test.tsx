import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { MyToken } from '../../api/myTokens'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { renderApp } from '../../test/render'
import { residentRoutes } from '../../test/fixtures'

const ha: MyToken = {
  id: 7, name: 'Home Assistant', tokenPrefix: 'hl_usr_AbCdE', createdAt: '2026-12-04T10:00:00Z', expiresAt: null,
  lastUsedAt: null, revokedAt: null, active: true,
}

describe('MyTokensPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('makes a token and shows it once', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/tokens': { body: { items: [], canCreate: true, extPath: '/api/v1/ext/' } },
      'POST /me/tokens': { status: 201, body: { token: 'hl_usr_AbCdEfGh', item: ha } },
    })
    const { user } = renderApp('/my/tokens')
    expect(await screen.findByText(uk.myTokens.empty)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: uk.myTokens.add }))
    await user.type(await screen.findByLabelText(uk.myTokens.name, { exact: false }), 'Home Assistant')
    await user.click(screen.getByRole('button', { name: uk.myTokens.create }))
    await waitFor(() => expect(callsTo(calls, 'POST /me/tokens')[0]?.body).toEqual({ name: 'Home Assistant', expiresAt: null }))
    expect(await screen.findByTestId('my-token')).toHaveTextContent('hl_usr_AbCdEfGh')
  })

  it('revokes a token after a confirmation', async () => {
    const { calls } = mockApi({
      ...residentRoutes,
      'GET /me/tokens': { body: { items: [ha], canCreate: true, extPath: '/api/v1/ext/' } },
      'DELETE /me/tokens/7': { status: 204 },
    })
    const { user } = renderApp('/my/tokens')
    const card = await screen.findByTestId('token-7')
    await user.click(within(card).getByRole('button', { name: uk.myTokens.revoke }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'DELETE /me/tokens/7')).toHaveLength(1))
  })

  it('tells someone who is not a resident yet why they cannot make one', async () => {
    mockApi({ ...residentRoutes, 'GET /me/tokens': { body: { items: [], canCreate: false, extPath: '/api/v1/ext/' } } })
    renderApp('/my/tokens')
    expect(await screen.findByText(uk.myTokens.residentsOnly)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: uk.myTokens.add })).not.toBeInTheDocument()
  })
})
