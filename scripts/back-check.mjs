// Back button check: walks the app as a phone's installed app does, in a real browser on the demo
// community with a full-window site whose page is on the bar's middle button, and presses back until
// it leaves. Fails when a press changes nothing or a menu's pages pile up.
//
//   make back                         # builds the binary first
//   node scripts/back-check.mjs       # with ./homelander already built
//   node scripts/back-check.mjs session   # only the checks with "session" in the name
//
// The rule itself is in web/src/lib/appHistory.ts; jsdom has no real history, hence this script.
// PW_CHANNEL=chrome uses the installed Google Chrome instead of Playwright's Chromium.

import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import { crc32 } from 'node:zlib'
import { chromium } from 'playwright'

const proc = spawn('./homelander', ['demo', '--addr', '127.0.0.1:8096', '--lang', 'en'], { stdio: ['ignore', 'pipe', 'inherit'] })
const demo = await new Promise((resolve, reject) => {
  proc.on('exit', (code) => reject(new Error(`homelander demo exited with ${code}`)))
  createInterface({ input: proc.stdout }).once('line', (line) => resolve(JSON.parse(line)))
})
const cookie = { Cookie: `${demo.admin.name}=${demo.admin.value}` }

async function api(method, path, body) {
  const form = body instanceof FormData
  const r = await fetch(`${demo.url}/api/v1${path}`, { method, body: form ? body : body && JSON.stringify(body),
    headers: { ...cookie, 'X-Requested-With': 'homelander', ...(form ? {} : { 'Content-Type': 'application/json' }) } })
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`)
  return r.status === 204 ? null : r.json()
}

/** A zip of text files, stored without compression. */
function zip(files) {
  const parts = []
  const central = []
  let offset = 0
  for (const [name, text] of Object.entries(files)) {
    const data = Buffer.from(text)
    const head = Buffer.alloc(26)
    head.writeUInt16LE(20, 0)
    head.writeUInt32LE(crc32(data), 10)
    head.writeUInt32LE(data.length, 14)
    head.writeUInt32LE(data.length, 18)
    head.writeUInt16LE(name.length, 22)
    const dir = Buffer.alloc(14)
    dir.writeUInt32LE(offset, 10)
    central.push(Buffer.from('PK\x01\x02\x14\x00'), head, dir, Buffer.from(name))
    parts.push(Buffer.from('PK\x03\x04'), head, Buffer.from(name), data)
    offset += 30 + name.length + data.length
  }
  const end = Buffer.alloc(22)
  end.write('PK\x05\x06')
  end.writeUInt16LE(Object.keys(files).length, 8)
  end.writeUInt16LE(Object.keys(files).length, 10)
  end.writeUInt32LE(Buffer.concat(central).length, 12)
  end.writeUInt32LE(offset, 16)
  return Buffer.concat([...parts, ...central, end])
}

// A paper for everyone, which the server opens itself, and one for residents, which goes through the app.
await api('PUT', '/admin/modules/documents', { enabled: true })
const papers = {}
for (const visibility of ['public', 'residents']) {
  const file = new FormData()
  file.append('file', new Blob([Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')]), 'paper.png')
  const { fileId } = await api('POST', '/admin/documents/files', file)
  const { link } = await api('POST', '/admin/documents', { title: `Paper for ${visibility}`, section: '', description: '', date: '', visibility, fileId })
  papers[visibility] = new URL(link).pathname
}

const html = (name) => `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>${name}</title></head><body>
<a id="logo" href="/" target="_top">Home</a> <a id="news" href="/news" target="_top">News</a> <a id="about" href="/about" target="_top">About</a>
<homelander-account></homelander-account><h1>${name}</h1>
<a id="paper" href="${papers.public}" target="_blank" rel="noopener">Charter</a> <a id="minutes" href="${papers.residents}" target="_blank" rel="noopener">Minutes</a>
<a href="https://github.com/igorrius/homelander-bot" target="_blank" rel="noopener">Powered by homelander-bot</a></body></html>`

const form = new FormData()
form.append('zip', new Blob([zip({ 'index.html': html('Home'), 'news.html': html('News'), 'about.html': html('About'), 'homelander.json': '{"layout":"full"}' })]), 'site.zip')
const site = await api('POST', '/admin/pages', form)
await api('POST', `/admin/pages/${site.id}/publish`)
await api('PUT', '/admin/site/menu', { center: 'site', order: ['cabinet', 'feed'] })

const browser = await chromium.launch({ channel: process.env.PW_CHANNEL || undefined })

/** The installed app just opened from its icon. */
async function launch(start = '/my') {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, locale: 'en-GB' })
  await context.setExtraHTTPHeaders(cookie) // the session cookie is Secure and the demo is plain http
  await context.addInitScript(() => {
    const real = window.matchMedia.bind(window)
    window.matchMedia = (q) => (q.includes('display-mode: standalone') ? { ...real('all'), matches: true, media: q, addEventListener() {}, removeEventListener() {} } : real(q))
  })
  const page = await context.newPage()
  // A link that opens a window of its own puts it on top; back there knows nothing of the window below.
  const front = () => context.pages().at(-1)
  // A signed file's address differs each time.
  const at = () => new URL(front().url()).pathname.replace(/^\/api\/.*/, 'file')
  // Long enough for a page to open and for anything it does to the history on its own.
  const settle = () => page.waitForTimeout(1000)
  const frame = () => page.frameLocator('iframe').last()
  const tap = async (locator) => { await locator.click({ timeout: 10000 }); await settle() }
  await page.goto(demo.url + start)
  // Opened on the cabinet, the app moves to the page of the middle button once the site's settings
  // are loaded. On a busy runner that takes longer than settle, and a press of back would come first.
  if (start === '/my') await page.waitForURL(demo.url + '/', { timeout: 10000 }).catch(() => {})
  await settle()
  return {
    page, at, settle,
    site: (selector) => tap(frame().locator(selector).last()),
    bar: (path) => tap(page.locator(`nav a[href="${path}"]`).last()),
    open: (path) => tap(page.locator(`a[href="${path}"]`).last()),
    burger: () => tap(page.locator('header button.mantine-Burger-root')),
    async panel(path) { await this.burger(); await tap(page.locator(`nav a[href="${path}"]`).first()) },
    async account(path) { await tap(page.locator('header button[aria-haspopup=menu]').last()); await tap(page.locator(`[role=menu] a[href="${path}"]`)) },
    /** Presses back until the app is left; the pages seen on the way, the current one first. */
    async out() {
      const seen = [at()]
      const cdp = await context.newCDPSession(front())
      for (let i = 0; i < 15; i++) {
        const { currentIndex, entries } = await cdp.send('Page.getNavigationHistory')
        const before = entries[currentIndex - 1]
        if (!before || before.url === 'about:blank') return seen
        await cdp.send('Page.navigateToHistoryEntry', { entryId: before.id })
        await settle()
        seen.push(at())
      }
      return seen
    },
  }
}

const tapLink = async (a, name) => { await a.page.getByRole('link', { name }).first().click(); await a.settle() }

const tapButton = async (a, name) => { await a.page.getByRole('button', { name }).click(); await a.settle() }

/** The session ends on the server; the browser no longer sends a working cookie. */
const endSession = (a) => a.page.context().setExtraHTTPHeaders({})
/** The person comes back to the app, which Android kept open. */
const comeBack = async (a) => { await a.page.evaluate(() => window.dispatchEvent(new Event('visibilitychange'))); await a.settle() }

const checks = {
  'opened and left at once': [['/'], async () => {}],
  'the logo on the home page': [['/'], async (a) => { for (let i = 0; i < 3; i++) await a.site('#logo') }],
  'the cabinet and back from the site, three times': [['/my', '/'], async (a) => {
    for (let i = 0; i < 3; i++) { await a.bar('/'); await a.site('a[part=cabinet]') }
  }],
  // The sign-in comes up by itself, in place of the page; the site back from it stays open to a guest.
  'the session ended while the app was open on the site': [['/login'], async (a) => { await endSession(a); await comeBack(a) }],
  'the session ended and the app reloaded on the site': [['/login'], async (a) => { await endSession(a); await a.page.reload(); await a.settle() }],
  'the session ended on a page of the site': [['/login', '/'], async (a) => { await a.site('#news'); await endSession(a); await comeBack(a) }],
  'sections of the cabinet': [['/my/feed', '/'], async (a) => { await a.bar('/my'); await a.bar('/my/feed'); await a.bar('/my'); await a.bar('/my/feed') }],
  'from a page inside a section to another section': [['/my', '/'], async (a) => {
    await a.bar('/my/feed'); await a.page.locator('a[href^="/my/feed/"]').first().click(); await a.settle(); await a.bar('/my')
  }],
  'pages of the site are steps': [['/about', '/news', '/'], async (a) => { await a.site('#news'); await a.site('#about') }],
  'home from a page of the site': [['/'], async (a) => { await a.site('#news'); await a.site('#about'); await a.site('#logo') }],
  'sections of the panel': [['/admin/chats', '/admin', '/'], async (a) => {
    await a.site('a[part=admin]'); await a.panel('/admin/users'); await a.panel('/admin/roles'); await a.panel('/admin/chats')
  }],
  'the panel opened from the cabinet': [['/admin/users', '/admin', '/my', '/'], async (a) => {
    await a.bar('/my'); await a.account('/admin'); await a.panel('/admin/chats'); await a.panel('/admin'); await a.panel('/admin/users')
  }],
  'out of the panel to the cabinet': [['/my', '/'], async (a) => { await a.site('a[part=admin]'); await a.panel('/admin/users'); await a.account('/my') }],
  'out of the panel to the site': [['/'], async (a) => { await a.site('a[part=admin]'); await a.panel('/admin/users'); await a.account('/') }],
  'the app opened on the panel, then the cabinet': [['/my'], async (a) => { await a.account('/my') }, '/admin'],
  'a document from the cabinet': [[papers.public, '/my/documents'], async (a) => { await a.open(papers.public) }, '/my/documents'],
  'documents one after another': [[papers.public, '/my/documents'], async (a) => {
    await a.open(papers.residents); await a.page.goBack(); await a.settle(); await a.open(papers.public)
  }, '/my/documents'],
  'a residents’ document from the cabinet': [['file', '/my/documents'], async (a) => { await a.open(papers.residents) }, '/my/documents'],
  'a document from the list on the site': [[papers.public, '/documents'], async (a) => { await a.open(papers.public) }, '/documents'],
  'a document from a page of the site': [[papers.public, '/news', '/'], async (a) => { await a.site('#news'); await a.site('#paper') }],
  'a residents’ document from a page of the site': [['file', '/news', '/'], async (a) => { await a.site('#news'); await a.site('#minutes') }],
  'a document from the panel': [['file', '/admin/documents', '/admin', '/'], async (a) => {
    await a.site('a[part=admin]'); await a.panel('/admin/documents'); await tapLink(a, 'Paper for public')
  }],
  'back in the scanner of a tag closes the scanner, then the form': [['/my/pets'], async (a) => {
    await a.page.getByTestId('pet-found').click(); await a.page.getByTestId('pet-scan').click(); await a.settle()
    for (const left of [1, 0]) {
      await a.page.keyboard.press('Escape'); await a.settle()
      const open = await a.page.locator('[aria-modal="true"]').count()
      if (open !== left) throw new Error(`${open} dialogs are open, want ${left}`)
    }
  }, '/my/pets'],
  // The consent asked for the first pet belongs over the form: under it, the save looks like it did nothing.
  'back from the consent to a pet returns to its form': [['/my/pets'], async (a) => {
    await a.page.getByTestId('pet-add').click(); await a.page.getByTestId('pet-about').fill('Lara'); await a.page.getByTestId('pet-save').click()
    await a.page.getByTestId('consent-dialog').waitFor({ timeout: 5000 }); await a.settle()
    await a.page.keyboard.press('Escape'); await a.settle()
    if (await a.page.getByTestId('consent-dialog').count()) throw new Error('the consent is still open')
    await a.page.getByTestId('pet-save').click(); await a.settle()
    await a.page.getByRole('button', { name: 'I agree' }).click({ timeout: 5000 }); await a.settle()
    if (await a.page.locator('[aria-modal="true"]').count()) throw new Error('the form is still open after the save')
  }, '/my/pets'],
  // The bot's "Scan the tag" opens the form by a link; the form must close by back and not come back after it.
  'the form of a found animal opened from the bot': [['/my/pets'], async (a) => {
    await a.page.getByTestId('found-send').waitFor({ timeout: 5000 })
    await a.page.keyboard.press('Escape'); await a.settle()
    if (await a.page.locator('[aria-modal="true"]').count()) throw new Error('the form is still open')
    if (new URL(a.page.url()).search) throw new Error('the mark of the link stayed in the address')
  }, '/my/pets?found=1'],
  'back from the form without Telegram to its first step': [['/register', '/register'], async (a) => {
    const ask = () => tapButton(a, "I don't have Telegram, fill in the form here")
    await ask()
    await a.page.keyboard.press('Escape'); await a.settle()
    if (await a.page.getByRole('dialog').count()) throw new Error('the question is still open')
    await ask()
    await a.page.getByLabel("I really don't have Telegram").check()
    await tapButton(a, 'Fill in the form without Telegram')
    await a.page.getByLabel('First name').waitFor()
    await a.page.goBack(); await a.settle()
    await a.page.getByTestId('start-in-bot').waitFor({ timeout: 5000 })
    await a.page.goForward(); await a.settle()
  }, '/register'],
  // Escape reaches the browser's CloseWatcher as the phone's back button does.
  'back with the side menu open closes the menu': [['/admin', '/'], async (a) => {
    await a.site('a[part=admin]'); await a.burger()
    await a.page.keyboard.press('Escape'); await a.settle()
    if (await a.page.locator('header button.mantine-Burger-root').getAttribute('data-opened')) throw new Error('the side menu is still open')
  }],
}

let failed = 0
async function run([name, [want, walk, start]]) {
  let got
  const app = await launch(start)
  try {
    await walk(app)
    got = (await app.out()).join(' ← ')
  } catch (err) {
    got = `${app.at()}: ${err.message}`
  }
  await app.page.context().close()
  const ok = got === want.join(' ← ')
  if (!ok) failed++
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}: ${got}${ok ? '' : ` (want ${want.join(' ← ')})`}`)
}

try {
  const queue = Object.entries(checks).filter(([name]) => name.includes(process.argv[2] ?? ''))
  await Promise.all(Array.from({ length: 4 }, async () => { for (let c = queue.shift(); c; c = queue.shift()) await run(c) }))
} finally {
  await browser.close()
  proc.removeAllListeners('exit')
  proc.kill('SIGTERM')
}
if (failed) process.exitCode = 1
