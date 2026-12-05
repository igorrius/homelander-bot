import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import type { LanguageInfo } from '../../api/admin'
import { applyDefaultLocale, i18n, setLocale } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { site } from '../../test/fixtures'
import { renderWithProviders } from '../../test/render'
import { LanguagePacksCard } from './LanguagePacksCard'

const pack = (over: Partial<LanguageInfo> = {}): LanguageInfo => ({
  code: 'pl', name: 'polski', builtin: false, bot: { done: 10, total: 40 }, web: { done: 0, total: 60 }, complete: false, ...over,
})
const shipped: LanguageInfo[] = [
  { code: 'uk', name: 'українська', builtin: true, bot: { done: 40, total: 40 }, web: { done: 60, total: 60 }, complete: true },
  { code: 'en', name: 'English', builtin: true, bot: { done: 40, total: 40 }, web: { done: 60, total: 60 }, complete: true },
]

afterEach(async () => {
  localStorage.clear()
  await i18n.changeLanguage('uk')
})

describe('LanguagePacksCard', () => {
  it('lists the packs with how far they are translated and adds one', async () => {
    const { calls } = mockApi({ 'GET /site': { body: site }, 'GET /admin/languages': { body: [...shipped, pack()] },
      'POST /admin/languages': { status: 201, body: pack({ code: 'de', name: 'Deutsch' }) } })
    const user = userEvent.setup()
    renderWithProviders(<LanguagePacksCard enabled={['uk', 'en']} />)
    expect(await screen.findByText('polski')).toBeInTheDocument()
    expect(screen.getByText('10%')).toBeInTheDocument()
    // Shipped languages are not packs.
    expect(screen.queryByText('English')).toBeNull()
    await user.type(screen.getByLabelText(uk.admin.languages.code), 'de')
    await user.click(screen.getByRole('button', { name: uk.admin.languages.add }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/languages')[0]?.body).toEqual({ code: 'de', name: '' }))
  })

  it('shows what is wrong in an uploaded file', async () => {
    mockApi({ 'GET /site': { body: site }, 'GET /admin/languages': { body: [pack()] },
      'PUT /admin/languages/pl/file': { status: 422, body: { error: { code: 'validation', fields: { file: 'texts' }, details: { problems: 'web home.title: placeholders' } } } } })
    const user = userEvent.setup()
    const { container } = renderWithProviders(<LanguagePacksCard enabled={['uk']} />)
    await screen.findByText('polski')
    const input = container.querySelector('input[type="file"]') as HTMLInputElement
    await user.upload(input, new File(['{"web": {}}'], 'pl.json', { type: 'application/json' }))
    expect(await screen.findByText(uk.validation.texts)).toBeInTheDocument()
    expect(screen.getByText('web home.title: placeholders')).toBeInTheDocument()
  })

  it('does not delete a language that is on', async () => {
    mockApi({ 'GET /site': { body: site }, 'GET /admin/languages': { body: [pack({ complete: true })] } })
    renderWithProviders(<LanguagePacksCard enabled={['uk', 'pl']} />)
    expect(await screen.findByRole('button', { name: uk.admin.languages.delete })).toBeDisabled()
  })
})

describe('a language pack in the browser', () => {
  it('loads its texts from the server when chosen', async () => {
    const { calls } = mockApi({ 'GET /i18n/pl': { body: { language: { label: 'Język' } } } })
    await setLocale('pl')
    expect(i18n.language).toBe('pl')
    expect(i18n.t('language.label')).toBe('Język')
    // Texts the pack lacks come in the default language.
    expect(i18n.t('admin.site.save')).toBe(uk.admin.site.save)
    expect(callsTo(calls, 'GET /i18n/pl')).toHaveLength(1)
  })

  it('uses the community default when it is a pack', async () => {
    mockApi({ 'GET /i18n/de': { body: { language: { label: 'Sprache' } } } })
    applyDefaultLocale('de', ['de'])
    await waitFor(() => expect(i18n.language).toBe('de'))
    expect(i18n.t('language.label')).toBe('Sprache')
    applyDefaultLocale('uk', ['uk', 'en'])
  })
})
