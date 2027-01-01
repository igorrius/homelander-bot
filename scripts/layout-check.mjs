// Layout check: opens the housing stock, property and projects pages (and the pages that show premises) on the demo
// community at 1280 and 375 px wide, saves a screenshot of each, and fails when
//   - the page scrolls sideways, or
//   - an element sticks out of its card (anything inside a box that scrolls or clips is fine:
//     the floor grid scrolls sideways inside its card on purpose), or
//   - a popover, bottom sheet or dialog leaves the screen.
//
//   make layout                       # builds the binary first
//   node scripts/layout-check.mjs     # with ./homelander already built
//
// Output: layout-check/<lang>/<name>-<width>.png. LANGS=uk,en (default both); ONLY=<regexp> checks only the shots
// whose name matches; PW_CHANNEL=chrome
// uses the installed Google Chrome instead of Playwright's Chromium. Exits 1 on any problem.

import { spawn } from 'node:child_process'
import { mkdir, rm, writeFile } from 'node:fs/promises'
import { createInterface } from 'node:readline'
import { chromium } from 'playwright'

const out = new URL('../layout-check/', import.meta.url).pathname
const langs = (process.env.LANGS ?? 'uk,en').split(',')
const widths = [
  { width: 1280, height: 900 },
  { width: 375, height: 812 },
]

/** Starts the demo and resolves with its first output line: the address and the session cookies. */
function startDemo(lang, port) {
  const proc = spawn('./homelander', ['demo', '--addr', `127.0.0.1:${port}`, '--lang', lang], { stdio: ['ignore', 'pipe', 'inherit'] })
  const ready = new Promise((resolve, reject) => {
    proc.on('exit', (code) => reject(new Error(`homelander demo exited with ${code}`)))
    createInterface({ input: proc.stdout }).once('line', (line) => resolve(JSON.parse(line)))
  })
  return { proc, ready }
}

async function api(demo, path, method = 'GET', body = undefined) {
  const c = demo.admin
  const r = await fetch(demo.url + '/api/v1' + path, {
    method, headers: { Cookie: `${c.name}=${c.value}`, 'Content-Type': 'application/json', 'X-Requested-With': 'homelander' }, body: body && JSON.stringify(body),
  })
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`)
  return r.json()
}

/** A big house made for the check: eight entrances of nine floors, four flats a floor, two exceptions. */
async function wideHouse(demo) {
  const h = await api(demo, '/admin/houses', 'POST', { name: 'Layout 8', address: '', sortOrder: 99 })
  const rule = { floorFrom: 1, floorTo: 9, perFloor: 4, type: 'apartment', prefix: '', start: 1, entranceFrom: 1, entranceTo: 8,
    exceptions: [{ entrance: 3, floor: 1, count: 2 }, { entrance: 6, floor: 1, count: 0 }] }
  await api(demo, `/admin/houses/${h.id}/premises/apply`, 'POST', { rules: [rule] })
  return h
}

/** A house on a slope: two entrances from the ground floor 0, the second with three flats on it. */
async function groundFloorHouse(demo) {
  const h = await api(demo, '/admin/houses', 'POST', { name: 'Layout ground', address: '', sortOrder: 100 })
  const rule = { floorFrom: 0, floorTo: 5, perFloor: 2, type: 'apartment', prefix: '', start: 1, entranceFrom: 1, entranceTo: 2,
    exceptions: [{ entrance: 1, floor: 0, count: 0 }, { entrance: 2, floor: 0, count: 3 }] }
  await api(demo, `/admin/houses/${h.id}/premises/apply`, 'POST', { rules: [rule] })
  return h
}

/** Shows every module that adds a section to the person card as on, without turning it on for the other shots. */
async function allPersonModules(page) {
  await page.route('**/api/v1/admin/modules', async (route) => {
    const res = await route.fetch()
    const body = await res.json()
    const on = new Set(['vehicles', 'pets', 'penalties'])
    await route.fulfill({ response: res, json: body.map((m) => (on.has(m.code) ? { ...m, enabled: true } : m)) })
  })
}

/** The pages to check, with the ids of the demo's houses, a lived-in premise and a resident. */
async function shotsFor(demo, lang) {
  const houses = await api(demo, '/admin/houses')
  const byKind = (k) => houses.filter((h) => h.kind === k)
  const [h1, h2, h3, h4] = byKind('residential')
  const wide = await wideHouse(demo)
  const ground = await groundFloorHouse(demo)
  const parking = byKind('other')[0]
  const lived = (await api(demo, '/admin/premises?occupied=true&pageSize=1')).items[0]
  const unset = (await api(demo, '/admin/premises?area=missing&pageSize=1')).items[0]
  const resident = (await api(demo, '/admin/users?resident=true&status=active&pageSize=1')).items[0]
  // An export prepared in the background (step 5), so the list of prepared exports has a ready one.
  await api(demo, '/admin/property/exports', 'POST', { house: String(h1.id), lang })
  for (let i = 0; i < 50 && (await api(demo, '/admin/property/exports')).items.some((e) => e.status === 'building'); i++) {
    await new Promise((r) => setTimeout(r, 100))
  }
  // An import file with every kind of line for the preview: areas for house 3 (left without them),
  // a new shop, a line for an unknown house, a living area larger than the total, 40 lines in all.
  const sample = `${out}import-${h3.id}.csv`
  const lines = ['house;number;floor;type;area_total;area_living;rooms;notes']
  for (let n = 133; n < 168; n++) lines.push(`${h3.name};${n};;;${(40 + (n % 7) * 6.35).toFixed(2).replace('.', ',')};;${1 + (n % 3)};`)
  lines.push(`${h3.name};Н-1;1;nonresidential;86,4;;;a long note about the shop that faces the street and has its own entrance`)
  lines.push(`Nowhere;1;;;45;;;`, `${h3.name};170;;;40;45;;`, `${h3.name};171;0;garage;abc;;;`)
  await writeFile(sample, lines.join('\n'))
  // Property: the queue's items, and premises with co-owners (17), an owner abroad with powers of attorney (58),
  // shares that add up to 1/2 (77).
  const queue = (await api(demo, '/admin/property/queue?pageSize=20')).items
  const queueKey = (it) => (it.ownership ? `o${it.ownership.id}` : `p${it.poa.id}`)
  const pdfItem = queue.find((it) => it.documents.some((d) => d.contentType === 'application/pdf') && it.ownership)
  const imageItem = queue.find((it) => it.documents.length > 1)
  const poaItem = queue.find((it) => it.poa)
  const premiseNo = async (house, number) => (await api(demo, `/admin/premises?house=${house}&q=${encodeURIComponent(number)}&pageSize=1`)).items[0]
  const p17 = await premiseNo(h1.id, '17')
  const p58 = await premiseNo(h2.id, '58')
  const p77 = await premiseNo(h2.id, '77')
  const abroad = (await api(demo, `/admin/premises/${p58.id}/property`)).ownerships[0].ownerId
  const cabinetItem = queue.find((it) => (it.ownership ?? it.poa).source === 'cabinet')
  // Files for the cabinet's submit form: a small PDF and a PNG.
  const scanPDF = `${out}extract.pdf`
  const scanPNG = `${out}photo-of-page-2.png`
  await writeFile(scanPDF, '%PDF-1.4\n% layout check\ntrailer << >>\n%%EOF\n')
  await writeFile(scanPNG, Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64'))
  const openSubmit = async (page) => {
    // The last premise of "My home" with Submit: the demo resident's storage room.
    await page.getByTestId('submit-documents').last().click()
    await page.getByTestId('submit-modal').waitFor()
  }
  const polls = await api(demo, '/admin/polls?tab=open')
  const poll = polls.items?.[0]?.id ?? 2
  const finished = (await api(demo, '/admin/polls?tab=finished')).items?.[0]?.id ?? 1
  // Projects (demo): the battery in two stages led by the demo resident, the cameras with three ways to pay
  // where the resident does the work, a draft barrier.
  const active = (await api(demo, '/admin/projects?tab=active')).items
  const battery = active.find((p) => p.stages.length === 2)
  const cameras = active.find((p) => p.payWays.length === 3)
  const barrier = (await api(demo, '/admin/projects?tab=drafts')).items[0]
  // The yard clean-up: no money at all, the team's percentage (§4.3).
  const cleanup = active.find((p) => !p.collectionOn && p.progress?.kind === 'percent')
  return [
    { name: 'stock-house1', who: 'admin', path: `/admin/stock/${h1.id}` },
    { name: 'stock-house2', who: 'admin', path: `/admin/stock/${h2.id}` },
    { name: 'stock-house3-unset', who: 'admin', path: `/admin/stock/${h3.id}` },
    { name: 'stock-parking', who: 'admin', path: `/admin/stock/${parking.id}` },
    { name: 'stock-common', who: 'admin', path: '/admin/stock/common' },
    { name: 'pets-cabinet', who: 'resident', path: '/my/pets' },
    { name: 'pets-form', who: 'resident', path: '/my/pets', popover: true, act2: async (page) => { await page.getByTestId('pet-add').click(); await page.getByTestId('pet-save').waitFor(); await page.waitForTimeout(400) } },
    { name: 'pets-found', who: 'resident', path: '/my/pets', popover: true, act2: async (page) => { await page.getByTestId('pet-found').click(); await page.getByTestId('found-send').waitFor(); await page.waitForTimeout(400) } },
    { name: 'pets-qr', who: 'resident', path: '/my/pets', popover: true, act2: async (page) => { await page.getByTestId('pet-qr-1').click(); await page.getByTestId('pet-qr-code').waitFor(); await page.waitForTimeout(400) } },
    { name: 'pets-admin', who: 'admin', path: '/admin/modules/pets' },
    { name: 'pets-admin-calls', who: 'admin', path: '/admin/modules/pets?tab=calls' },
    { name: 'pets-admin-settings', who: 'admin', path: '/admin/modules/pets?tab=settings' },
    { name: 'stock-popover', who: 'admin', path: `/admin/stock/${h2.id}`, popover: true,
      act2: async (page) => {
        // A premise on a middle floor of section 2.
        await page.locator('[role=grid] button').nth(40).click()
        await page.waitForTimeout(400)
      } },
    { name: 'stock-popover-bottom', who: 'admin', path: `/admin/stock/${h1.id}`, popover: true,
      act2: async (page) => {
        await page.locator('[role=grid] button').last().click()
        await page.waitForTimeout(400)
      } },
    { name: 'stock-add', who: 'admin', path: `/admin/stock/${h2.id}`, popover: true,
      act2: async (page) => {
        await page.locator('[role=grid] [role=row]').first().locator('button').last().click()
        await page.waitForTimeout(400)
      } },
    { name: 'stock-preview', who: 'admin', path: `/admin/stock/${h3.id}`, popover: true,
      act2: async (page) => {
        // House 3 has no rules yet: add one, then preview.
        await page.locator('button:has(svg.tabler-icon-plus)').first().click()
        await page.locator('button:has(svg.tabler-icon-eye)').first().click()
        await page.getByRole('dialog').waitFor()
        await page.locator('[data-testid^=preview-]:not([data-disabled]):not([disabled])').first().click()
        await page.waitForTimeout(400)
      } },
    // Houses with entrances: four (the demo's, one flat on floor 1 of entrance 2) and eight.
    { name: 'stock-entrances', who: 'admin', path: `/admin/stock/${h4.id}` },
    { name: 'stock-entrances-8', who: 'admin', path: `/admin/stock/${wide.id}` },
    { name: 'stock-entrance-rename', who: 'admin', path: `/admin/stock/${h4.id}`, popover: true,
      act2: async (page) => {
        await page.locator('[role=grid] [role=columnheader] button').nth(1).click()
        await page.getByTestId('entrance-popover').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'stock-entrance-popover', who: 'admin', path: `/admin/stock/${h4.id}`, popover: true,
      act2: async (page) => {
        // A flat in the last entrance, on the top floor.
        await page.locator('[role=grid] [role=row]').nth(1).locator('[role=gridcell]').last().locator('button').first().click()
        await page.waitForTimeout(400)
      } },
    { name: 'stock-entrances-8-rules', who: 'admin', path: `/admin/stock/${wide.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('entrance-ranges').scrollIntoViewIfNeeded()
        await page.waitForTimeout(300)
      } },
    // The ground floor 0, and the rules opened with one exception outside its rule.
    { name: 'stock-ground-floor', who: 'admin', path: `/admin/stock/${ground.id}` },
    { name: 'stock-rules-error', who: 'admin', path: `/admin/stock/${ground.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('rules-edit').click()
        await page.getByTestId('rule-exception').first().getByRole('textbox').nth(1).fill('9')
        await page.getByTestId('rule-summary').scrollIntoViewIfNeeded()
        await page.waitForTimeout(300)
      } },
    { name: 'stock-list-entrances', who: 'admin', path: `/admin/stock/list?house=${h4.id}` },
    { name: 'house-entrances', who: 'admin', path: `/admin/houses/${h4.id}` },
    { name: 'stock-list', who: 'admin', path: '/admin/stock/list' },
    { name: 'stock-areas', who: 'admin', path: '/admin/stock/areas' },
    { name: 'stock-import', who: 'admin', path: '/admin/stock/import' },
    { name: 'stock-import-preview', who: 'admin', path: '/admin/stock/import',
      act2: async (page) => {
        await page.locator('input[type=file]').setInputFiles(sample)
        await page.getByTestId('import-preview').waitFor({ timeout: 10000 })
        await page.waitForTimeout(300)
      } },
    { name: 'stock-import-errors', who: 'admin', path: '/admin/stock/import',
      act2: async (page) => {
        await page.locator('input[type=file]').setInputFiles(sample)
        const preview = page.getByTestId('import-preview')
        await preview.waitFor({ timeout: 10000 })
        await preview.locator('label').last().click() // the "errors" filter
        await page.waitForTimeout(300)
      } },
    { name: 'premise-card', who: 'admin', path: `/admin/premises/${lived.id}` },
    { name: 'premise-card-unset', who: 'admin', path: `/admin/premises/${unset.id}` },
    { name: 'property-queue', who: 'admin', path: '/admin/property' },
    { name: 'property-queue-pdf', who: 'admin', path: `/admin/property?item=${queueKey(pdfItem)}` },
    { name: 'property-queue-images', who: 'admin', path: `/admin/property?item=${queueKey(imageItem)}` },
    { name: 'property-queue-poa', who: 'admin', path: `/admin/property?item=${queueKey(poaItem)}` },
    { name: 'property-reject', who: 'admin', path: `/admin/property?item=${queueKey(pdfItem)}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('reject').click()
        await page.getByTestId('reason-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'premise-property', who: 'admin', path: `/admin/premises/${p17.id}`,
      act2: async (page) => {
        await page.getByTestId('owners-card').locator('.mantine-Accordion-control').click()
        await page.waitForTimeout(400)
      } },
    { name: 'premise-property-poa', who: 'admin', path: `/admin/premises/${p58.id}`,
      act2: async (page) => {
        await page.getByTestId('poas-card').locator('.mantine-Accordion-control').click()
        await page.waitForTimeout(400)
      } },
    { name: 'premise-property-warning', who: 'admin', path: `/admin/premises/${p77.id}` },
    { name: 'property-upload', who: 'admin', path: `/admin/premises/${p17.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('upload-document').click()
        await page.getByTestId('upload-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'property-owner-new', who: 'admin', path: `/admin/premises/${p17.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('add-owner').click()
        await page.getByTestId('ownership-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'property-poa-new', who: 'admin', path: `/admin/premises/${p58.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('add-poa').click()
        await page.getByTestId('poa-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'property-owners', who: 'admin', path: '/admin/property/owners' },
    // The community reports (reports step 3): coverage and the register on Housing stock → Reports, the register on
    // Property → Report, and the counts on the cabinet's My home.
    { name: 'stock-reports', who: 'admin', path: '/admin/stock/reports',
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    { name: 'stock-reports-register-closed', who: 'admin', path: '/admin/stock/reports?report=register',
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-level').locator('label').nth(1).click()
        await page.waitForTimeout(300)
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    // Post to chats for a community report: the labels are picked in the dialog.
    { name: 'stock-reports-post', who: 'admin', path: '/admin/stock/reports', popover: true,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-post').click()
        await page.getByTestId('report-post-labels').click()
        // The demo's "residents" label carries the news topic; the role labels (Administrator, …) reach only people.
        await page.getByRole('option', { name: 'residents', exact: true }).click()
        await page.getByTestId('report-post-places').waitFor({ timeout: 10000 })
        await page.getByRole('dialog').locator('h2').click() // closes the label list, not the dialog
        await page.waitForTimeout(400)
      } },
    { name: 'property-report', who: 'admin', path: '/admin/property/report',
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    // The audit export (step 5): the demo is small, so it downloads at once; a large one is prepared in the background.
    { name: 'property-export', who: 'admin', path: '/admin/property/export' },
    { name: 'property-export-large', who: 'admin', path: '/admin/property/export',
      before: async (page) => {
        await page.route('**/api/v1/admin/property/export/estimate*', async (route) => {
          const res = await route.fetch()
          const body = await res.json()
          await route.fulfill({ response: res, json: { ...body, size: 184_000_000, documentBytes: 183_500_000, background: true } })
        })
      } },
    { name: 'property-owner', who: 'admin', path: `/admin/property/owners/${abroad}` },
    { name: 'stock-ownership', who: 'admin', path: `/admin/stock/${h1.id}`,
      act2: async (page) => {
        await page.locator('.mantine-SegmentedControl-root label').nth(2).click()
        await page.waitForTimeout(400)
      } },
    { name: 'backups', who: 'admin', path: '/admin/backups' },
    { name: 'houses', who: 'admin', path: '/admin/houses' },
    { name: 'house', who: 'admin', path: `/admin/houses/${h1.id}` },
    { name: 'users', who: 'admin', path: '/admin/users' },
    { name: 'user-premises', who: 'admin', path: `/admin/users/${resident.id}?tab=apartments` },
    // The person card with every module section on: its menu (on a phone, the menu alone) and one module section.
    { name: 'user-card', who: 'admin', path: `/admin/users/${resident.id}`, before: allPersonModules },
    { name: 'user-card-penalties', who: 'admin', path: `/admin/users/${resident.id}?tab=penalties`, before: allPersonModules },
    { name: 'applications', who: 'admin', path: '/admin/applications' },
    { name: 'poll-new', who: 'admin', path: '/admin/modules/polls/new' },
    { name: 'poll', who: 'admin', path: `/admin/modules/polls/${poll}` },
    // The Report tab (reports step 1): the card's preview, the level switch and the downloads.
    { name: 'poll-report', who: 'admin', path: `/admin/modules/polls/${poll}?tab=report`,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(300)
      } },
    { name: 'poll-report-closed', who: 'admin', path: `/admin/modules/polls/${finished}?tab=report`,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-level').locator('label').nth(1).click()
        await page.waitForTimeout(300)
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    // Post to chats (reports step 4): the confirm dialog with the chats it reaches and the pin switch.
    { name: 'poll-report-post', who: 'admin', path: `/admin/modules/polls/${poll}?tab=report`, popover: true,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-post').click()
        await page.getByTestId('report-post-places').waitFor({ timeout: 10000 })
        await page.waitForTimeout(400)
      } },
    { name: 'data', who: 'admin', path: '/admin/data' },
    // The Feed editor with Important on: the date-and-time field typed as the language writes it.
    { name: 'feed-post-important', who: 'admin', path: '/admin/modules/feed/posts/new',
      act2: async (page) => {
        await page.getByRole('switch', { name: /Важливе|Important/ }).click()
        const until = page.getByRole('textbox', { name: /Актуально до|Relevant until/ })
        await until.fill(lang === 'uk' ? '24.12.2030 18:00' : '12/24/2030 6:00 PM')
        await page.waitForTimeout(300)
      } },
    { name: 'register-without-telegram', who: 'guest', path: '/register',
      act2: async (page) => {
        await page.getByRole('button', { name: /немає Telegram|have Telegram/ }).click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(400)
      } },
    { name: 'register', who: 'guest', path: '/register', popover: true,
      act2: async (page) => {
        // With a bot the page starts in it; the form opens after a question.
        const manual = page.getByRole('button', { name: /немає Telegram|have Telegram/ })
        await manual.or(page.locator('input[aria-haspopup=listbox]').first()).first().waitFor()
        if (await manual.isVisible()) {
          await manual.click()
          await page.getByRole('dialog').getByRole('checkbox').check()
          await page.getByRole('dialog').getByRole('button', { name: /без Telegram|without Telegram/ }).click()
          await page.getByRole('dialog').waitFor({ state: 'detached' })
        }
        await page.getByRole('combobox').first().waitFor()
        const picker = page.locator('input[aria-haspopup=listbox]').first()
        await picker.click()
        await picker.fill('1')
        await page.getByRole('option').first().waitFor({ timeout: 5000 })
        await page.waitForTimeout(300)
      } },
    { name: 'home', who: 'guest', path: '/' },
    { name: 'cabinet', who: 'resident', path: '/my' },
    { name: 'cabinet-poll', who: 'resident', path: `/my/polls/${poll}` },
    { name: 'cabinet-poll-finished', who: 'resident', path: `/my/polls/${finished}` },
    // Cabinet submissions (step 4): the blocks under My home, the form for an owner with two files, the form for a
    // power of attorney, the form's errors, withdrawing, and the submission in the admin queue.
    { name: 'cabinet-property', who: 'resident', path: '/my', popover: true,
      act2: async (page) => {
        await page.locator('[data-testid^=my-record-]').last().scrollIntoViewIfNeeded()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-submit-owner', who: 'resident', path: '/my', popover: true,
      act2: async (page) => {
        await openSubmit(page)
        await page.getByTestId('submit-modal').locator('input[type=file]').setInputFiles([scanPDF, scanPNG])
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-submit-poa', who: 'resident', path: '/my', popover: true,
      act2: async (page) => {
        await openSubmit(page)
        await page.getByTestId('submit-kind').locator('label').nth(1).click()
        await page.getByTestId('submit-modal').locator('input[type=file]').setInputFiles([scanPDF])
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-submit-errors', who: 'resident', path: '/my', popover: true,
      act2: async (page) => {
        await openSubmit(page)
        await page.getByTestId('submit-send').click()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-withdraw', who: 'resident', path: '/my', popover: true,
      act2: async (page) => {
        await page.getByTestId('withdraw').first().click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'property-queue-cabinet', who: 'admin', path: `/admin/property?item=${queueKey(cabinetItem)}` },
    // Last: it writes the file's valid lines (later shots of this width see house 3 with areas).
    { name: 'admin-projects', who: 'admin', path: '/admin/modules/projects' },
    { name: 'admin-projects-new', who: 'admin', path: '/admin/modules/projects', popover: true,
      act2: async (page) => {
        await page.getByRole('button', { name: /Новий проєкт|New project/ }).click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'admin-projects-settings', who: 'admin', path: '/admin/modules/projects/settings' },
    // An admin manages every project in the admin panel (owner, 2026-12-03): the full management with money
    // (the battery, two stages; the cameras, one collection), without money (the clean-up), a draft, the queue.
    { name: 'admin-project', who: 'admin', path: `/admin/modules/projects/${battery.id}` },
    { name: 'admin-project-cameras', who: 'admin', path: `/admin/modules/projects/${cameras.id}` },
    { name: 'admin-projects-queue', who: 'admin', path: '/admin/modules/projects?tab=queue' },
    { name: 'admin-record', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('record-contribution').click()
        await page.getByTestId('record-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'admin-history', who: 'admin', path: `/admin/modules/projects/${cameras.id}`, popover: true,
      act2: async (page) => {
        const block = page.getByTestId('manage-contributions')
        await block.getByText(/^(Усі|All)$/).click()
        await block.getByRole('button', { name: /^(Історія|History)$/ }).first().click()
        await page.getByTestId('history').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'admin-stage-new', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('add-stage').click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    // Step 3: expenses with receipts, their history, and a stage's closing record (note, photos and acts).
    { name: 'admin-expense-new', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('add-expense').click()
        await page.getByTestId('expense-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'admin-expense-history', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        const block = page.getByTestId('manage-expenses')
        await block.getByRole('button', { name: /^(Історія|History)$/ }).first().click()
        await page.getByTestId('expense-history').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'admin-stage-close', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('manage-stages').locator('[data-testid^="closing-"]').first().click()
        await page.getByTestId('close-stage-modal').waitFor()
        await page.waitForTimeout(500)
      } },
    { name: 'admin-project-draft', who: 'admin', path: `/admin/modules/projects/${barrier.id}` },
    { name: 'admin-project-delete', who: 'admin', path: `/admin/modules/projects/${cameras.id}`, popover: true,
      act2: async (page) => {
        await page.getByRole('button', { name: /^(Видалити|Delete)$/ }).click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-projects', who: 'resident', path: '/my/projects' },
    { name: 'cabinet-projects-mine', who: 'resident', path: '/my/projects?tab=mine' },
    { name: 'cabinet-projects-finished', who: 'resident', path: '/my/projects?tab=finished' },
    { name: 'cabinet-project', who: 'resident', path: `/my/projects/${cameras.id}` },
    { name: 'cabinet-project-stages', who: 'resident', path: `/my/projects/${battery.id}` },
    { name: 'cabinet-project-nomoney', who: 'resident', path: `/my/projects/${cleanup.id}` },
    { name: 'cabinet-manage-nomoney', who: 'resident', path: `/my/projects/${cleanup.id}/manage` },
    { name: 'admin-project-nomoney', who: 'admin', path: `/admin/modules/projects/${cleanup.id}` },
    // The project report (reports step 2): the admin's Report tab at the closed level, the progress report, and the
    // team's report in the cabinet (the lead of the battery: level switch, PDF and CSV in a dialog).
    { name: 'admin-project-report', who: 'admin', path: `/admin/modules/projects/${battery.id}?tab=report`,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-level').locator('label').nth(1).click()
        await page.waitForTimeout(300)
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    { name: 'admin-project-report-progress', who: 'admin', path: `/admin/modules/projects/${cleanup.id}?tab=report`,
      act2: async (page) => {
        await page.getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    { name: 'cabinet-project-report', who: 'resident', path: `/my/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('project-report-open').click()
        await page.getByRole('dialog').getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.waitForTimeout(500)
      } },
    // The battery's lead (the Project tick) posts its report card from the cabinet's report dialog.
    { name: 'cabinet-project-report-post', who: 'resident', path: `/my/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('project-report-open').click()
        await page.getByRole('dialog').getByTestId('report-preview').waitFor({ timeout: 20000 })
        await page.getByTestId('report-post').click()
        await page.getByTestId('report-post-places').waitFor({ timeout: 10000 })
        await page.waitForTimeout(400)
      } },
    { name: 'cabinet-manage-lead', who: 'resident', path: `/my/projects/${battery.id}/manage` },
    { name: 'cabinet-manage-work', who: 'resident', path: `/my/projects/${cameras.id}/manage` },
    // In the cabinet an admin outside the team sees the project as a resident: no Manage.
    { name: 'cabinet-project-admin', who: 'admin', path: `/my/projects/${cameras.id}` },
    { name: 'cabinet-stage-new', who: 'resident', path: `/my/projects/${battery.id}/manage`, popover: true,
      act2: async (page) => {
        await page.getByTestId('add-stage').click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    // The collection (step 2): the resident's "I contributed", the queue of their battery, the team's list.
    { name: 'cabinet-contribute', who: 'resident', path: `/my/projects/${cameras.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('i-contributed').click()
        await page.getByTestId('contribute-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-queue', who: 'resident', path: '/my/projects?tab=queue' },
    { name: 'cabinet-queue-reject', who: 'resident', path: '/my/projects?tab=queue', popover: true,
      act2: async (page) => {
        await page.getByRole('button', { name: /^(Відхилити|Reject)$/ }).first().click()
        await page.getByTestId('reason-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-contributions-all', who: 'resident', path: `/my/projects/${battery.id}/manage`,
      act2: async (page) => {
        await page.getByTestId('manage-contributions').getByText(/^(Усі|All)$/).click()
        await page.getByTestId('manage-contributions').locator('[data-testid^="contribution-"]').nth(3).waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-record', who: 'resident', path: `/my/projects/${battery.id}/manage`, popover: true,
      act2: async (page) => {
        await page.getByTestId('record-contribution').click()
        await page.getByTestId('record-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-record-other', who: 'resident', path: `/my/projects/${battery.id}/manage`, popover: true,
      act2: async (page) => {
        await page.getByTestId('record-contribution').click()
        const modal = page.getByTestId('record-modal')
        await modal.waitFor()
        await modal.getByText(/^(Інше джерело|Another source)$/).click()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-expense-edit', who: 'resident', path: `/my/projects/${battery.id}/manage`, popover: true,
      act2: async (page) => {
        await page.getByTestId('manage-expenses').getByRole('button', { name: /^(Виправити|Correct)$/ }).first().click()
        await page.getByTestId('expense-modal').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-history', who: 'resident', path: `/my/projects/${battery.id}/manage`, popover: true,
      act2: async (page) => {
        const block = page.getByTestId('manage-contributions')
        await block.getByText(/^(Усі|All)$/).click()
        await block.getByRole('button', { name: /^(Історія|History)$/ }).first().click()
        await page.getByTestId('history').waitFor()
        await page.waitForTimeout(300)
      } },
    // Step 4: the status message in the chats (Announce to, the preview, Post status) and updates as Feed posts.
    { name: 'admin-status-post', who: 'admin', path: `/admin/modules/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('status-preview').waitFor()
        await page.getByTestId('post-status').click()
        await page.getByRole('dialog').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-update-new', who: 'resident', path: `/my/projects/${battery.id}`, popover: true,
      act2: async (page) => {
        await page.getByTestId('write-update').click()
        await page.getByTestId('update-body').waitFor()
        await page.waitForTimeout(300)
      } },
    { name: 'cabinet-feed-updates', who: 'resident', path: '/my/feed' },
    { name: 'public-projects', who: 'guest', path: '/projects' },
    { name: 'public-project', who: 'guest', path: `/projects/${cameras.id}` },
    { name: 'public-project-stages', who: 'guest', path: `/projects/${battery.id}` },
    { name: 'public-project-nomoney', who: 'guest', path: `/projects/${cleanup.id}` },
    { name: 'stock-import-applied', who: 'admin', path: '/admin/stock/import',
      act2: async (page) => {
        // A new storage room each time, so Apply always has something to write.
        const fresh = `${out}applied-${Date.now()}.csv`
        await writeFile(fresh, [...lines, `${h3.name};S-${Date.now() % 100000};-1;storage;5;;;`].join('\n'))
        await page.locator('input[type=file]').setInputFiles(fresh)
        const preview = page.getByTestId('import-preview')
        await preview.waitFor({ timeout: 10000 })
        await preview.getByRole('button').filter({ hasText: /Застосувати|Apply/ }).click()
        await page.getByTestId('import-skipped').waitFor({ timeout: 10000 })
        await page.waitForTimeout(300)
      } },
  ]
}

/** Runs in the page: what is out of place. */
function problems() {
  const out = []
  const doc = document.documentElement
  if (doc.scrollWidth > doc.clientWidth + 1) out.push(`the page scrolls sideways: ${doc.scrollWidth}px in ${doc.clientWidth}px`)
  const name = (el) => {
    const id = el.getAttribute('data-testid') || el.getAttribute('aria-label') || (el.textContent ?? '').trim().slice(0, 40)
    return `<${el.tagName.toLowerCase()} class="${String(el.className).slice(0, 60)}"> ${JSON.stringify(id)}`
  }
  const clips = (el, stop) => {
    for (let p = el.parentElement; p && p !== stop; p = p.parentElement) {
      if (['auto', 'scroll', 'hidden', 'clip'].includes(getComputedStyle(p).overflowX)) return true
    }
    return false
  }
  for (const card of document.querySelectorAll('.mantine-Card-root, .mantine-Paper-root')) {
    const c = card.getBoundingClientRect()
    if (c.width === 0 || c.height === 0) continue
    for (const el of card.querySelectorAll('*')) {
      const r = el.getBoundingClientRect()
      if (r.width <= 1 || r.height <= 1) continue // hidden or visually hidden
      const st = getComputedStyle(el)
      if (st.position === 'fixed' || st.visibility === 'hidden') continue
      if (clips(el, card)) continue
      if (r.right > c.right + 1 || r.left < c.left - 1) {
        out.push(`${name(el)} sticks out of its card by ${Math.round(Math.max(r.right - c.right, c.left - r.left))}px`)
        break // one per card is enough
      }
    }
  }
  for (const d of document.querySelectorAll('.mantine-Popover-dropdown, .mantine-Drawer-content, .mantine-Modal-content')) {
    const r = d.getBoundingClientRect()
    if (r.width === 0) continue
    if (r.left < -1 || r.right > window.innerWidth + 1) out.push(`${name(d)} leaves the screen: ${Math.round(r.left)}..${Math.round(r.right)} of ${window.innerWidth}`)
  }
  return out
}

/** Checks every shot of one language at one width on its own demo, and prints each problem as soon as it is found. */
async function check(browser, demo, lang, size) {
  const dir = `${out}${lang}`
  await mkdir(dir, { recursive: true })
  const only = process.env.ONLY ? new RegExp(process.env.ONLY) : null
  const shots = (await shotsFor(demo, lang)).filter((s) => !only || only.test(s.name))
  const found = []
  const problem = (p) => {
    found.push(p)
    console.error(`✗ ${p}`)
  }
  for (const shot of shots) {
    const context = await browser.newContext({ viewport: size, deviceScaleFactor: 1, reducedMotion: 'reduce', locale: lang === 'uk' ? 'uk-UA' : 'en-GB' })
    await context.addInitScript((l) => {
      localStorage.setItem('locale', l)
      localStorage.setItem('homelander.installDismissed', '1')
    }, lang)
    if (shot.who !== 'guest') {
      const c = demo[shot.who]
      await context.setExtraHTTPHeaders({ Cookie: `${c.name}=${c.value}` })
    }
    const page = await context.newPage()
    const label = `${lang} ${shot.name} @${size.width}`
    try {
      if (shot.before) await shot.before(page)
      await page.goto(demo.url + shot.path, { waitUntil: 'networkidle' })
      await page.waitForTimeout(300)
      if (shot.act2) await shot.act2(page)
      const file = `${dir}/${shot.name}-${size.width}.png`
      await page.screenshot({ path: file, fullPage: !shot.popover })
      for (const p of await page.evaluate(problems)) problem(`${label}: ${p}`)
      console.log(`${label}: ok → ${file.replace(out, 'layout-check/')}`)
    } catch (err) {
      problem(`${label}: ${err.message.split('\n')[0]}`)
    } finally {
      await context.close()
    }
  }
  return found
}

// Every language × width runs at the same time on a demo of its own, so no run sees another's changes.
// WORKERS limits how many run at once (default: all of them, four with two languages).
const runs = langs.flatMap((lang) => widths.map((size) => ({ lang, size })))
const workers = Math.max(1, Number(process.env.WORKERS) || runs.length)

await rm(out, { recursive: true, force: true })
const browser = await chromium.launch({ channel: process.env.PW_CHANNEL || undefined })
const all = []
try {
  let next = 0
  const worker = async () => {
    while (next < runs.length) {
      const i = next++
      const { lang, size } = runs[i]
      const { proc, ready } = startDemo(lang, 8190 + i)
      try {
        all.push(...(await check(browser, await ready, lang, size)))
      } finally {
        proc.kill('SIGTERM')
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(workers, runs.length) }, worker))
} finally {
  await browser.close()
}
if (all.length > 0) {
  console.error(`\n${all.length} layout problem(s):\n${all.map((p) => `  - ${p}`).join('\n')}`)
  process.exit(1)
}
console.log('\nLayout check passed.')
