import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactElement } from 'react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { callsTo, mockApi } from '../test/api'
import { renderWithProviders } from '../test/render'
import { SendInvite } from './SendInvite'

const render = (ui: ReactElement) => ({ ...renderWithProviders(ui), user: userEvent.setup() })
const fill = (s: string, count: number) => s.replace('{{count}}', String(count))
const labels = { body: [{ id: 3, name: 'мешканці', description: '', targets: [], users: [], usedByApplications: false }] }

describe('Send the invitation to chats', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('picks labels, lets the admin edit the text and posts it pinned', async () => {
    const { calls } = mockApi({
      'GET /admin/labels': labels,
      'GET /admin/invite/post': (req) => ({ body: { text: 'Приєднуйтесь', places: req.query.get('labels') === '3' ? [{ title: 'Двір' }] : [] } }),
      'POST /admin/invite/post': { body: { chats: 1 } },
    })
    const { user } = render(<SendInvite />)
    await user.click(screen.getByRole('button', { name: uk.admin.invite.send.button }))
    const dialog = await screen.findByRole('dialog')
    const text = await within(dialog).findByTestId('invite-send-text')
    expect(text).toHaveValue('Приєднуйтесь')
    expect(within(dialog).getByTestId('invite-send-confirm')).toBeDisabled()
    await user.click(within(dialog).getByLabelText(uk.admin.invite.send.labels, { selector: 'input' }))
    await user.click(await screen.findByRole('option', { name: 'мешканці' }))
    expect(await within(dialog).findByTestId('invite-send-places')).toHaveTextContent('Двір')
    expect(within(dialog).getByText(fill(uk.admin.invite.send.places, 1))).toBeInTheDocument()
    await user.type(text, '!')
    await user.click(within(dialog).getByTestId('invite-send-confirm'))
    expect(await within(dialog).findByTestId('invite-send-result')).toHaveTextContent(fill(uk.admin.invite.send.sent, 1))
    expect(callsTo(calls, 'POST /admin/invite/post')[0].body).toEqual({ labelIds: [3], text: 'Приєднуйтесь!', pin: true })
  })

  it('says when the labels lead to no chat', async () => {
    mockApi({
      'GET /admin/labels': labels,
      'GET /admin/invite/post': { body: { text: 'Приєднуйтесь', places: [] } },
    })
    const { user } = render(<SendInvite />)
    await user.click(screen.getByRole('button', { name: uk.admin.invite.send.button }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByLabelText(uk.admin.invite.send.labels, { selector: 'input' }))
    await user.click(await screen.findByRole('option', { name: 'мешканці' }))
    expect(await within(dialog).findByTestId('invite-send-refusal')).toHaveTextContent(uk.admin.invite.send.noChats)
    expect(within(dialog).getByTestId('invite-send-confirm')).toBeDisabled()
  })
})
