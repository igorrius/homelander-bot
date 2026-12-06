import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import type { Controller, PrivacyAdmin, PrivacyRules, Ruleset } from '../../api/privacy'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const rules: PrivacyRules = {
  noticeFields: ['controller'],
  categories: {
    account: { basis: 'consent', ask: 'registration', form: ['checkbox'], minAge: 14 },
    verification: { basis: 'consent', ask: 'first_use' },
    finance: { basis: 'consent', ask: 'first_use' },
    visibility: { basis: 'consent', ask: 'first_use' },
    moderation: { basis: 'legitimate_interest', ask: 'notice_only' },
    security: { basis: 'legitimate_interest', ask: 'notice_only' },
    transfer: { basis: 'consent', ask: 'notice_only' },
  },
  overrides: {},
}

const ruleset = (over: Partial<Ruleset> = {}): Ruleset => ({
  version: 1, sourcePack: 'ua', packVersion: '2026-12-03', controller: { name: '', contact: '' }, rules, createdAt: '2026-12-01T10:00:00Z',
  publishedBy: null, publishedAt: '2026-12-01T10:00:00Z', ...over,
})

function view(over: Partial<PrivacyAdmin> = {}): PrivacyAdmin {
  return {
    configured: false, ruleset: ruleset(), draft: null, defaultPack: 'ua',
    packs: [
      { code: 'ua', name: 'Україна', version: '2026-12-03', reviewedAt: '2026-12-03', law: [{ title: 'Закон про захист персональних даних', url: 'https://zakon.rada.gov.ua/laws/show/2297-17' }], authority: null },
      { code: 'empty', name: 'Порожній', version: '1', reviewedAt: '', law: null, authority: null },
    ],
    categories: ['account', 'verification', 'finance', 'visibility', 'moderation', 'security', 'transfer'],
    purposes: [{ code: 'users.account', category: 'account', title: 'Участь у громаді', optional: false, thirdParty: false, rule: rules.categories.account, draftRule: null }],
    texts: [{ kind: 'consent', purpose: 'users.account', locale: 'uk', current: { id: 3, version: 1, body: 'Я погоджуюсь.', edited: false, material: false, publishedAt: '2026-12-01T10:00:00Z' }, draft: null }],
    policyUrl: '/p/privacy',
    offsite: null,
    ...over,
  }
}

describe('PrivacyPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('is in the settings menu and says the default rules apply', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/privacy': { body: view() } })
    renderApp('/admin/privacy')
    expect(await screen.findByRole('link', { name: new RegExp(uk.admin.nav.privacy) })).toHaveAttribute('href', '/admin/privacy')
    expect(await screen.findByText(uk.admin.privacy.notConfigured)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Закон про захист персональних даних' })).toBeInTheDocument()
    // Without a draft the rules are read-only.
    expect(screen.getByRole('textbox', { name: new RegExp(uk.admin.privacy.controller.contact) })).toBeDisabled()
  })

  it('says where backups leave the server', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/privacy': { body: view({ offsite: { host: 's3.example.net', region: 'eu-central-1' } }) } })
    renderApp('/admin/privacy')
    expect(await screen.findByTestId('privacy-offsite')).toHaveTextContent('s3.example.net, регіон eu-central-1')
  })

  it('fills a draft for Ukraine', async () => {
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/privacy': { body: view() }, 'POST /admin/privacy/fill': { status: 204 } })
    const { user } = renderApp('/admin/privacy')
    await user.click(await screen.findByRole('button', { name: 'Заповнити: Україна' }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/privacy/fill')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/privacy/fill')[0].body).toEqual({ pack: 'ua' })
  })

  it('edits the draft, its text and publishes it', async () => {
    const draft = ruleset({ version: 2, publishedAt: null, createdAt: '2026-12-03T10:00:00Z' })
    const texts = [{ ...view().texts[0], draft: { id: 9, version: 2, body: 'Я погоджуюсь.', edited: false, material: false, publishedAt: null } }]
    const { calls } = mockApi({
      ...adminRoutes,
      'GET /admin/privacy': { body: view({ draft, texts }) },
      'PUT /admin/privacy/draft': { status: 204 },
      'PUT /admin/privacy/draft/texts': { status: 204 },
      'POST /admin/privacy/publish': { status: 422, body: { error: { code: 'validation', fields: { contact: 'required', kind: 'required' } } } },
    })
    const { user } = renderApp('/admin/privacy')
    expect(await screen.findByText(uk.admin.privacy.draftOpen)).toBeInTheDocument()
    await user.type(screen.getByRole('textbox', { name: new RegExp(uk.admin.privacy.controller.contact) }), 'osbb@example.org')
    await user.click(screen.getByRole('button', { name: uk.admin.privacy.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/privacy/draft')).toHaveLength(1))
    const saved = callsTo(calls, 'PUT /admin/privacy/draft')[0].body as { controller: { contact: string }; rules: PrivacyRules }
    expect(saved.controller.contact).toBe('osbb@example.org')
    expect(saved.rules.categories.account.minAge).toBe(14)

    await user.click(screen.getByRole('button', { name: /Згода: Участь у громаді/ }))
    const area = await screen.findByRole('textbox', { name: 'Згода: Участь у громаді' })
    await user.clear(area)
    await user.type(area, 'Новий текст.')
    const panel = area.closest('.mantine-Accordion-panel') as HTMLElement
    await user.click(within(panel).getByRole('button', { name: uk.common.save }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/privacy/draft/texts')).toHaveLength(1))
    expect(callsTo(calls, 'PUT /admin/privacy/draft/texts')[0].body).toEqual({ kind: 'consent', purpose: 'users.account', locale: 'uk', body: 'Новий текст.' })

    await user.click(screen.getByRole('checkbox', { name: new RegExp(uk.admin.privacy.material) }))
    await user.click(screen.getByRole('button', { name: uk.admin.privacy.publish }))
    await user.click(await screen.findByRole('button', { name: uk.common.confirm }))
    await waitFor(() => expect(callsTo(calls, 'POST /admin/privacy/publish')).toHaveLength(1))
    expect(callsTo(calls, 'POST /admin/privacy/publish')[0].body).toEqual({ material: true })
    expect(await screen.findByText(uk.admin.privacy.needContact)).toBeInTheDocument()
    expect(screen.getByText(uk.admin.privacy.needController)).toBeInTheDocument()
  })

  it('names a natural person as the controller and lists processors', async () => {
    const draft = ruleset({ version: 2, publishedAt: null, createdAt: '2026-12-03T10:00:00Z', controller: { name: '', contact: 'a@example.org', code: '123' } })
    const { calls } = mockApi({ ...adminRoutes, 'GET /admin/privacy': { body: view({ draft }) }, 'PUT /admin/privacy/draft': { status: 204 } })
    const { user } = renderApp('/admin/privacy')
    expect(await screen.findByRole('textbox', { name: uk.admin.privacy.controller.code })).toBeInTheDocument()
    await user.click(screen.getByRole('radio', { name: uk.admin.privacy.controller.kinds.person }))
    // A natural person has no registration number.
    expect(screen.queryByRole('textbox', { name: uk.admin.privacy.controller.code })).not.toBeInTheDocument()
    await user.type(screen.getByRole('textbox', { name: uk.admin.privacy.controller.personName }), 'Олена')
    await user.click(screen.getByRole('button', { name: uk.admin.privacy.processors.add }))
    await user.type(screen.getByRole('textbox', { name: uk.admin.privacy.processors.name }), 'Хостинг')
    await user.type(screen.getByRole('textbox', { name: uk.admin.privacy.processors.country }), 'ЄС')
    await user.click(screen.getByRole('button', { name: uk.admin.privacy.saveDraft }))
    await waitFor(() => expect(callsTo(calls, 'PUT /admin/privacy/draft')).toHaveLength(1))
    const saved = callsTo(calls, 'PUT /admin/privacy/draft')[0].body as { controller: Controller }
    expect(saved.controller).toMatchObject({ kind: 'person', name: 'Олена', processors: [{ name: 'Хостинг', country: 'ЄС' }] })
  }, 20000)
})
