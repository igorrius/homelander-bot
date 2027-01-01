import { matchPath } from 'react-router'

/** The public documentation site; its Ukrainian copies live under uk/ with the same paths. */
export const docsUrl = 'https://igorrius.github.io/homelander-bot/'

/** A place in the documentation: a page path without ".md" (as under docs/) and an optional anchor. */
export interface HelpTarget {
  page: string
  anchor?: string
}

interface HelpRule extends HelpTarget {
  /** A route pattern as in App.tsx. */
  path: string
  /** Another anchor per value of the page's ?tab= parameter. */
  tabs?: Record<string, string>
}

/**
 * Which part of the documentation explains each screen. The first matching rule
 * wins, so more specific paths come first. Every route of the panel and the
 * cabinet needs a rule; help.test.ts checks that, and that each page and anchor
 * exists in docs/ in both languages.
 */
export const helpRules: readonly HelpRule[] = [
  // Admin panel.
  { path: '/admin', page: 'guide/index', anchor: 'overview' },
  { path: '/admin/applications', page: 'guide/people', anchor: 'how-a-resident-joins' },
  { path: '/admin/users', page: 'guide/people', anchor: 'users' },
  { path: '/admin/applications/auto-approve', page: 'guide/people', anchor: 'auto-approve' },
  { path: '/admin/users/:id', page: 'guide/people', anchor: 'the-user-card' },
  { path: '/admin/guests', page: 'guide/people', anchor: 'guest-passes' },
  { path: '/admin/roles', page: 'guide/people', anchor: 'roles' },
  { path: '/admin/roles/new', page: 'guide/people', anchor: 'roles' },
  { path: '/admin/roles/:id', page: 'guide/people', anchor: 'roles' },
  { path: '/admin/houses', page: 'guide/stock', anchor: 'houses' },
  { path: '/admin/houses/:id', page: 'guide/people', anchor: 'houses-and-premises' },
  { path: '/admin/stock/list', page: 'guide/stock', anchor: 'list-and-card' },
  { path: '/admin/stock/areas', page: 'guide/stock', anchor: 'areas' },
  { path: '/admin/stock/import', page: 'guide/stock', anchor: 'import' },
  { path: '/admin/stock/reports', page: 'guide/reports', anchor: 'community' },
  { path: '/admin/stock', page: 'guide/stock', anchor: 'the-floor-grid' },
  { path: '/admin/stock/:house', page: 'guide/stock', anchor: 'the-floor-grid' },
  { path: '/admin/premises/:id', page: 'guide/stock', anchor: 'list-and-card' },
  { path: '/admin/property', page: 'guide/property', anchor: 'checking-records' },
  { path: '/admin/property/owners', page: 'guide/property', anchor: 'owners' },
  { path: '/admin/property/owners/:id', page: 'guide/property', anchor: 'owners' },
  { path: '/admin/property/report', page: 'guide/property', anchor: 'report' },
  { path: '/admin/property/export', page: 'guide/property', anchor: 'export' },
  { path: '/admin/modules/property/settings', page: 'guide/property', anchor: 'additional-fields' },
  { path: '/admin/chats', page: 'guide/chats' },
  { path: '/admin/chats/labels', page: 'guide/chats', anchor: 'labels' },
  { path: '/admin/statuses', page: 'guide/people', anchor: 'residency-statuses' },
  { path: '/admin/site', page: 'guide/site', anchor: 'your-own-site', tabs: { home: 'the-built-in-home-page', settings: 'site-settings' } },
  { path: '/admin/languages', page: 'guide/site', anchor: 'languages' },
  { path: '/admin/pages/:id', page: 'guide/site', anchor: 'your-own-site' },
  { path: '/admin/data', page: 'guide/site', anchor: 'the-data-space' },
  { path: '/admin/data/:key', page: 'guide/site', anchor: 'the-data-space' },
  { path: '/admin/proposals', page: 'mcp', anchor: 'proposals' },
  { path: '/admin/proposals/:id', page: 'mcp', anchor: 'proposals' },
  { path: '/admin/modules', page: 'guide/modules' },
  { path: '/admin/modules/installed/:code', page: 'guide/modules', anchor: 'installed' },
  { path: '/admin/modules/map', page: 'guide/modules', anchor: 'map' },
  { path: '/admin/modules/trace', page: 'guide/modules', anchor: 'trace' },
  { path: '/admin/m/:module/:page', page: 'guide/modules', anchor: 'module-pages' },
  { path: '/admin/service-accounts', page: 'guide/people', anchor: 'service-accounts' },
  { path: '/admin/modules/feed', page: 'guide/modules', anchor: 'feed' },
  { path: '/admin/modules/feed/posts/:id', page: 'guide/modules', anchor: 'feed' },
  { path: '/admin/modules/pages/settings', page: 'guide/modules', anchor: 'chat-rules' },
  { path: '/admin/modules/pages', page: 'guide/modules', anchor: 'pages' },
  { path: '/admin/modules/pages/:id', page: 'guide/modules', anchor: 'pages' },
  { path: '/admin/modules/pages/:id/versions/:vid', page: 'guide/modules', anchor: 'pages' },
  { path: '/admin/modules/penalties', page: 'guide/penalties', anchor: 'in-the-panel', tabs: { appeals: 'appeals', settings: 'settings' } },
  { path: '/admin/modules/penalties/new', page: 'guide/penalties', anchor: 'in-the-panel' },
  { path: '/admin/modules/penalties/:id', page: 'guide/penalties', anchor: 'in-the-panel' },
  { path: '/admin/modules/penalties/people/:messenger/:externalId', page: 'guide/penalties', anchor: 'in-the-panel' },
  { path: '/admin/modules/polls', page: 'guide/polls' },
  { path: '/admin/modules/polls/new', page: 'guide/polls', anchor: 'creating-a-poll' },
  { path: '/admin/modules/polls/:id', page: 'guide/polls', anchor: 'while-it-runs', tabs: { report: 'reports#poll' } },
  { path: '/admin/modules/questionnaires', page: 'guide/questionnaires' },
  { path: '/admin/modules/questionnaires/new', page: 'guide/questionnaires', anchor: 'building-a-form' },
  { path: '/admin/modules/questionnaires/:id', page: 'guide/questionnaires', anchor: 'while-it-runs', tabs: { results: 'answers', report: 'reports#questionnaire' } },
  { path: '/admin/modules/projects', page: 'guide/projects', anchor: 'in-the-admin-panel' },
  { path: '/admin/modules/vehicles', page: 'guide/vehicles', anchor: 'in-the-panel' },
  { path: '/admin/modules/pets', page: 'guide/pets', anchor: 'in-the-panel' },
  { path: '/admin/modules/doorbell', page: 'guide/doorbell', anchor: 'in-the-panel', tabs: { designs: 'designs' } },
  { path: '/admin/requests', page: 'guide/requests', anchor: 'in-the-panel', tabs: { setup: 'categories' } },
  { path: '/admin/requests/:id', page: 'guide/requests', anchor: 'parts' },
  { path: '/admin/requests/processes/:key', page: 'guide/requests', anchor: 'process-editor' },
  { path: '/admin/signatures', page: 'guide/signatures', anchor: 'new' },
  { path: '/admin/signatures/:id', page: 'guide/signatures', anchor: 'identity' },
  { path: '/admin/meetings', page: 'guide/meetings' },
  { path: '/admin/meetings/:id', page: 'guide/meetings', anchor: 'prepare' },
  { path: '/admin/documents', page: 'guide/documents', anchor: 'in-the-panel' },
  { path: '/my/documents', page: 'residents', anchor: 'documents' },
  { path: '/my/meetings', page: 'guide/meetings', anchor: 'cabinet' },
  { path: '/my/meetings/:id', page: 'guide/meetings', anchor: 'cabinet' },
  { path: '/my/meetings/:id/votes/:vote', page: 'guide/meetings', anchor: 'cabinet' },
  { path: '/admin/modules/projects/settings', page: 'guide/projects', anchor: 'in-the-admin-panel' },
  { path: '/admin/modules/projects/:id', page: 'guide/projects', anchor: 'what-a-project-holds', tabs: { report: 'reports#project' } },
  { path: '/admin/notifications', page: 'guide/chats', anchor: 'notifications' },
  { path: '/admin/privacy', page: 'guide/privacy' },
  { path: '/admin/backups', page: 'backups', anchor: 'settings', tabs: { encryption: 'encryption', storage: 's3-storage', runs: 'how-it-works' } },
  { path: '/admin/audit', page: 'guide/index', anchor: 'audit-log' },

  // Resident cabinet.
  { path: '/my', page: 'residents', anchor: 'my-home' },
  { path: '/my/feed', page: 'residents', anchor: 'news' },
  { path: '/my/feed/:id', page: 'residents', anchor: 'news' },
  { path: '/my/penalties', page: 'residents', anchor: 'penalties' },
  { path: '/my/polls', page: 'residents', anchor: 'polls' },
  { path: '/my/polls/:id', page: 'residents', anchor: 'polls' },
  { path: '/my/questionnaires', page: 'residents', anchor: 'questionnaires' },
  { path: '/my/questionnaires/:id', page: 'residents', anchor: 'questionnaires' },
  { path: '/my/projects', page: 'residents', anchor: 'projects' },
  { path: '/my/projects/:id', page: 'residents', anchor: 'projects' },
  { path: '/my/projects/:id/manage', page: 'residents', anchor: 'project-team' },
  { path: '/my/profile', page: 'residents', anchor: 'profile' },
  { path: '/my/privacy', page: 'residents', anchor: 'my-data' },
  { path: '/my/tokens', page: 'residents', anchor: 'api-tokens' },
  { path: '/my/vehicles', page: 'residents', anchor: 'vehicles' },
  { path: '/my/pets', page: 'residents', anchor: 'pets' },
  { path: '/my/doorbell', page: 'residents', anchor: 'doorbell' },
  { path: '/my/guests', page: 'residents', anchor: 'guests' },
  { path: '/my/requests', page: 'residents', anchor: 'requests' },
  { path: '/my/requests/new', page: 'residents', anchor: 'requests' },
  { path: '/my/requests/:id', page: 'residents', anchor: 'requests' },
  { path: '/my/signatures', page: 'residents', anchor: 'signatures' },
  { path: '/my/signatures/:id', page: 'guide/signatures', anchor: 'signing' },
  { path: '/my/m/:module/:page', page: 'residents', anchor: 'module-pages' },
]

/**
 * The documentation for a screen: the rule matching the path, with the tab's
 * own anchor when it has one. A tab anchor may name another page of the same
 * folder ("reports#poll"). Undefined for a path without a rule.
 */
export function helpTarget(pathname: string, search = ''): HelpTarget | undefined {
  const rule = helpRules.find((r) => matchPath(r.path, pathname))
  if (!rule) return undefined
  const tab = new URLSearchParams(search).get('tab')
  const tabAnchor = tab ? rule.tabs?.[tab] : undefined
  if (!tabAnchor) return { page: rule.page, anchor: rule.anchor }
  const [other, anchor] = tabAnchor.includes('#') ? tabAnchor.split('#') : [undefined, tabAnchor]
  const page = other ? rule.page.replace(/[^/]+$/, other) : rule.page
  return { page, anchor }
}

/** The address of a place in the documentation, in the interface's language. */
export function helpUrl(target: HelpTarget, language: string): string {
  const prefix = language.startsWith('uk') ? 'uk/' : ''
  // VitePress serves guide/index.md at guide/ and other pages without the extension.
  const page = target.page.replace(/(^|\/)index$/, '$1')
  return docsUrl + prefix + page + (target.anchor ? '#' + target.anchor : '')
}
