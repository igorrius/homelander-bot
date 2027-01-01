import { existsSync } from 'node:fs'
import { resolve } from 'node:path'
import { defineConfig, type DefaultTheme, type HeadConfig } from 'vitepress'

// The docs site is built from docs/ itself: the Markdown guides there are the pages, so a link
// from the repository (README, .env.example, release notes) and the site show the same text.
// English pages sit at the top level; Ukrainian copies of the user-facing pages under uk/.
// Developer pages (development, releasing, ADRs) are English only.

const repo = 'https://github.com/igorrius/homelander-bot'

// VitePress's own slugify (from @mdit-vue/shared), minus the "_" it puts before a leading digit:
// "1. Create the bot" becomes #1-create-the-bot as on GitHub, so links from the repository and
// between pages work in both places.
function slugify(text: string): string {
  return text
    .normalize('NFKD')
    .replace(/[\u0300-\u036F]/g, '')
    .replace(/[\u0000-\u001f]/g, '')
    .replace(/[\s~`!@#$%^&*()\-_+=[\]{}|\\;:"'“”‘’<>,.?/]+/g, '-')
    .replace(/-{2,}/g, '-')
    .replace(/^-+|-+$/g, '')
    .toLowerCase()
}
// GitHub Pages serves the site at /homelander-bot/; DOCS_BASE overrides it (e.g. "/" for a custom domain).
const base = process.env.DOCS_BASE ?? '/homelander-bot/'
// The public address of the site, for the sitemap and the canonical and hreflang links.
// DOCS_URL overrides it together with DOCS_BASE (e.g. "https://docs.example.com/").
const siteUrl = process.env.DOCS_URL ?? `https://igorrius.github.io${base}`
// Google Search Console: the content of the verification <meta> tag of the property
// https://igorrius.github.io/homelander-bot/ (a public value, not a secret). Empty: no tag.
const googleSiteVerification = 'QSt8JM1__wHTgyq3mF9K9yonbqg-neXTRlVxzSVfKq0'

// The page's address as the site serves it (cleanUrls): "guide/index.md" -> "guide/".
function pageUrl(relativePath: string): string {
  return siteUrl + relativePath.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '')
}

// An English page and its Ukrainian copy under uk/ are one page in two languages; tell search
// engines so. Pages with no copy (the developer pages) get only their canonical link.
function languageLinks(relativePath: string): HeadConfig[] {
  const links: HeadConfig[] = [['link', { rel: 'canonical', href: pageUrl(relativePath) }]]
  const en = relativePath.startsWith('uk/') ? relativePath.slice(3) : relativePath
  const uk = `uk/${en}`
  if (!existsSync(resolve(__dirname, '..', en)) || !existsSync(resolve(__dirname, '..', uk))) return links
  links.push(
    ['link', { rel: 'alternate', hreflang: 'en', href: pageUrl(en) }],
    ['link', { rel: 'alternate', hreflang: 'uk', href: pageUrl(uk) }],
    ['link', { rel: 'alternate', hreflang: 'x-default', href: pageUrl(en) }],
  )
  return links
}

// The landing page is a static page in public/, outside the Markdown pages the sitemap lists.
const staticPages = [
  { en: 'presentation/', uk: 'uk/presentation/' },
]

function sidebarEn(): DefaultTheme.SidebarItem[] {
  return [
    {
      text: 'Start here',
      items: [
        { text: 'What is Homelander', link: '/introduction' },
        { text: 'Getting started', link: '/getting-started' },
        { text: "What's new", link: '/whats-new' },
      ],
    },
    {
      text: 'For residents',
      items: [{ text: 'Cabinet and bot', link: '/residents' }],
    },
    {
      text: 'Install and run',
      items: [
        { text: 'Docker Compose', link: '/deploy-docker' },
        { text: 'Railway', link: '/deploy-railway' },
        { text: 'Without your own domain', link: '/no-domain' },
        { text: 'Configuration', link: '/configuration' },
        { text: 'Telegram bot setup', link: '/telegram-bot-setup' },
      ],
    },
    {
      text: 'Admin guide',
      items: [
        { text: 'First steps', link: '/guide/' },
        { text: 'People and registration', link: '/guide/people' },
        { text: 'Housing stock', link: '/guide/stock' },
        { text: 'Property', link: '/guide/property' },
        { text: 'Chats and labels', link: '/guide/chats' },
        { text: 'From registration to the group', link: '/guide/resident-group' },
        { text: 'Modules', link: '/guide/modules' },
        { text: 'Build a module with AI', link: '/guide/build-a-module' },
        { text: 'Module playbook', link: '/guide/module-playbook' },
        { text: 'Penalties', link: '/guide/penalties' },
        { text: 'Polls', link: '/guide/polls' },
        { text: 'Advanced polls', link: '/guide/questionnaires' },
        { text: 'Reports', link: '/guide/reports' },
        { text: 'Projects', link: '/guide/projects' },
        { text: 'Vehicles', link: '/guide/vehicles' },
        { text: 'Pets', link: '/guide/pets' },
        { text: 'Doorbell', link: '/guide/doorbell' },
        { text: 'Requests', link: '/guide/requests' },
        { text: 'Documents for signature', link: '/guide/signatures' },
        { text: 'General meetings', link: '/guide/meetings' },
        { text: 'Documents', link: '/guide/documents' },
        { text: 'Site, pages and data', link: '/guide/site' },
        { text: 'Resident cabinet', link: '/guide/cabinet' },
        { text: 'Bot commands', link: '/guide/bot-commands' },
        { text: 'Personal data', link: '/guide/privacy' },
      ],
    },
    {
      text: 'Operate',
      items: [
        { text: 'Backups and restore', link: '/backups' },
        { text: 'Upgrading', link: '/upgrading' },
        { text: 'AI agents (MCP)', link: '/mcp' },
      ],
    },
    {
      text: 'Develop',
      collapsed: true,
      items: [
        { text: 'Development', link: '/development' },
        { text: 'Cutting a release', link: '/releasing' },
        { text: 'Decisions (ADR)', link: '/adr/README' },
      ],
    },
  ]
}

function sidebarUk(): DefaultTheme.SidebarItem[] {
  return [
    {
      text: 'Почніть тут',
      items: [
        { text: 'Що таке Homelander', link: '/uk/introduction' },
        { text: 'З чого почати', link: '/uk/getting-started' },
        { text: 'Що нового', link: '/uk/whats-new' },
      ],
    },
    {
      text: 'Для мешканців',
      items: [{ text: 'Кабінет і бот', link: '/uk/residents' }],
    },
    {
      text: 'Встановлення',
      items: [
        { text: 'Docker Compose', link: '/uk/deploy-docker' },
        { text: 'Railway', link: '/uk/deploy-railway' },
        { text: 'Без власного домену', link: '/uk/no-domain' },
        { text: 'Налаштування', link: '/uk/configuration' },
        { text: 'Налаштування Telegram-бота', link: '/uk/telegram-bot-setup' },
      ],
    },
    {
      text: 'Посібник адміністратора',
      items: [
        { text: 'Перші кроки', link: '/uk/guide/' },
        { text: 'Люди та реєстрація', link: '/uk/guide/people' },
        { text: 'Житловий фонд', link: '/uk/guide/stock' },
        { text: 'Власність', link: '/uk/guide/property' },
        { text: 'Чати та мітки', link: '/uk/guide/chats' },
        { text: 'Від реєстрації до групи', link: '/uk/guide/resident-group' },
        { text: 'Модулі', link: '/uk/guide/modules' },
        { text: 'Модуль разом зі ШІ', link: '/uk/guide/build-a-module' },
        { text: 'Плейбук модулів', link: '/uk/guide/module-playbook' },
        { text: 'Покарання', link: '/uk/guide/penalties' },
        { text: 'Опитування', link: '/uk/guide/polls' },
        { text: 'Розширені опитування', link: '/uk/guide/questionnaires' },
        { text: 'Звіти', link: '/uk/guide/reports' },
        { text: 'Проєкти', link: '/uk/guide/projects' },
        { text: 'Автомобілі', link: '/uk/guide/vehicles' },
        { text: 'Домашні тварини', link: '/uk/guide/pets' },
        { text: 'Дзвінок у двері', link: '/uk/guide/doorbell' },
        { text: 'Звернення', link: '/uk/guide/requests' },
        { text: 'Документи на підпис', link: '/uk/guide/signatures' },
        { text: 'Загальні збори', link: '/uk/guide/meetings' },
        { text: 'Документи', link: '/uk/guide/documents' },
        { text: 'Сайт, сторінки й дані', link: '/uk/guide/site' },
        { text: 'Кабінет мешканця', link: '/uk/guide/cabinet' },
        { text: 'Команди бота', link: '/uk/guide/bot-commands' },
        { text: 'Персональні дані', link: '/uk/guide/privacy' },
      ],
    },
    {
      text: 'Обслуговування',
      items: [
        { text: 'Резервні копії', link: '/uk/backups' },
        { text: 'Оновлення', link: '/uk/upgrading' },
        { text: 'ШІ-агенти (MCP)', link: '/uk/mcp' },
      ],
    },
    {
      text: 'Для розробників (англ.)',
      collapsed: true,
      items: [
        { text: 'Development', link: '/development' },
        { text: 'Cutting a release', link: '/releasing' },
        { text: 'Decisions (ADR)', link: '/adr/README' },
      ],
    },
  ]
}

export default defineConfig({
  title: 'Homelander',
  description: 'A Telegram bot and website for a residential community',
  base,
  cleanUrls: true,
  lastUpdated: true,
  markdown: { anchor: { slugify } },
  // Design notes and plans are working documents, not user docs.
  srcExclude: ['superpowers/**', 'README.md'],
  // Local addresses in the guides (http://localhost:8080) are examples, not links to check.
  ignoreDeadLinks: 'localhostLinks',
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}favicon.svg` }],
    ['meta', { name: 'theme-color', content: '#228be6' }],
    ...(googleSiteVerification
      ? [['meta', { name: 'google-site-verification', content: googleSiteVerification }] as HeadConfig]
      : []),
  ],
  transformHead: ({ pageData }) => (pageData.isNotFound ? [] : languageLinks(pageData.relativePath)),
  sitemap: {
    hostname: siteUrl,
    transformItems: (items) => [
      ...items,
      ...staticPages.flatMap((page) =>
        Object.values(page).map((url) => ({
          url,
          links: Object.entries(page).map(([lang, href]) => ({ lang, url: href })),
        })),
      ),
    ],
  },
  themeConfig: {
    logo: '/favicon.svg',
    socialLinks: [{ icon: 'github', link: repo }],
    search: {
      provider: 'local',
      options: {
        locales: {
          uk: {
            translations: {
              button: { buttonText: 'Пошук', buttonAriaLabel: 'Пошук' },
              modal: {
                noResultsText: 'Нічого не знайдено',
                resetButtonTitle: 'Очистити',
                footer: { selectText: 'вибрати', navigateText: 'перейти', closeText: 'закрити' },
              },
            },
          },
        },
      },
    },
  },
  locales: {
    root: {
      label: 'English',
      lang: 'en',
      themeConfig: {
        nav: [
          { text: 'Get started', link: '/getting-started' },
          { text: 'Admin guide', link: '/guide/' },
          { text: "What's new", link: '/whats-new' },
        ],
        sidebar: sidebarEn(),
        editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
        footer: { message: 'Released under the Apache License 2.0.', copyright: 'Homelander contributors' },
      },
    },
    uk: {
      label: 'Українська',
      lang: 'uk',
      link: '/uk/',
      title: 'Homelander',
      description: 'Telegram-бот і сайт для мешканців будинку',
      themeConfig: {
        nav: [
          { text: 'З чого почати', link: '/uk/getting-started' },
          { text: 'Посібник', link: '/uk/guide/' },
          { text: 'Що нового', link: '/uk/whats-new' },
        ],
        sidebar: sidebarUk(),
        editLink: { pattern: `${repo}/edit/main/docs/:path`, text: 'Редагувати сторінку на GitHub' },
        footer: { message: 'Поширюється за ліцензією Apache 2.0.', copyright: 'Автори Homelander' },
        outline: { label: 'На цій сторінці' },
        docFooter: { prev: 'Назад', next: 'Далі' },
        lastUpdated: { text: 'Оновлено' },
        returnToTopLabel: 'Нагору',
        sidebarMenuLabel: 'Меню',
        darkModeSwitchLabel: 'Тема',
        langMenuLabel: 'Мова',
        notFound: { title: 'Сторінку не знайдено', quote: '', linkText: 'На головну' },
      },
    },
  },
})
