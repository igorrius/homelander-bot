import type { AdminModule, AdminPost, AdminUser, CabinetModule, CabinetPost, Chat, DataItem, DataRow, House, Label, Me, MyHome, PermissionDef, Premise, PremiseHit, RegisterOptions, ResidencyStatus, Role, Site, UserCard } from '../api/types'
import type { MockRequest } from './api'
import type { Penalty } from '../api/penalties'
import type { AdminPoll, CabinetPoll } from '../api/polls'

// Synthetic data only: no real names, phones or addresses.
export const site: Site = {
  communityName: { uk: 'Тестова громада', en: 'Test Community' },
  welcomeText: { uk: 'Привіт' },
  defaultLocale: 'uk',
  languages: ['uk', 'en'],
  botUrl: 'https://t.me/test_bot',
  registerUrl: 'http://localhost/register',
  publicUrlLocal: false,
  pageUrl: null,
  pages: [],
  homeItems: [],
  iconUrl: '',
  build: { version: 'a1b2c3d', commit: 'a1b2c3d4e5f60718293a4b5c6d7e8f9012345678', url: 'https://github.com/igorrius/homelander-bot/commit/a1b2c3d4e5f60718293a4b5c6d7e8f9012345678', repoUrl: 'https://github.com/igorrius/homelander-bot' },
}

export const statuses: ResidencyStatus[] = [
  { id: 1, code: 'owner', names: { uk: 'Власник', en: 'Owner' }, sortOrder: 1, archived: false },
  { id: 2, code: 'tenant', names: { uk: 'Орендар', en: 'Tenant' }, sortOrder: 2, archived: false },
]

export const houses: House[] = [
  { id: 1, name: 'House A', kind: 'residential', address: '', latitude: null, longitude: null, sortOrder: 0, archived: false, premises: 40 },
  { id: 2, name: 'House B', kind: 'residential', address: '', latitude: null, longitude: null, sortOrder: 1, archived: false, premises: 40 },
]

export const registerOptions: RegisterOptions = {
  houses: houses.map(({ id, name, kind, floors }) => ({ id, name, kind, floors })),
  statuses,
}

export const resident: Me = {
  id: 5,
  phone: '+380500000002',
  firstName: 'Olena',
  lastName: 'Test',
  locale: 'uk',
  resident: true,
  roles: [],
  permissions: [],
  residencies: [{ id: 11, premiseId: 112, number: '12', type: 'apartment', floor: 3, houseId: 1, houseName: 'House A', statusId: 1, statusNames: statuses[0].names }],
}

/** The Administrator role as /me and cards name it. */
export const adminRole = { id: 1, key: 'admin', name: 'Administrator' }

export const admin: Me = { ...resident, id: 1, phone: '+380500000001', firstName: 'Adam', lastName: 'Admin', resident: false, roles: [adminRole],
  permissions: ['*'], residencies: [] }

export function adminUser(over: Partial<AdminUser> = {}): AdminUser {
  const { permissions: _, ...user } = resident
  return { ...user, status: 'active', source: 'application', hasTelegram: true, createdAt: '2026-11-20T10:00:00Z', ...over }
}

export function userCard(over: Partial<AdminUser> = {}): UserCard {
  return {
    user: adminUser(over),
    channels: [{ id: 9, type: 'telegram', externalId: '2000009', username: 'olena_test', linkedAt: '2026-11-21T10:00:00Z' }],
    residencies: resident.residencies,
    labelIds: [],
    audit: [{ id: 1, at: '2026-11-21T09:00:00Z', action: 'user.approved', target: 'user:5', targetName: 'Olena Test', targetNames: null, targetPath: '/admin/users/5', actorUserId: 1, actorName: 'Adam Admin', details: null, ip: '127.0.0.1' }],
  }
}

/** Routes every page needs: site, register options and a guest /me. */
/** Premises the registration search finds (synthetic). */
export const premiseHits: PremiseHit[] = [
  { id: 112, houseId: 1, houseName: 'House A', number: '12', type: 'apartment' },
  { id: 120, houseId: 1, houseName: 'House A', number: '120', type: 'apartment' },
  { id: 212, houseId: 2, houseName: 'House B', number: '12', type: 'apartment' },
  { id: 301, houseId: null, houseName: '', number: 'П-1', type: 'parking' },
]

/** GET /register/premises: the hits whose number starts with q. */
export const premiseSearch = (req: MockRequest) => {
  const q = (req.query.get('q') ?? '').toLowerCase()
  return { body: { items: q ? premiseHits.filter((p) => p.number.toLowerCase().startsWith(q)) : [] } }
}

/** A premise as admins see it (residents 0, migrated) from a search hit. */
export function premiseOf(h: PremiseHit, over: Partial<Premise> = {}): Premise {
  return { ...h, floor: null, entranceId: null, entranceNumber: null, entranceName: '', notes: '', areaTotal: null, areaLiving: null, rooms: null, origin: 'migrated', ruleId: null, residents: 0, createdAt: '2026-12-01T10:00:00Z', updatedAt: '2026-12-01T10:00:00Z', ...over }
}

/** GET /admin/premises with q: a page of the matching premises. */
export const adminPremiseSearch = (req: MockRequest) => {
  const items = premiseSearch(req).body.items.map((h) => premiseOf(h))
  return { body: { items, total: items.length } }
}

/** Routes every page needs: site, register options and a guest /me. */
export const publicRoutes = {
  'GET /site': { body: site },
  'GET /register/options': { body: registerOptions },
  'GET /register/premises': premiseSearch,
  // Rules that ask no consent for membership: the form keeps its plain checkbox.
  'GET /privacy/registration': { body: { needed: false, policyUrl: '/p/privacy' } },
  'GET /me': { status: 401, body: { error: { code: 'unauthorized' } } },
}

/** The resident's "My home" in the cabinet. */
export const myHome: MyHome = {
  telegramLinked: true,
  homes: [{ id: 11, premiseId: 21, houseName: 'House A', address: '1 Test Street', floors: 9, number: '12', type: 'apartment', floor: 3, areaTotal: 6230, areaLiving: 3410, rooms: 2, statusNames: statuses[0].names }],
}

/** The feed as GET /modules lists it when it is on. */
export const feedCabinetModule: CabinetModule = {
  code: 'feed',
  nav: [{ key: 'feed', path: '/my/feed', labelKey: 'cabinet.nav.feed', icon: 'news' }],
}

/** The feed module in the admin "Modules" section. */
export function feedModule(over: Partial<AdminModule> = {}): AdminModule {
  return {
    code: 'feed', nameKey: 'modules.feed.name', descriptionKey: 'modules.feed.description', enabled: true, defaultEnabled: true,
    updatedAt: null, updatedBy: null, ...over,
  }
}

/** The penalties module in the admin "Modules" section (off by default). */
export function penaltiesModule(over: Partial<AdminModule> = {}): AdminModule {
  return {
    code: 'penalties', nameKey: 'modules.penalties.name', descriptionKey: 'modules.penalties.description', enabled: false,
    defaultEnabled: false, updatedAt: null, updatedBy: null, ...over,
  }
}

/** The join requests module (Guard Mode's form for newcomers) in the admin "Modules" section (off by default). */
export function joinGuardModule(over: Partial<AdminModule> = {}): AdminModule {
  return {
    code: 'joinguard', nameKey: 'modules.joinguard.name', descriptionKey: 'modules.joinguard.description', enabled: false,
    defaultEnabled: false, updatedAt: null, updatedBy: null, ...over,
  }
}

/** The simple pages module in the admin "Modules" section (on by default). */
export function pagesModule(over: Partial<AdminModule> = {}): AdminModule {
  return {
    code: 'pages', nameKey: 'modules.pages.name', descriptionKey: 'modules.pages.description', enabled: true, defaultEnabled: true,
    updatedAt: null, updatedBy: null, ...over,
  }
}

/** Routes for a resident session in the cabinet (no module turned on). */
export const residentRoutes = {
  ...publicRoutes,
  'GET /me': { body: resident },
  'GET /me/home': { body: myHome },
  'GET /modules': { body: [] },
  // Advanced polls are listed with the simple ones in the polls section.
  'GET /questionnaires': { body: { items: [] } },
}

/** The community's roles (GET /admin/roles): the Administrator and one made by an admin. */
export const roles: Role[] = [
  { ...adminRole, description: 'Everything', system: true, automatic: false, permissions: ['*'], holders: 1, labelId: null },
  { id: 2, key: 'editor', name: 'Editor', description: 'News', system: false, automatic: false, permissions: ['feed.publish'], holders: 0, labelId: null },
]

/** Residents (GET /admin/roles): the automatic system role every resident holds; holders counts the residents. */
export const residentsRole: Role = {
  id: 9, key: 'resident', name: 'Residents', description: '', system: true, automatic: true, permissions: [], holders: 42, labelId: null,
}

/** The permission catalog (GET /admin/permissions) as the server sends it, in catalog order. */
export const permissionCatalog: PermissionDef[] = [
  { key: 'people.view', group: 'people', risk: false, implies: [] },
  { key: 'people.contacts', group: 'people', risk: true, implies: [] },
  { key: 'people.manage', group: 'people', risk: false, implies: ['people.view'] },
  { key: 'applications.review', group: 'people', risk: false, implies: ['people.view'] },
  { key: 'property.manage', group: 'people', risk: false, implies: ['people.view'] },
  { key: 'people.erase', group: 'people', risk: true, implies: [] },
  { key: 'roles.assign', group: 'people', risk: true, implies: ['people.view'] },
  { key: 'feed.publish', group: 'communication', risk: false, implies: [] },
  { key: 'polls.manage', group: 'communication', risk: false, implies: ['polls.results.view'] },
  { key: 'polls.results.view', group: 'communication', risk: false, implies: [] },
  { key: 'questionnaires.manage', group: 'communication', risk: false, implies: [] },
  { key: 'chats.manage', group: 'communication', risk: false, implies: [] },
  { key: 'pages.manage', group: 'communication', risk: false, implies: [] },
  { key: 'invite.send', group: 'communication', risk: false, implies: [] },
  { key: 'penalties.manage', group: 'work', risk: false, implies: [] },
  { key: 'projects.manage', group: 'work', risk: false, implies: ['people.view'] },
  { key: 'vehicles.manage', group: 'work', risk: false, implies: [] },
  { key: 'pets.manage', group: 'work', risk: false, implies: [] },
  { key: 'reports.view', group: 'work', risk: false, implies: [] },
  { key: 'signs.manage', group: 'work', risk: false, implies: [] },
  { key: 'roles.manage', group: 'system', risk: true, implies: [] },
  { key: 'stock.manage', group: 'system', risk: false, implies: [] },
  { key: 'labels.manage', group: 'system', risk: false, implies: [] },
  { key: 'site.manage', group: 'system', risk: false, implies: [] },
  { key: 'modules.manage', group: 'system', risk: true, implies: [] },
  { key: 'data.manage', group: 'system', risk: false, implies: [] },
  { key: 'notifications.manage', group: 'system', risk: false, implies: [] },
  { key: 'privacy.manage', group: 'system', risk: true, implies: ['people.contacts'] },
  { key: 'backups.manage', group: 'system', risk: false, implies: [] },
  { key: 'audit.view', group: 'system', risk: false, implies: [] },
  { key: 'integrations.manage', group: 'system', risk: true, implies: [] },
]

/** A gate module's permissions as the catalog lists them after the core keys: one plain, one risk-flagged. */
export const gatePermissions: PermissionDef[] = [
  { key: 'module:gate.open', group: 'module', risk: false, implies: [], module: 'gate', moduleName: { en: 'Gate' },
    name: { en: 'Open the barrier', uk: 'Відкривати шлагбаум' }, description: { en: 'Open the barrier from the bot.' } },
  { key: 'module:gate.cameras.view', group: 'module', risk: true, implies: [], module: 'gate', moduleName: { en: 'Gate' },
    name: { en: 'See the cameras' } },
]

/** Routes for an admin session with an empty queue; the feed module is on. */
export const adminRoutes = {
  ...publicRoutes,
  'GET /me': { body: admin },
  'GET /admin/roles': { body: roles },
  'GET /admin/permissions': { body: permissionCatalog },
  'GET /admin/summary': { body: { pendingApplications: 0, awaitingActivation: 0, activeUsers: 1, disabledUsers: 0, rejectedUsers: 0 } },
  'GET /admin/community': { body: { coverage: { apartments: true, premises: 0, covered: 0 }, ownership: null } },
  'GET /admin/community/life': { body: { registration: null, chats: null, vehicles: null, requests: null } },
  'GET /admin/users': { body: { items: [], total: 0 } },
  'GET /admin/houses': { body: houses },
  'GET /admin/statuses': { body: statuses },
  'GET /admin/modules': { body: [feedModule()] },
  'GET /admin/entrances': { body: [] },
  // Advanced polls are listed with the simple ones in the polls section.
  'GET /admin/questionnaires': { body: { items: [], total: 0 } },
}

/** A feed post as admins see it: a draft by default. */
export function adminPost(over: Partial<AdminPost> = {}): AdminPost {
  return {
    id: 1, body: 'Water is off on Friday', imageAssetId: null, imageUrl: null, state: 'draft', publishedAt: null, labelIds: [],
    createdAt: '2026-11-27T10:00:00Z', updatedAt: '2026-11-27T10:00:00Z', createdBy: { id: 1, name: 'Adam Admin' }, updatedBy: null,
    delivery: { pending: 0, sent: 0, failed: 0 }, deliveryExpired: false, important: false, relevantUntil: null, pinned: false, unpinnedAt: null, ...over,
  }
}

/** A published post in the cabinet. */
export function cabinetPost(over: Partial<CabinetPost> = {}): CabinetPost {
  return { id: 1, body: 'Water is off on Friday', imageUrl: null, publishedAt: '2026-11-27T10:00:00Z', authorName: 'Adam', important: false, pinned: false, relevantUntil: null, ...over }
}

/** A chat the bot is in that nobody accepted yet. */
export function chat(over: Partial<Chat> = {}): Chat {
  return {
    id: 1, messenger: 'telegram', kind: 'group', title: 'log', isForum: false, state: 'new', botStatus: 'member', canSend: true, canRestrict: false, canDelete: false, muted: false, joinForm: false,
    addedBy: { externalId: '', userId: null }, leaveAt: null, leftAt: null, firstSeenAt: '2026-11-27T10:00:00Z',
    lastSeenAt: '2026-11-27T10:00:00Z', labelIds: [], topics: [], ...over,
  }
}

export const yard: Chat = chat({
  id: 2, kind: 'supergroup', title: 'Our yard', isForum: true, state: 'accepted', botStatus: 'administrator', labelIds: [1],
  topics: [
    { id: 21, externalId: '5', title: 'Announcements', titleSetByAdmin: false, gone: false, lastSeenAt: '2026-11-27T10:00:00Z', labelIds: [2] },
    { id: 22, externalId: '42', title: '', titleSetByAdmin: false, gone: false, lastSeenAt: '2026-11-27T10:00:00Z', labelIds: [] },
  ],
})

export const labels: Label[] = [
  { id: 1, name: 'residents', description: '', targets: [{ type: 'chat', id: 2 }], users: [], usedByNotices: [] },
  { id: 2, name: 'journal', description: 'admins', targets: [{ type: 'chat_topic', id: 21 }], users: [], usedByNotices: ['applications'] },
]

export const dataItems: DataItem[] = [
  { key: 'contacts', kind: 'table', description: 'Important phones', visibility: 'public', rowCount: 2,
    columns: [{ name: 'name', label: 'Name', type: 'text' }, { name: 'phone', label: 'Phone', type: 'phone' }],
    updatedAt: '2026-11-27T10:00:00Z', updatedBy: { id: 1, name: 'Admin A' } },
  { key: 'house.address', kind: 'value', description: '', visibility: 'admins', valueType: 'text', value: 'Main st 1', rowCount: 0,
    updatedAt: '2026-11-27T10:00:00Z', updatedBy: null },
]

export const contactRows: DataRow[] = [
  { id: 7, position: 0, cells: { name: 'Office', phone: '+380 44 000 00 00' } },
  { id: 8, position: 1, cells: { name: 'Guard' } },
]

/** A penalty as the admin list shows it: an active 24-hour mute in "Our yard". */
export function penalty(over: Partial<Penalty> = {}): Penalty {
  return {
    id: 7, kind: 'mute', state: 'active',
    person: { messenger: 'telegram', externalId: '2000001', name: 'Test Person', username: 'tester', userId: null },
    chats: [{ id: 70, chatId: 2, title: 'Our yard', state: 'active', endsAt: '2026-11-28T12:00:00Z', liftedAt: null, liftedBy: null, liftReason: '' }],
    startsAt: '2026-11-27T12:00:00Z', endsAt: '2026-11-28T12:00:00Z', note: 'rude', issuedBy: { id: 1, name: 'Adam Admin' },
    issuedVia: 'telegram', createdAt: '2026-11-27T12:00:00Z', rule: null, confirmBy: null, annulledAt: null, ...over,
  }
}

/** The polls module in the admin "Modules" section (on by default). */
export function pollsModule(over: Partial<AdminModule> = {}): AdminModule {
  return {
    code: 'polls', nameKey: 'modules.polls.name', descriptionKey: 'modules.polls.description', enabled: true, defaultEnabled: true,
    updatedAt: null, updatedBy: null, ...over,
  }
}

export const pollsCabinetModule: CabinetModule = {
  code: 'polls',
  nav: [{ key: 'polls', path: '/my/polls', labelKey: 'cabinet.nav.polls', icon: 'poll' }],
}

/** A poll as admins see it: an open standard For/Against poll by default. */
export function adminPoll(over: Partial<AdminPoll> = {}): AdminPoll {
  return {
    id: 7, question: 'Cameras in the yard?', description: '', standard: true,
    options: [{ index: 0, text: 'За' }, { index: 1, text: 'Проти' }], multiple: false, maxChoices: 0,
    houseIds: [], statusIds: [1], labelIds: [1], premiseTypes: ['apartment', 'nonresidential'], count: 'apartment', endsAt: '2026-12-05T18:00:00Z',
    liveResults: false, openVote: false, showOnSite: true, ruleOption: null, rulePercent: 0, ruleBase: 'eligible',
    state: 'open', publishedAt: '2026-11-30T10:00:00Z', closedAt: null, cancelReason: '',
    result: { counts: [3, 1], cast: 4, eligible: 10, passed: null }, houses: [{ houseId: 1, name: '1', voted: 4, eligible: 10 }],
    createdAt: '2026-11-30T09:00:00Z', updatedAt: '2026-11-30T10:00:00Z', createdBy: { id: 1, name: 'Adam Admin' }, updatedBy: null,
    delivery: { pending: 0, sent: 11, failed: 0 }, deliveries: [], ...over,
  }
}

/** A poll as the cabinet shows it: open, the resident's flat has not voted. */
export function cabinetPoll(over: Partial<CabinetPoll> = {}): CabinetPoll {
  return {
    id: 7, question: 'Cameras in the yard?', description: 'Two cameras at the gate', options: [{ index: 0, text: 'За' }, { index: 1, text: 'Проти' }],
    multiple: false, maxChoices: 0, count: 'apartment', statuses: ['Власник'], houses: [], endsAt: '2026-12-05T18:00:00Z', state: 'open',
    closedAt: null, cancelReason: '', liveResults: false, openVote: false, voted: 4, eligible: 10, results: null,
    ruleOption: null, rulePercent: 0, ruleBase: 'eligible', myTurn: true,
    mine: [{ unit: 'p3', houseName: '1', number: '3', type: 'apartment', options: null, version: 0, castByName: '', castByMe: false, castAt: null }], ...over,
  }
}
