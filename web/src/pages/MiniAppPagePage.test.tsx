import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import { callsTo, mockApi } from '../test/api'
import { renderApp } from '../test/render'

describe('bot page in full (Mini App)', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en')
    sessionStorage.setItem('homelander.telegram', JSON.stringify({ initData: 'signed', dark: false }))
  })

  it('opens the page of its key, ticks rows for a call and follows a row to another page', async () => {
    const question = {
      module: 'board', page: 'question', arg: '12',
      content: { title: 'Question 12', crumbs: [{ label: 'Journal', page: 'journal' }], blocks: [
        { type: 'table', columns: [{ key: 'who', label: 'Who' }], select: { actions: [{ label: 'Remind', call: 'remind' }] },
          rows: [{ id: '7', cells: { who: 'Anna' }, open: { page: 'person', arg: '7' } }, { id: '8', cells: { who: 'Petro' } }] },
      ] },
    }
    const person = { module: 'board', page: 'person', arg: '7', content: { title: 'Anna', blocks: [{ type: 'text', text: 'Flat 3' }] } }
    const { calls } = mockApi({
      'POST /miniapp/pages/41': (req) => {
        const body = req.body as { op: string; page?: string }
        return body.op === 'call' ? { body: { ok: true, text: 'Reminded 2' } }
          : { body: body.page === 'person' ? person : question }
      },
    })
    const { user } = renderApp('/tg/page/41')
    const page = await screen.findByTestId('miniapp-page')
    expect(await within(page).findByRole('heading', { name: 'Question 12' })).toBeInTheDocument()
    await user.click(within(page).getByRole('checkbox', { name: 'Anna' }))
    await user.click(within(page).getByRole('checkbox', { name: 'Petro' }))
    await user.click(within(page).getByRole('button', { name: 'Remind' }))
    expect(await screen.findByText('Reminded 2')).toBeInTheDocument()
    expect(callsTo(calls, 'POST /miniapp/pages/41').find((c) => (c.body as { op: string }).op === 'call')?.body)
      .toMatchObject({ initData: 'signed', call: 'remind', arg: '7,8', page: 'question' })

    await user.click(within(page).getByText('Anna'))
    expect(await within(page).findByText('Flat 3')).toBeInTheDocument()
    await waitFor(() => expect(callsTo(calls, 'POST /miniapp/pages/41').at(-1)?.body).toMatchObject({ op: 'open', page: 'person', arg: '7' }))
  }, 20_000)
})
