// Takes the screenshots used in the README and the docs site.
//
// It runs `./homelander demo` (a made-up community on a throwaway database, with an offline
// Telegram) once per language and photographs the pages in light and dark themes with Playwright.
// Every name, phone and address on the pictures is invented.
//
//   make screenshots                  # builds the binary first
//   node scripts/screenshots.mjs      # with ./homelander already built
//
// Output: docs/public/screenshots/<lang>/<name>-<theme>.webp (near-lossless: sharp text, small files)
// PW_CHANNEL=chrome uses the installed Google Chrome instead of Playwright's Chromium.
// ONLY=register,admin-stock retakes only those pictures.

import { spawn } from 'node:child_process'
import { mkdir } from 'node:fs/promises'
import { createInterface } from 'node:readline'
import { chromium } from 'playwright'
import sharp from 'sharp'

const out = new URL('../docs/public/screenshots/', import.meta.url).pathname
const langs = (process.env.LANGS ?? 'uk,en').split(',')
const themes = ['light', 'dark']

const desktop = { width: 1280, height: 800 }
const phone = { width: 390, height: 844 }
const narrow = { width: 375, height: 812 }

// The demo's second house (section 2): rules, commercial floor, an apartment added on floor 17.
const stockHouse = '/admin/stock/2'
// The demo's house with four entrances (made after the parking building).
const entranceHouse = '/admin/stock/5'
const clickCell = (n) => async (page) => {
  await page.locator('[role=grid] button').nth(n).click()
  await page.waitForTimeout(500)
}

/** The page behind the QR code of the resident's first car. */
async function carQrPath(demo) {
  const headers = { Cookie: `${demo.resident.name}=${demo.resident.value}`, 'X-Requested-With': 'homelander', 'Content-Type': 'application/json' }
  const cars = await (await fetch(`${demo.url}/api/v1/me/vehicles`, { headers })).json()
  const res = await fetch(`${demo.url}/api/v1/me/vehicles/${cars[0].id}/qr`, { method: 'POST', headers, body: '{"replace":false}' })
  return new URL((await res.json()).qrLink).pathname
}

/** The page behind the QR code of the resident's dog. */
async function petQrPath(demo) {
  const headers = { Cookie: `${demo.resident.name}=${demo.resident.value}` }
  const pets = await (await fetch(`${demo.url}/api/v1/me/pets`, { headers })).json()
  return new URL(pets[0].qrLink).pathname
}

/** The page behind the QR code of the demo's barrier, the last of the places. */
async function barrierQrPath(demo) {
  const headers = { Cookie: `${demo.admin.name}=${demo.admin.value}` }
  const { points } = await (await fetch(`${demo.url}/api/v1/admin/doorbell`, { headers })).json()
  const sign = await fetch(`${demo.url}/api/v1/admin/doorbell/points/${points.at(-1).id}/sign?lang=en`, { headers })
  return new URL((await sign.json()).link).pathname
}

/** Waits for the report's card preview. */
async function reportPreview(page) {
  await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
  await page.waitForTimeout(300)
}

/** Opens a tab of the demo's general meeting and puts the tabs under the header. */
const meetingTab = (n, ready) => async (page) => {
  await page.getByRole('tab').nth(n).click()
  await ready(page).waitFor({ timeout: 20000 })
  await page.getByRole('tablist').evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 76))
  await page.waitForTimeout(400)
}

/** Unfolds the admin panel's side menu on a phone. */
async function openPhoneMenu(page) {
  await page.locator('header button.mantine-Burger-root').click()
  await page.waitForTimeout(500)
}

/** Opens the queue item with two scanned pages. */
async function openQueueItem(page) {
  // Flat 96 of section 2: a contract photographed in two pages.
  await page.getByTestId('queue-item').filter({ hasText: /\b96(?!\d)/ }).first().click()
  await page.getByTestId('queue-detail').waitFor()
  await page.waitForTimeout(500)
}

/** Chooses the docs' sample import file in the language and waits for the preview. */
async function importSample(page, lang) {
  await page.locator('input[type=file]').setInputFiles(new URL(`../docs/public/samples/premises-sample-${lang}.csv`, import.meta.url).pathname)
  await page.getByTestId('import-preview').waitFor({ timeout: 10000 })
  await page.waitForTimeout(300)
}

/** Opens the queue item the demo resident sent from the cabinet. */
async function openCabinetItem(page) {
  await page.getByTestId('queue-item').filter({ has: page.getByTestId('from-cabinet') }).first().click()
  await page.getByTestId('queue-detail').waitFor()
  await page.waitForTimeout(500)
}

/** Scrolls the cabinet to the demo resident's storage room: a rejected and a pending submission. */
async function storageRoom(page) {
  await page.locator('[data-testid^=ownership-]').last().scrollIntoViewIfNeeded()
  // The block's title just below the sticky header.
  await page.locator('[data-testid^=ownership-]').last().evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
  await page.waitForTimeout(400)
}

/** Opens the submit form for the storage room with two files chosen. */
async function submitForm(page) {
  await page.getByTestId('submit-documents').last().click()
  const form = page.getByTestId('submit-modal')
  await form.waitFor()
  await form.locator('input[type=file]').setInputFiles([
    { name: 'extract.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4\n% sample\n'.padEnd(180000, ' ')) },
    { name: 'page-2.jpg', mimeType: 'image/jpeg', buffer: Buffer.alloc(420000) },
  ])
  await page.waitForTimeout(400)
}

/** Opens New poll in the polls section: the two kinds to choose from. */
async function openNewPoll(page) {
  await page.getByRole('button', { name: /Нове опитування|New poll/ }).click()
  await page.getByRole('menu').waitFor()
  await page.waitForTimeout(300)
}

/** Answers as a hosting's proxy does while the service restarts, until the update screen covers the page. */
async function restartService(page) {
  const away = (route) => route.fulfill({ status: 502, contentType: 'application/json', body: '{"status":"error","code":502}' })
  await page.route('**/healthz', away)
  await page.route('**/api/**', away)
  await page.evaluate(() => window.dispatchEvent(new Event('visibilitychange')))
  await page.getByText(/Система оновлюється|The system is being updated/).waitFor({ timeout: 10000 })
  await page.waitForTimeout(600)
}

/** Makes the sample "Manager" role (once per demo) and returns its id. */
async function ensureManager(page, lang) {
  return page.evaluate(async (l) => {
    const headers = { 'Content-Type': 'application/json', 'X-Requested-With': 'homelander' }
    const roles = await (await fetch('/api/v1/admin/roles', { headers })).json()
    const name = l === 'uk' ? 'Менеджер' : 'Manager'
    const have = roles.find((r) => r.name === name)
    if (have) return have.id
    const body = { name, description: l === 'uk' ? 'Новини, опитування та звернення мешканців' : 'News, polls and residents\' requests',
      permissions: ['people.view', 'applications.review', 'feed.publish', 'polls.manage', 'questionnaires.manage', 'penalties.manage', 'reports.view'] }
    const made = await (await fetch('/api/v1/admin/roles', { method: 'POST', headers, body: JSON.stringify(body) })).json()
    return made.id
  }, lang)
}

/** Opens the sample role in the role editor. */
async function openRoleEditor(page, lang) {
  const id = await ensureManager(page, lang)
  await page.goto(new URL(`/admin/roles/${id}`, page.url()).href, { waitUntil: 'networkidle' })
  // Unfold one section so the picture shows the ticks next to the summary.
  await page.getByRole('button', { name: /^(Звʼязок|Communication)/ }).click()
  await page.waitForTimeout(600)
}

/** Opens the "Invite a person" dialog with the sample role ticked. */
async function openInvite(page, lang) {
  await ensureManager(page, lang)
  await page.reload({ waitUntil: 'networkidle' })
  await page.getByRole('button', { name: /Запросити людину|Invite a person/ }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.waitFor()
  await dialog.getByRole('textbox').first().fill(lang === 'uk' ? 'Олена' : 'Elena')
  await dialog.getByRole('checkbox', { name: /Менеджер|Manager/ }).check()
  await page.waitForTimeout(500)
}

/** Invites a contractor whose role ends by itself. */
async function openInviteUntil(page, lang) {
  await openInvite(page, lang)
  const year = new Date().getFullYear() + 1
  const field = page.getByRole('dialog').getByRole('textbox', { name: /Ролі діють до|Roles valid until/ })
  await field.fill(lang === 'uk' ? `31.03.${year} 18:00` : `03/31/${year} 6:00 PM`)
  await field.blur()
  await page.waitForTimeout(400)
}

/**
 * Shows guest passes with two types and three passes. The demo has no installed module to take permissions from, so
 * the page's answers are made up here.
 */
async function guestPasses(page, lang) {
  const uk = lang === 'uk'
  const at = (hours) => new Date(Math.ceil(Date.now() / 36e5) * 36e5 + hours * 36e5).toISOString()
  const perm = (key, name) => ({ key: `module:access.${key}`, group: 'module', risk: false, implies: [], module: 'access',
    moduleName: { uk: 'Доступ', en: 'Access' }, name: { [lang]: name } })
  const catalog = [perm('door', uk ? 'Відчинити вхідні двері' : 'Open the front door'), perm('lift', uk ? 'Викликати вантажний ліфт' : 'Call the freight lift')]
  const visitor = uk ? 'Відвідувач' : 'Visitor'
  const crew = uk ? 'Ремонтна бригада' : 'Repair crew'
  const nobody = { residents: false, statusIds: [], roleIds: [] }
  const types = [
    { id: 1, name: visitor, description: uk ? "Гість або кур'єр на кілька годин." : 'A guest or a courier for a few hours.', enabled: true,
      permissions: ['module:access.door'], issuers: { ...nobody, residents: true }, maxActive: 3, maxHours: 24, active: 2 },
    { id: 2, name: crew, description: uk ? 'Майстри, які працюють кілька днів.' : 'Workers who come for several days.', enabled: true,
      permissions: ['module:access.door', 'module:access.lift'], issuers: nobody, maxActive: 3, maxHours: 240, active: 1 },
  ]
  const pass = (id, over) => ({ id, type: visitor, note: '', phone: '', issuer: { id: 1, name: uk ? 'Олена Коваленко' : 'Olena Kovalenko' }, guest: null,
    status: 'open', createdAt: at(-1), startsAt: at(-1), endsAt: at(3), longestEnd: at(23), ...over })
  const passes = [
    pass(3, { note: uk ? 'Майстер з інтернету' : 'Internet technician', status: 'accepted', guest: { id: 9, name: uk ? 'Андрій' : 'Andrew' } }),
    pass(2, { note: uk ? "Кур'єр з меблями" : 'Furniture delivery', startsAt: at(20), endsAt: at(24) }),
  ]
  const answer = (json) => (route) => route.fulfill({ json })
  await page.route('**/api/v1/admin/permissions', answer(catalog))
  await page.route('**/api/v1/admin/guest-pass-types', answer(types))
  await page.route('**/api/v1/admin/guest-passes?*', answer({ items: passes, total: 3 }))
  await page.route('**/api/v1/me/guest-passes', answer({ types: [{ ...types[0], left: 1 }], passes }))
  await page.reload({ waitUntil: 'networkidle' })
  await page.waitForTimeout(400)
}

/**
 * Shows four modules that work together on the map of links and in the event trace. The demo has one module, still
 * a proposal, so the pages' answers are made up here.
 */
async function linkedModules(page, lang) {
  const uk = lang === 'uk'
  const mod = (code, ukName, enName, over) => ({ code, name: { uk: ukName, en: enName }, version: '1.0.0', state: 'on', http: [], webhooks: [], ...over })
  const modules = [
    mod('battery', 'Батарея', 'Battery', { version: '1.2.0', webhooks: [uk ? 'контролер' : 'controller'] }),
    mod('door', 'Вхідні двері', 'Front door'),
    mod('camera', 'Камера', 'Camera', { http: ['192.168.1.30'] }),
    mod('journal', 'Журнал відкриттів', 'Opening log', { version: '1.0.1' }),
  ]
  const links = [
    { kind: 'event', from: 'battery', to: 'door', on: 'battery.low' },
    { kind: 'event', from: 'battery', to: 'rule:1', on: 'battery.low' },
    { kind: 'call', from: 'door', to: 'camera', on: 'photo' },
    { kind: 'event', from: 'door', to: 'journal', on: 'door.opened' },
    { kind: 'call', from: 'door', to: 'core:requests', on: 'requests.create' },
    { kind: 'event', from: 'door', to: 'journal', on: 'door.closed', problem: 'missing' },
  ]
  const at = new Date(Date.now() - 5 * 6e4).toISOString()
  const step = (id, parent, module, event, durationMs, did, over) => ({ step: id, parent, module, event, at, durationMs, attempts: 1, state: 'ok', error: '', did, ...over })
  const did = (call, on) => ({ call, on, times: 1 })
  const chain = { id: 1, trace: 'a', at, state: 'ok', steps: [
    step('1', '', 'battery', `webhook:${modules[0].webhooks[0]}`, 12, [did('data.set', 'battery.level'), did('bus.publish', 'battery.low')]),
    step('2', '1', 'door', 'bus:battery.low', 640, [did('modules.call', 'camera.photo'), did('bus.publish', 'door.opened')]),
    step('3', '2', 'camera', 'method:photo', 510, [did('http.fetch', '192.168.1.30')]),
    step('4', '2', 'journal', 'bus:door.opened', 9, [did('table.upsert', 'journal.openings')]),
  ] }
  const answer = (json) => (route) => route.fulfill({ json })
  await page.route('**/api/v1/admin/module-map', answer({ modules, rules: [{ id: 'rule:1', name: uk ? 'Низький заряд' : 'Low battery' }], links }))
  await page.route('**/api/v1/admin/module-traces?*', answer({ items: [chain], more: false }))
  await page.route('**/api/v1/admin/installed-modules', answer({ items: modules.map((m) => ({ ...m, description: {}, enabled: true, shadow: false, shadowLabels: [], failures: 0, pausedAt: null })), removed: [] }))
  await page.reload({ waitUntil: 'networkidle' })
  await page.waitForTimeout(800)
}

/** Answers the demo resident's voting sheet, once per demo, and stops at its signing. */
async function answerSheet(page) {
  const sign = page.getByTestId('my-sign-way')
  const first = page.getByTestId('answer-2')
  await sign.or(first).waitFor()
  if (await first.isVisible()) {
    for (const n of [2, 3, 5]) await page.getByTestId(`answer-${n}`).getByRole('button').nth(n === 5 ? 1 : 0).click()
    await page.getByTestId('answers-next').click()
    await sign.waitFor({ timeout: 20000 })
  }
  await page.waitForTimeout(400)
}

/** Turns Documents for signature on, asks the demo resident to sign one (once per demo) and returns its cabinet page. */
async function documentToSign(demo, lang) {
  const call = async (who, path, init = {}) => {
    const c = demo[who]
    const res = await fetch(`${demo.url}/api/v1${path}`, { ...init, headers: { ...init.headers, Cookie: `${c.name}=${c.value}`, 'X-Requested-With': 'homelander' } })
    if (!res.ok) throw new Error(`${path}: ${res.status} ${await res.text()}`)
    return res.json()
  }
  await call('admin', '/admin/modules/signatures', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: '{"enabled":true}' })
  let [doc] = await call('resident', '/me/signatures')
  if (!doc) {
    const me = await call('resident', '/me')
    const body = new FormData()
    body.set('title', lang === 'uk' ? 'Протокол зборів мешканців' : "Minutes of the residents' meeting")
    body.set('note', '')
    body.set('userIds', String(me.id))
    body.set('labelIds', '')
    body.set('file', new Blob(['%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n' +
      '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n'], { type: 'application/pdf' }),
    lang === 'uk' ? 'protokol.pdf' : 'minutes.pdf')
    doc = await call('admin', '/admin/signatures', { method: 'POST', body })
  }
  return `/my/signatures/${doc.id}`
}

/** Opens the invented signer's key file (scripts/demo-key.p12, made for this picture; it signs nothing real). */
async function openKeyFile(page) {
  await page.getByTestId('my-sign-way').locator('label').nth(1).click()
  await page.locator('input[type=file]').first().setInputFiles(new URL('demo-key.p12', import.meta.url).pathname)
  await page.locator('input[type=password]').fill('demo-password')
  await page.getByTestId('key-open').click()
  await page.getByTestId('key-cert-facts').waitFor({ timeout: 20000 })
  await page.getByTestId('my-sign-way').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 130))
  await page.waitForTimeout(400)
}

// who: guest, admin or resident. full: the whole page, not just the first screen. act: what to do
// on the page before the picture (open a popover, type a search).
const only = process.env.ONLY?.split(',')
const allShots = [
  { name: 'home', path: '/', who: 'guest', size: desktop },
  { name: 'admin-overview', path: '/admin', who: 'admin', size: desktop },
  { name: 'admin-update-screen', path: '/admin', who: 'admin', size: desktop, act: restartService },
  // The side menu on a phone, unfolded from the header's button.
  { name: 'admin-menu-phone', path: '/admin', who: 'admin', size: phone, act: openPhoneMenu },
  { name: 'admin-users', path: '/admin/users', who: 'admin', size: desktop },
  { name: 'admin-roles', path: '/admin/roles', who: 'admin', size: desktop, full: true, act: openRoleEditor },
  { name: 'admin-invite', path: '/admin/users', who: 'admin', size: desktop, act: openInvite },
  { name: 'admin-invite-until', path: '/admin/users', who: 'admin', size: { width: 1280, height: 1000 }, act: openInviteUntil },
  { name: 'admin-guest-types', path: '/admin/guests?tab=types', who: 'admin', size: desktop, act: guestPasses },
  { name: 'cabinet-guests', path: '/my/guests', who: 'resident', size: phone, act: guestPasses },
  { name: 'admin-chats', path: '/admin/chats', who: 'admin', size: desktop },
  { name: 'admin-feed', path: '/admin/modules/feed', who: 'admin', size: desktop },
  { name: 'admin-penalties', path: '/admin/modules/penalties', who: 'admin', size: desktop },
  { name: 'admin-polls', path: '/admin/modules/polls', who: 'admin', size: desktop, act: openNewPoll },
  { name: 'admin-poll', path: '/admin/modules/polls/2', who: 'admin', size: desktop },
  // The Report tab of the finished open-vote poll (reports step 1), and the report's card itself (one picture per
  // language, the same in both themes: it is what goes to chats).
  { name: 'admin-poll-report', path: '/admin/modules/polls/1?tab=report', who: 'admin', size: desktop, full: true, act: reportPreview },
  { name: 'admin-poll-report-phone', path: '/admin/modules/polls/1?tab=report', who: 'admin', size: narrow, act: reportPreview },
  { name: 'report-poll-card', card: '/admin/polls/1/report/png?level=open', who: 'admin' },
  // Post to chats (reports step 4): the confirm dialog on the poll's Report tab.
  { name: 'admin-report-post', path: '/admin/modules/polls/1?tab=report', who: 'admin', size: desktop,
    act: async (page) => {
      await reportPreview(page)
      await page.getByTestId('report-post').click()
      await page.getByTestId('report-post-places').waitFor({ timeout: 10000 })
      await page.waitForTimeout(400)
    } },
  // The project report (reports step 2): the Report tab of the battery project (collecting, with stages), its card,
  // the progress card of the clean-up (no collection), and the team's report in the cabinet.
  { name: 'admin-project-report', path: '/admin/modules/projects/4?tab=report', who: 'admin', size: desktop, full: true, act: reportPreview },
  { name: 'admin-project-report-phone', path: '/admin/modules/projects/4?tab=report', who: 'admin', size: narrow, act: reportPreview },
  { name: 'report-project-card', card: '/admin/projects/4/report/png?level=open', who: 'admin' },
  { name: 'report-project-progress-card', card: '/admin/projects/6/report/png?level=open', who: 'admin' },
  { name: 'cabinet-project-report', path: '/my/projects/4', who: 'resident', size: narrow,
    act: async (page) => {
      await page.getByTestId('project-report-open').click()
      await reportPreview(page)
    } },
  // The community reports (reports step 3): Housing stock → Reports and both cards.
  { name: 'admin-stock-reports', path: '/admin/stock/reports', who: 'admin', size: desktop, full: true, act: reportPreview },
  { name: 'report-register-card', card: '/admin/reports/register/png?level=open', who: 'admin' },
  { name: 'report-coverage-card', card: '/admin/reports/coverage/png?level=open', who: 'admin' },
  { name: 'admin-site', path: '/admin/site?tab=home', who: 'admin', size: desktop },
  // Building a module with an AI agent (docs/guide/build-a-module.md): the consent screen with the Modules
  // permission, and the demo agent's proposal to install its weather module.
  { name: 'agent-consent', path: (demo) => demo.agentConsent, who: 'admin', size: phone, full: true },
  { name: 'admin-module-proposal', path: (demo) => `/admin/proposals/${demo.moduleProposal}`, who: 'admin', size: desktop, full: true },
  // Modules that work together: the map of links and the event trace with one chain unfolded.
  { name: 'admin-module-map', path: '/admin/modules/map?module=door', who: 'admin', size: { width: 1440, height: 900 }, act: linkedModules },
  { name: 'admin-module-trace', path: '/admin/modules/trace', who: 'admin', size: { width: 1280, height: 900 },
    act: async (page, lang) => {
      await linkedModules(page, lang)
      await page.getByTestId('trace').first().getByRole('button').click()
      await page.waitForTimeout(500)
    } },
  { name: 'admin-stock', path: stockHouse, who: 'admin', size: desktop },
  { name: 'admin-stock-popover', path: stockHouse, who: 'admin', size: desktop, act: clickCell(40) },
  { name: 'admin-stock-phone', path: stockHouse, who: 'admin', size: narrow, act: clickCell(40) },
  // House 4: four entrances numbered through, one flat on floor 1 of entrance 2 (one rule, one exception).
  { name: 'admin-stock-entrances', path: entranceHouse, who: 'admin', size: desktop,
    act: async (page) => {
      // The rules are folded into a summary; open the editor to show the exception.
      await page.getByTestId('rules-edit').click()
      await page.getByTestId('rule-exception').first().evaluate((el) => el.scrollIntoView({ block: 'start' }))
      await page.waitForTimeout(300)
    } },
  { name: 'admin-stock-entrances-phone', path: entranceHouse, who: 'admin', size: narrow,
    act: async (page) => {
      await page.getByRole('grid').evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await page.waitForTimeout(300)
    } },
  { name: 'admin-premises', path: '/admin/stock/list', who: 'admin', size: desktop },
  { name: 'admin-areas', path: '/admin/stock/areas', who: 'admin', size: desktop },
  // Premise 21 is apartment 1 of the demo's first house (made by its third rule), with areas.
  { name: 'admin-premise-phone', path: '/admin/premises/21', who: 'admin', size: narrow },
  { name: 'admin-stock-import-phone', path: '/admin/stock/import', who: 'admin', size: narrow, act: (page, lang) => importSample(page, lang) },
  // The docs' sample file against the demo: areas for house 3, a new café, lines already as stored.
  { name: 'admin-stock-import', path: '/admin/stock/import', who: 'admin', size: desktop,
    act: (page, lang) => importSample(page, lang) },
  // Property: the queue with the item whose contract is two photographed pages (the third newest), and
  // premise 37 (flat 17 of the first house: co-owners with 1/3 and 2/3) with its history opened.
  { name: 'admin-property-queue', path: '/admin/property', who: 'admin', size: desktop, act: openQueueItem },
  { name: 'admin-property-queue-phone', path: '/admin/property', who: 'admin', size: narrow, act: openQueueItem },
  { name: 'admin-property-queue-cabinet', path: '/admin/property', who: 'admin', size: desktop, act: openCabinetItem },
  // The audit export, with one export of the first house prepared in the background.
  { name: 'admin-property-export', path: '/admin/property/export', who: 'admin', size: desktop,
    act: async (page, lang) => {
      await page.evaluate(async (l) => {
        const headers = { 'Content-Type': 'application/json', 'X-Requested-With': 'homelander' }
        const prepared = await (await fetch('/api/v1/admin/property/exports', { headers })).json()
        if (prepared.items.length > 0) return // the other theme made it
        const houses = await (await fetch('/api/v1/admin/houses', { headers })).json()
        await fetch('/api/v1/admin/property/exports', { method: 'POST', headers, body: JSON.stringify({ house: String(houses[0].id), lang: l }) })
      }, lang)
      await page.waitForTimeout(500)
      await page.reload({ waitUntil: 'networkidle' })
      await page.getByTestId('prepared-export').waitFor()
      await page.waitForTimeout(300)
    } },
  { name: 'admin-premise-property', path: '/admin/premises/37', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('owners-card').locator('.mantine-Accordion-control').click()
      await page.getByTestId('premise-property').evaluate((el) => el.scrollIntoView({ block: 'start' }))
      await page.waitForTimeout(400)
    } },
  // Projects: the demo makes benches (1), radiators (2), the barrier draft (3), the battery (4) and the cameras (5).
  { name: 'admin-projects', path: '/admin/modules/projects', who: 'admin', size: desktop },
  { name: 'admin-project', path: '/admin/modules/projects/4', who: 'admin', size: desktop },
  { name: 'cabinet-project', path: '/my/projects/5', who: 'resident', size: phone },
  { name: 'cabinet-project-nomoney', path: '/my/projects/6', who: 'resident', size: phone },
  { name: 'cabinet-project-manage', path: '/my/projects/4/manage', who: 'resident', size: desktop },
  { name: 'cabinet-contribute', path: '/my/projects/5', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByTestId('i-contributed').click()
      await page.getByTestId('contribute-modal').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'cabinet-projects-queue', path: '/my/projects?tab=queue', who: 'resident', size: phone },
  { name: 'cabinet-contributions', path: '/my/projects/4/manage', who: 'resident', size: desktop,
    act: async (page) => {
      const block = page.getByTestId('manage-contributions')
      await block.getByText(/^(Усі|All)$/).click()
      await page.waitForTimeout(400)
      await block.evaluate((el) => el.scrollIntoView({ block: 'start' }))
      await page.waitForTimeout(300)
    } },
  // Step 3: the battery's expenses with receipts, and its first stage's closing record.
  { name: 'admin-project-expenses', path: '/admin/modules/projects/4', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('manage-expenses').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
      await page.waitForTimeout(400)
    } },
  // The battery's estimate with plan and fact: the team's block, and what residents see.
  { name: 'admin-project-estimate', path: '/admin/modules/projects/4', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('estimate-lines').waitFor()
      await page.getByTestId('manage-estimate').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
      await page.waitForTimeout(400)
    } },
  { name: 'cabinet-project-estimate', path: '/my/projects/4', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByTestId('estimate-lines').waitFor()
      await page.getByTestId('estimate-card').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
      await page.waitForTimeout(400)
    } },
  { name: 'admin-stage-close', path: '/admin/modules/projects/4', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('manage-stages').locator('[data-testid^="closing-"]').first().click()
      await page.getByTestId('close-stage-modal').waitFor()
      await page.waitForTimeout(500)
    } },
  // Step 4: the battery's status message in the chats (Announce to, the preview, the last posting) and its updates.
  { name: 'admin-project-telegram', path: '/admin/modules/projects/4', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('status-preview').waitFor()
      await page.getByTestId('manage-telegram').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
      await page.waitForTimeout(400)
    } },
  { name: 'cabinet-project-updates', path: '/my/projects/4', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByTestId('project-updates').evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 90))
      await page.waitForTimeout(400)
    } },
  { name: 'site-projects', path: '/projects', who: 'guest', size: desktop },
  { name: 'rules', path: '/p/rules', who: 'guest', size: desktop },
  { name: 'cabinet-home', path: '/my', who: 'resident', size: phone },
  { name: 'cabinet-penalties', path: '/my/penalties', who: 'resident', size: phone },
  // Vehicles: the resident's cars with a neighbour's call waiting for an answer, and the admin's list of cars.
  { name: 'cabinet-vehicles', path: '/my/vehicles', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByText(/You are called|Вас викликають/).first().evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await page.waitForTimeout(300)
    } },
  // A car's QR code in its dialog, and the page someone from outside sees after scanning it.
  { name: 'cabinet-vehicle-qr', path: '/my/vehicles', who: 'resident', size: { width: 390, height: 1130 },
    act: async (page) => {
      await page.locator('[data-testid^=vehicle-qr-]').first().click()
      await page.getByTestId('vehicle-qr-make').or(page.getByTestId('vehicle-qr-code')).first().waitFor()
      if (await page.getByTestId('vehicle-qr-make').isVisible()) await page.getByTestId('vehicle-qr-make').click()
      await page.getByTestId('vehicle-qr-code').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'car-qr', path: carQrPath, who: 'guest', size: phone },
  { name: 'admin-vehicles', path: '/admin/modules/vehicles', who: 'admin', size: desktop },
  // Pets: the resident's own with a found dog waiting for an answer, a code to order a tag, the form of a finder, the
  // page behind the code and the admin's list.
  { name: 'cabinet-pets', path: '/my/pets', who: 'resident', size: { width: 390, height: 1320 } },
  { name: 'cabinet-pet-qr', path: '/my/pets', who: 'resident', size: { width: 390, height: 1100 },
    act: async (page) => {
      await page.locator('[data-testid^=pet-qr-]').first().click()
      await page.getByTestId('pet-qr-code').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'cabinet-pet-found', path: '/my/pets', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByTestId('pet-found').click()
      await page.getByTestId('found-send').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'pet-qr', path: petQrPath, who: 'guest', size: phone },
  { name: 'admin-pets', path: '/admin/modules/pets', who: 'admin', size: { width: 1280, height: 620 } },
  // The doorbell: a flat's sticker in the cabinet, the places with a code, and the designs of signs.
  { name: 'cabinet-door-sign', path: '/my/doorbell', who: 'resident', size: { width: 390, height: 1200 },
    act: async (page) => {
      await page.locator('[data-testid^=door-sign-]').first().click()
      await page.getByTestId('design-artdeco').locator('img').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'admin-doorbell', path: '/admin/modules/doorbell', who: 'admin', size: desktop },
  { name: 'admin-doorbell-use', path: '/admin/modules/doorbell', who: 'admin', size: { width: 1280, height: 620 },
    act: async (page) => {
      await page.locator('[data-testid^=point-use-]').last().click()
      await page.getByRole('dialog').waitFor()
      await page.waitForTimeout(500)
    } },
  // What someone sees after scanning the barrier's code.
  { name: 'door-qr', path: barrierQrPath, who: 'guest', size: phone },
  { name: 'admin-door-designs', path: '/admin/modules/doorbell?tab=designs', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('design-artdeco-entrance').locator('img').waitFor()
      await page.waitForTimeout(400)
    } },
  // Requests: the resident's leak with the team's answers, and the dispatcher's board.
  { name: 'cabinet-request', path: '/my/requests/1', who: 'resident', size: phone },
  { name: 'admin-requests', path: '/admin/requests', who: 'admin', size: desktop },
  // Its setup from the deadlines down to the rule that opens a request when a lift stops.
  { name: 'admin-requests-setup', path: '/admin/requests?tab=setup', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByTestId('new-rule').evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await page.waitForTimeout(400)
    } },
  // The general meeting's draft: what is left to do before the start, and its voting sheet.
  { name: 'admin-meeting', path: '/admin/meetings/1', who: 'admin', size: desktop,
    act: async (page) => {
      await page.getByRole('tab').nth(1).click()
      await page.getByTestId('question-1').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'admin-meeting-sheet', path: '/admin/meetings/1', who: 'admin', size: desktop,
    act: meetingTab(3, (page) => page.locator('img[src^="data:image/png"]').first()) },
  // The running voting: the count, and a paper sheet being entered.
  { name: 'admin-meeting-results', path: '/admin/meetings/2', who: 'admin', size: desktop,
    act: async (page) => {
      await page.waitForLoadState('networkidle')
      await page.waitForTimeout(400)
    } },
  { name: 'admin-meeting-votes', path: '/admin/meetings/2', who: 'admin', size: desktop,
    act: meetingTab(1, (page) => page.getByTestId('ballot-add')) },
  { name: 'admin-meeting-report', path: '/admin/meetings/2', who: 'admin', size: desktop,
    act: async (page) => {
      await meetingTab(3, (p) => p.getByTestId('report-preview'))(page)
      await page.waitForTimeout(300)
    } },
  { name: 'admin-meeting-sends', path: '/admin/meetings/2', who: 'admin', size: desktop,
    act: meetingTab(5, (page) => page.getByTestId('send-1')) },
  { name: 'admin-meeting-protocol', path: '/admin/meetings/2', who: 'admin', size: desktop,
    act: meetingTab(4, (page) => page.getByTestId('protocol-pdf')) },
  // The same voting for an owner: their vote and the count, the answers, the sheet to sign.
  { name: 'cabinet-meeting', path: '/my/meetings/2', who: 'resident', size: phone,
    act: async (page) => {
      await page.getByTestId('vote-go').waitFor()
      await page.waitForTimeout(400)
    } },
  { name: 'cabinet-meeting-sign', path: async (demo) => {
      const res = await fetch(`${demo.url}/api/v1/me/meetings/2`, { headers: { Cookie: `${demo.resident.name}=${demo.resident.value}` } })
      return `/my/meetings/2/votes/${(await res.json()).votes[0].id}`
    }, who: 'resident', size: { width: 390, height: 1240 }, act: answerSheet },
  { name: 'cabinet-polls', path: '/my/polls', who: 'resident', size: phone },
  { name: 'cabinet-poll', path: '/my/polls/2', who: 'resident', size: phone },
  { name: 'cabinet-property', path: '/my', who: 'resident', size: phone, act: storageRoom },
  { name: 'cabinet-submit', path: '/my', who: 'resident', size: phone, act: submitForm },
  { name: 'register', path: '/register', who: 'guest', size: phone,
    act: async (page) => {
      // With a bot the page starts in it; the form opens after a question.
      const manual = page.getByRole('button', { name: /немає Telegram|have Telegram/ })
      await manual.or(page.locator('input[aria-haspopup=listbox]').first()).first().waitFor()
      if (await manual.isVisible()) {
        await manual.click()
        await page.getByRole('dialog').getByRole('checkbox').check()
        await page.getByRole('dialog').getByRole('button', { name: /без Telegram|without Telegram/ }).click()
        await page.getByRole('dialog').waitFor({ state: 'detached' })
      }
      const picker = page.locator('input[aria-haspopup=listbox]').first()
      await picker.click()
      await picker.fill('5')
      await page.getByRole('option').first().waitFor({ timeout: 5000 })
      await page.waitForTimeout(300)
    } },
  // Last: it turns a module on that the other pictures' menus don't have.
  { name: 'cabinet-sign-key', path: documentToSign, who: 'resident', size: phone, act: openKeyFile },
]

const shots = only ? allShots.filter((s) => only.includes(s.name)) : allShots

/** Starts the demo and resolves with its first output line: the address and the session cookies. */
function startDemo(lang, port) {
  const proc = spawn('./homelander', ['demo', '--addr', `127.0.0.1:${port}`, '--lang', lang], {
    stdio: ['ignore', 'pipe', 'inherit'],
  })
  const ready = new Promise((resolve, reject) => {
    proc.on('exit', (code) => reject(new Error(`homelander demo exited with ${code}`)))
    createInterface({ input: proc.stdout }).once('line', (line) => resolve(JSON.parse(line)))
  })
  return { proc, ready }
}

async function shoot(browser, demo, lang, theme) {
  const dir = `${out}${lang}`
  await mkdir(dir, { recursive: true })
  for (const shot of shots) {
    if (shot.card) {
      // A report's card is the server's own PNG: fetched, not photographed; one per language.
      if (theme !== 'light') continue
      const c = demo[shot.who]
      const res = await fetch(`${demo.url}/api/v1${shot.card}&lang=${lang}`, { headers: { Cookie: `${c.name}=${c.value}`, 'X-Requested-With': 'homelander' } })
      if (!res.ok) throw new Error(`${shot.card}: ${res.status}`)
      const file = `${dir}/${shot.name}.webp`
      await sharp(Buffer.from(await res.arrayBuffer())).resize(800).webp({ nearLossless: true, quality: 60, effort: 6 }).toFile(file)
      console.log(file.replace(out, 'screenshots/'))
      continue
    }
    const context = await browser.newContext({
      viewport: shot.size,
      deviceScaleFactor: 2,
      colorScheme: theme,
      reducedMotion: 'reduce',
      locale: lang === 'uk' ? 'uk-UA' : 'en-GB',
    })
    await context.addInitScript((l) => {
      localStorage.setItem('locale', l)
      localStorage.setItem('homelander.installDismissed', '1')
    }, lang)
    if (shot.who !== 'guest') {
      // The session cookie is Secure and the demo is plain http, so send it as a header instead.
      const c = demo[shot.who]
      await context.setExtraHTTPHeaders({ Cookie: `${c.name}=${c.value}` })
    }
    const page = await context.newPage()
    const path = typeof shot.path === 'function' ? await shot.path(demo, lang) : shot.path
    await page.goto(demo.url + path, { waitUntil: 'networkidle' })
    await page.waitForTimeout(400)
    if (shot.act) await shot.act(page, lang)
    const file = `${dir}/${shot.name}-${theme}.webp`
    const png = await page.screenshot({ fullPage: Boolean(shot.full) })
    await sharp(png).webp({ nearLossless: true, quality: 60, effort: 6 }).toFile(file)
    console.log(file.replace(out, 'screenshots/'))
    await context.close()
  }
}

const browser = await chromium.launch({ channel: process.env.PW_CHANNEL || undefined })
try {
  for (const [i, lang] of langs.entries()) {
    const { proc, ready } = startDemo(lang, 8090 + i)
    try {
      const demo = await ready
      for (const theme of themes) await shoot(browser, demo, lang, theme)
    } finally {
      proc.kill('SIGTERM')
    }
  }
} finally {
  await browser.close()
}
