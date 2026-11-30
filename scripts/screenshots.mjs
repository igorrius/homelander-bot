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

// who: guest, admin or resident. full: the whole page, not just the first screen.
const shots = [
  { name: 'home', path: '/', who: 'guest', size: desktop },
  { name: 'admin-overview', path: '/admin', who: 'admin', size: desktop },
  { name: 'admin-users', path: '/admin/users', who: 'admin', size: desktop },
  { name: 'admin-chats', path: '/admin/chats', who: 'admin', size: desktop },
  { name: 'admin-feed', path: '/admin/modules/feed', who: 'admin', size: desktop },
  { name: 'admin-penalties', path: '/admin/modules/penalties', who: 'admin', size: desktop },
  { name: 'admin-poll', path: '/admin/modules/polls/2', who: 'admin', size: desktop },
  { name: 'admin-site', path: '/admin/site?tab=home', who: 'admin', size: desktop },
  { name: 'rules', path: '/p/rules', who: 'guest', size: desktop },
  { name: 'cabinet-home', path: '/my', who: 'resident', size: phone },
  { name: 'cabinet-penalties', path: '/my/penalties', who: 'resident', size: phone },
  { name: 'cabinet-poll', path: '/my/polls/2', who: 'resident', size: phone },
  { name: 'register', path: '/register', who: 'guest', size: phone },
]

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
    await page.goto(demo.url + shot.path, { waitUntil: 'networkidle' })
    await page.waitForTimeout(400)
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
