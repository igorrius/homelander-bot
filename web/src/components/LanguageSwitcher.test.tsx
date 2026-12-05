import { afterEach, describe, expect, it } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import { applyDefaultLocale, i18n } from '../i18n'
import { mockApi } from '../test/api'
import { site } from '../test/fixtures'
import { renderWithProviders } from '../test/render'
import { LanguageSwitcher } from './LanguageSwitcher'

afterEach(async () => {
  localStorage.clear()
  await i18n.changeLanguage('uk')
})

describe('LanguageSwitcher', () => {
  it('offers the community languages', async () => {
    mockApi({ 'GET /site': { body: site } })
    renderWithProviders(<LanguageSwitcher />)
    expect(await screen.findByText('EN')).toBeInTheDocument()
    expect(screen.getByText('УК')).toBeInTheDocument()
  })

  it('is hidden when the community uses one language', async () => {
    mockApi({ 'GET /site': { body: { ...site, languages: ['uk'] } } })
    renderWithProviders(<LanguageSwitcher />)
    await waitFor(() => expect(screen.queryByText('УК')).toBeNull())
    expect(screen.queryByText('EN')).toBeNull()
  })
})

describe('applyDefaultLocale', () => {
  it('replaces a chosen language the community turned off', () => {
    localStorage.setItem('locale', 'en')
    applyDefaultLocale('uk', ['uk'])
    expect(i18n.language).toBe('uk')
  })

  it('keeps a chosen language that is on', () => {
    localStorage.setItem('locale', 'en')
    applyDefaultLocale('uk', ['uk', 'en'])
    expect(i18n.language).toBe('en')
  })
})
