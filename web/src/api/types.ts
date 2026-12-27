// Shapes of the JSON API (internal/httpapi), field names as the server sends them.
import type { MobileMenu } from '../cabinet/bottomBar'
import type { Locale } from '../i18n'
import type { ModulePermission, Permission } from '../lib/permissions'

export type { Locale }
export type LocalizedText = Partial<Record<Locale, string>>
export type UserStatus = 'pending_approval' | 'awaiting_activation' | 'active' | 'rejected' | 'disabled'
export const userStatuses: UserStatus[] = ['pending_approval', 'awaiting_activation', 'active', 'rejected', 'disabled']

export type PremiseType = 'apartment' | 'nonresidential' | 'technical' | 'parking' | 'storage'
export const premiseTypes: PremiseType[] = ['apartment', 'nonresidential', 'technical', 'parking', 'storage']
/** The types a person can register in (not technical rooms). */
export const registrationTypes: PremiseType[] = ['apartment', 'nonresidential', 'parking', 'storage']
export type PremiseOrigin = 'rule' | 'manual' | 'migrated'
export type HouseKind = 'residential' | 'other'

export interface Residency {
  id: number
  premiseId: number
  number: string
  type: PremiseType
  floor: number | null
  /** null: a premise of the whole community. */
  houseId: number | null
  houseName: string
  /** The premise's entrance (null or absent: none); entranceName '' shows "entrance N". */
  entranceNumber?: number | null
  entranceName?: string
  statusId: number
  statusNames: LocalizedText
  /** The owner status a checked power of attorney adds on top of statusNames (null or absent: none). */
  proxyStatusNames?: LocalizedText | null
}

/** A role as a person's card and /me name it. */
export interface RoleRef {
  id: number
  /** "admin" for the Administrator, the one system role. */
  key: string
  name: string
  /** When the person stops holding the role by itself; absent: never. */
  until?: string
}

/** A role of the community (GET /admin/roles). */
export interface Role extends RoleRef {
  description: string
  /** A built-in role: the Administrator (never edited or deleted) or Residents (only its permissions change). */
  system: boolean
  /**
   * Residents: every resident holds it automatically, from their premises. Nobody gives or takes it, it holds only
   * modules' ordinary permissions, holders counts the residents and the holders list is empty.
   */
  automatic: boolean
  /** The permissions the role grants (without what they imply); ["*"] for the Administrator. */
  permissions: string[]
  /** How many active people hold it (for Residents: how many residents there are). */
  holders: number
  /** The label the system keeps for the role's holders (null until it is made). */
  labelId: number | null
}

/**
 * One catalog permission (GET /admin/permissions), in catalog order: the core keys, named by panel texts
 * (admin.perm.<key>), then every installed module's own (group "module"), named by the module's manifest.
 */
export interface PermissionDef {
  key: Permission | ModulePermission
  group: 'people' | 'communication' | 'work' | 'system' | 'module'
  /** Risk-flagged: shown apart with a warning, and adding it to a role alerts the administrators. */
  risk: boolean
  /** The permissions it gives with it. */
  implies: (Permission | ModulePermission)[]
  /** A module's permission: the module's code and name, the permission's name and description, by language. */
  module?: string
  moduleName?: Record<string, string>
  name?: Record<string, string>
  description?: Record<string, string>
}

/** A person who holds a role (GET /admin/roles/{id}/holders), named as the viewer may see them. */
export interface RoleHolder {
  id: number
  name: string
  status: UserStatus
}

/** A person as the API shows them. */
export interface User {
  id: number
  /** Masked by the server for a viewer without people.contacts: shown as it comes, never sent back. */
  phone: string
  firstName: string
  lastName: string
  locale: string
  /** Active with at least one residency (computed by the server, never stored). */
  resident: boolean
  /** The roles the person holds. */
  roles: RoleRef[]
  residencies: Residency[]
}

/** The signed-in person: what they may do comes with them. */
export interface Me extends User {
  /** Effective permission keys, "staff" included when they hold any role; ["*"] for an Administrator. */
  permissions: string[]
}

/** One premise of the signed-in user, with its house: the cabinet's "My home". */
export interface Home {
  id: number
  premiseId: number
  /** '' for a premise of the whole community. */
  houseName: string
  address: string
  floors: number | null
  number: string
  type: PremiseType
  floor: number | null
  /** The premise's entrance (null or absent: none); entranceName '' shows "entrance N". */
  entranceNumber?: number | null
  entranceName?: string
  /** Hundredths of m² (4550 = 45,5 m²); null when not known. */
  areaTotal: number | null
  areaLiving: number | null
  rooms: number | null
  statusNames: LocalizedText
  /** The owner status a checked power of attorney adds on top of statusNames (null or absent: none). */
  proxyStatusNames?: LocalizedText | null
}

export interface MyHome {
  homes: Home[]
  telegramLinked: boolean
}

export interface AdminUser extends User {
  status: UserStatus
  source: 'application' | 'admin' | 'bootstrap'
  hasTelegram: boolean
  /** Stored MCP flag; effective only together with Admin on an active user. */
  isMcp?: boolean
  createdAt: string
  approvedAt?: string
  activatedAt?: string
  /** When the person asked to have their data erased and the admins have yet to decide. */
  eraseRequestedAt?: string
  /** When their data was erased: the account is an empty shell kept for the history. */
  erasedAt?: string
  /** When an admin marked the person as moved out; on a pending application it means they are coming back. */
  movedOutAt?: string
  /** The person's last temporary role ended and left them with nothing; their data is erased at eraseDueAt. */
  accessEndedAt?: string
  eraseDueAt?: string
  /** This duplicate account was merged into that one (#497): closed for good, kept for the history. */
  mergedInto?: number
  mergedAt?: string
  /** The last application was rejected; on a pending application, the person was turned down before. */
  rejectedAt?: string
  /** What the person wrote in the form's "additional information". */
  applicationNote?: string
  /** What the resident list says of a pending application: approved once the phone is proved in the bot, or the list has other premises. */
  listHint?: 'auto' | 'differs'
}

/** framed: our header, then the page; full: the page takes the whole window and carries <homelander-account>. */
export type PageLayout = 'framed' | 'full'

/** The colours a site's homelander.json gives the loading screen in front of its pages ("#rrggbb"). */
export interface PageLoading {
  background?: string
  color?: string
}

export interface Site {
  communityName: LocalizedText
  welcomeText: LocalizedText
  defaultLocale: Locale
  /** The languages the community uses; the default is one of them. */
  languages: Locale[]
  /** Every language the server speaks, language packs too (admin settings only). */
  availableLanguages?: Locale[]
  /** Each language's own name ("polski"), by code. */
  languageNames?: Record<string, string>
  botUrl: string
  registerUrl: string
  /** PUBLIC_URL opens only on the server's own computer (localhost), not on residents' phones. */
  publicUrlLocal: boolean
  /** The published home page, framed under our header; null shows the built-in page. */
  pageUrl: string | null
  /** Site paths of the published pages ("/", "/contacts"); [] when nothing is published. */
  pages: string[]
  /** The published pages' own <title> by site path; a page without one is left out. */
  pageTitles?: Record<string, string>
  /** How the published pages are shown: under our header (framed) or in the whole window (full). */
  pageLayout?: PageLayout
  /** The loading screen's colours from the site's homelander.json; null: our own. */
  pageLoading?: PageLoading | null
  /** Public data items shown as cards on the built-in page, in order. */
  homeItems: HomeItem[]
  /** The community's own icon (192×192 PNG); "" while the default icon is used. */
  iconUrl: string
  /** The residents' bottom bar on phones: the middle item and the order of the rest. */
  mobileMenu?: MobileMenu
  /** The build the server runs. */
  build: BuildInfo
}

export interface BuildInfo {
  /** What people see: the tag, else the short commit, else "dev". */
  version: string
  /** Full commit SHA, or "" when unknown. */
  commit: string
  /** That build on GitHub (a tag's tree or a commit); "" for a dev build. */
  url: string
  /** The repository the build comes from. */
  repoUrl: string
}

export interface HomeItem {
  key: string
  /** Card title; empty falls back to the prettified key. */
  title: LocalizedText
}

export interface HouseOption {
  id: number
  name: string
  kind: HouseKind
  /** For the built-in page's quarter: the highest floor of its premises; null or absent draws a default height. */
  floors?: number | null
}

export interface ResidencyStatus {
  id: number
  code: string
  names: LocalizedText
  sortOrder: number
  archived: boolean
  /** The system keeps a label named after the status on everyone with a residency of it. */
  autoLabel?: boolean
}

export interface RegisterOptions {
  houses: HouseOption[]
  statuses: ResidencyStatus[]
}

export interface House extends HouseOption {
  address: string
  latitude: number | null
  longitude: number | null
  sortOrder: number
  archived: boolean
  /** How many premises the house has (lists only). */
  premises?: number
}

export interface HouseStats {
  people: number
  byResidencyStatus: Record<string, number>
  byUserStatus: Record<string, number>
  byType: Partial<Record<PremiseType, { total: number; withResidents: number }>>
  /** Per entrance, by number; empty for a house without entrances. */
  byEntrance?: { id: number; number: number; name: string; premises: number; apartments: { total: number; withResidents: number } }[]
}

/** An optional part of a house: premises may belong to one. */
export interface Entrance {
  id: number
  houseId: number
  /** In a list of every house's entrances. */
  houseName?: string
  number: number
  /** '' shows "Entrance N". */
  name: string
  /** How many premises are in it. */
  premises: number
}

export interface Premise {
  id: number
  /** null: a premise of the whole community. */
  houseId: number | null
  houseName: string
  floor: number | null
  /** null: no entrance. */
  entranceId: number | null
  entranceNumber: number | null
  /** '' shows "Entrance N". */
  entranceName: string
  number: string
  type: PremiseType
  notes: string
  /** Hundredths of m² (4550 = 45,5 m²); null when not known. */
  areaTotal: number | null
  areaLiving: number | null
  rooms: number | null
  origin: PremiseOrigin
  ruleId: number | null
  /** People registered in it (admins only). */
  residents: number
  createdAt: string
  updatedAt: string
}

export interface PremiseRule {
  /** 0 for a rule not saved yet. */
  id: number
  floorFrom: number
  floorTo: number
  perFloor: number
  type: PremiseType
  prefix: string
  start: number
  /** The entrances the rule numbers through, one after another; null: none. */
  entranceFrom: number | null
  entranceTo: number | null
  /** "entrance · floor · count premises" (entrance null for a rule without entrances). */
  exceptions: RuleException[]
}

export interface RuleException {
  entrance: number | null
  floor: number
  count: number
}

/** A premise the registration search found: never who lives there. */
export interface PremiseHit {
  id: number
  houseId: number | null
  houseName: string
  /** The premise's entrance (null or absent: none); entranceName '' shows "entrance N". */
  entranceNumber?: number | null
  entranceName?: string
  number: string
  type: PremiseType
}

export interface Channel {
  id: number
  type: string
  /** The messenger's user id (admins only). */
  externalId: string
  username: string
  linkedAt: string
}

export interface AuditEntry {
  id: number
  at: string
  action: string
  target: string
  /** The target's name when it has a single one (a person, a house, a role), else "". */
  targetName: string
  /** The target's names by language, when it is named per language (a status, a field). */
  targetNames: LocalizedText | null
  /** The target's page in the panel; "" when it has none or no longer exists. */
  targetPath?: string
  /** The object was deleted: targetNames is the name it had, if the log kept one. */
  targetGone?: boolean
  actorUserId: number | null
  actorName: string
  /** The module that acted by itself (its service account); absent or '' for people. */
  actorService?: string
  /** That module's own name, for a module an agent built. */
  actorServiceNames?: Record<string, string>
  details: Record<string, unknown> | null
  ip: string
}

/** An AI agent connected through MCP on behalf of a user. */
export interface McpGrant {
  id: number
  clientName: string
  createdAt: string
  lastUsedAt: string | null
  /** What the agent may do: read, data, pages. */
  scopes: string[]
}

export interface UserCard {
  user: AdminUser
  channels: Channel[]
  residencies: Residency[]
  audit: AuditEntry[]
  mcpGrants?: McpGrant[]
  labelIds: number[]
}

export interface Page<T> {
  items: T[]
  total: number
}

/** Counters for the admin menu and overview. */
export interface Summary {
  pendingApplications: number
  awaitingActivation: number
  activeUsers: number
  disabledUsers: number
  rejectedUsers: number
  /** Chats the bot is in that no admin has accepted yet. */
  newChats?: number
  /** A newer release than the running one; null when there is none or this build never checks. */
  update?: { version: string; url: string } | null
  /** Ownership records and powers of attorney waiting for a check (0 while the property module is off). */
  pendingProperty?: number
  /** Changes AI agents proposed that wait for an admin. */
  pendingProposals?: number
  /** Site versions AI agents wrote that wait for an admin to publish or delete them. */
  agentSiteDrafts?: number
  /** Simple page drafts AI agents wrote that wait for an admin (0 while the pages module is off). */
  agentPageDrafts?: number
  /** Appeals against penalties that wait for a decision (0 while the penalties module is off). */
  openAppeals?: number
  /** Project contributions this admin may confirm (0 while the projects module is off). */
  pendingContributions?: number
  /** Requests waiting for the viewer: new ones for a dispatcher, their own open ones for a worker. */
  waitingRequests?: number
  /** Signatures whose certificate waits for the viewer to confirm it is the signer's (0 while the signatures module is off). */
  signaturesToConfirm?: number
  /** The personal data rules in force name no controller yet. */
  privacyNoController?: boolean
  /** Installed modules paused after failing too many runs in a row. */
  pausedModules?: number
}

/** The admin Overview's community indicators: the headline counts of the coverage and register reports. */
export interface AdminCommunity {
  /** Apartments (or every premise, in a community without apartments) with at least one registered resident. */
  coverage: { apartments: boolean; premises: number; covered: number }
  /** Premises by ownership state today; null while Property is off. */
  ownership: { premises: number; verified: number; pending: number; none: number } | null
}

export type ChatState = 'new' | 'accepted' | 'left'
export type BotStatus = 'member' | 'administrator' | 'restricted' | 'unknown'
export type LabelTargetType = 'chat' | 'chat_topic' | 'user'

/** A forum topic; the General topic is the chat itself. */
export interface Topic {
  id: number
  externalId: string
  /** '' when the bot has not seen its name yet. */
  title: string
  titleSetByAdmin: boolean
  gone: boolean
  lastSeenAt: string
  labelIds: number[]
}

/** A group, forum or channel the bot is or was in. */
/** How far the person behind a group join request got (#391). */
export type JoinStage = 'no_form' | 'form_shown' | 'form_opened' | 'phone_shared' | 'registered'

/** A pending request to join one of the community's groups. */
export interface JoinRequest {
  id: number
  chatId: number
  chatTitle: string
  name: string
  username: string
  requestedAt: string
  formShownAt: string | null
  formOpenedAt: string | null
  stage: JoinStage
  user: { id: number; firstName: string; lastName: string; status: string } | null
}

export interface Chat {
  id: number
  messenger: string
  kind: 'group' | 'supergroup' | 'channel'
  title: string
  isForum: boolean
  state: ChatState
  botStatus: BotStatus
  canSend: boolean
  /** The bot may restrict and ban members (penalties need it). */
  canRestrict: boolean
  /** The bot may delete other people's messages (penalties need it). */
  canDelete: boolean
  /** The bot sends nothing here (it still reads the chat and moderates). New chats start muted. */
  muted: boolean
  /** Guard Mode: strangers who ask to join get the registration form (#334). */
  joinForm: boolean
  addedBy: { externalId: string; userId: number | null }
  leaveAt: string | null
  leftAt: string | null
  firstSeenAt: string
  lastSeenAt: string
  labelIds: number[]
  topics: Topic[]
}

export interface Label {
  id: number
  name: string
  description: string
  targets: { type: LabelTargetType; id: number }[]
  /** The people among the targets; reachable when messages to the label reach them now. */
  users: { id: number; name: string; reachable: boolean }[]
  /** The kinds of the system's notices that go to this label. */
  usedByNotices: NoticeKind[]
  /** Set on a label the system keeps for a residency status: its people and name follow the status. */
  statusId?: number | null
  /** Set on a label the system keeps for a role: its people follow the role. */
  roleId?: number | null
}

/** The kinds of the system's own notices, in the order the settings show them. */
export const noticeKinds = ['applications', 'consent', 'modules', 'erasure'] as const
export type NoticeKind = (typeof noticeKinds)[number]

/** Where a kind of notice goes: nobody, every active admin privately, or the chats and people of some labels. */
export interface NoticeRoute {
  to: 'off' | 'admins' | 'labels'
  labelIds: number[]
}

export interface NotificationSettings {
  routes: Record<NoticeKind, NoticeRoute>
}

/** A save may send only the kinds that changed. */
export interface NotificationSettingsUpdate {
  routes: Partial<Record<NoticeKind, NoticeRoute>>
}

export interface OutboxStatus {
  state: 'pending' | 'sent' | 'failed'
  lastError: string
}

export type DataKind = 'value' | 'table'
export type DataType = 'text' | 'localized_text' | 'number' | 'bool' | 'image' | 'json' | 'url' | 'phone'
export const valueTypes: DataType[] = ['text', 'localized_text', 'number', 'bool', 'image', 'url', 'phone', 'json']
export const columnTypes: DataType[] = ['text', 'localized_text', 'number', 'bool', 'image', 'url', 'phone']

export interface DataColumn {
  name: string
  label: string
  type: DataType
}

/** Who reads an item outside the admin panel: everyone, signed-in residents (and admins), or admins only. */
export type Visibility = 'public' | 'residents' | 'admins'
export const visibilities: Visibility[] = ['public', 'residents', 'admins']

/** A value or a table of the data space; value is JSON (image values are asset ids). */
export interface DataItem {
  key: string
  kind: DataKind
  description: string
  visibility: Visibility
  /** An admins item: the module permission whose holders also read it on the site; '' none. */
  readers?: string
  valueType?: DataType
  value?: unknown
  columns?: DataColumn[]
  rowCount: number
  updatedAt: string
  updatedBy: { id: number; name: string } | null
  /** Code of the module that writes this item ("feed"); null or absent for admins' own items. */
  owner?: string | null
  /** Whether the owning module is turned on; owned items of a module that is off are not served. */
  ownerEnabled?: boolean
  /** Name by language of an installed module (one an agent built) that owns the item. */
  ownerName?: Record<string, string>
}

export interface DataRow {
  id?: number
  position: number
  cells: Record<string, unknown>
}

/** Where a home page version is: drafts are editable, published and archived ones are not. */
export type PageStatus = 'draft' | 'published' | 'archived'

export interface PageFileInfo {
  path: string
  contentType: string
  size: number
}

/** One uploaded set of home page files. */
export interface SitePage {
  name: string
  path: string
}

export interface PageVersion {
  id: number
  status: PageStatus
  note: string
  files: PageFileInfo[]
  /** Root *.html files that are pages: index → "/", contacts → "/contacts". */
  pages: SitePage[]
  totalSize: number
  createdAt: string
  createdBy: { id: number; name: string } | null
  /** The agent's client name when written through MCP; empty otherwise. */
  createdVia: string
  publishedAt: string | null
  publishedBy: { id: number; name: string } | null
}

/** A cabinet navigation entry of a module; icon is a name the front end maps to an icon. */
export interface ModuleNavEntry {
  key: string
  path: string
  labelKey: string
  icon: string
}

/** A module that is turned on, as the signed-in user sees it. */
export interface CabinetModule {
  code: string
  nav: ModuleNavEntry[]
}

/** A built-in module in the admin "Modules" section. */
export interface AdminModule {
  code: string
  nameKey: string
  descriptionKey: string
  enabled: boolean
  defaultEnabled: boolean
  updatedAt: string | null
  updatedBy: { id: number; name: string } | null
}

export interface FeedSettings {
  defaultLabelIds: number[]
}

export type PostState = 'draft' | 'published'
export type DeliveryState = 'pending' | 'sent' | 'failed'

/** One Telegram copy of a published post (a chat or a forum topic). */
export interface PostDelivery {
  id: number
  chatTitle: string
  /** '' for the chat itself. */
  topicTitle: string
  labelId: number | null
  state: DeliveryState
  error: string
  sentAt: string | null
}

/** A feed post as admins see it. */
export interface AdminPost {
  id: number
  body: string
  imageAssetId: number | null
  imageUrl: string | null
  state: PostState
  publishedAt: string | null
  labelIds: number[]
  createdAt: string
  updatedAt: string
  createdBy: { id: number; name: string } | null
  updatedBy: { id: number; name: string } | null
  delivery: { pending: number; sent: number; failed: number }
  /** The outbox no longer keeps this post's delivery rows. */
  deliveryExpired: boolean
  /** Only in the answer for one post. */
  deliveries?: PostDelivery[]
  /** Important posts start with ⚠️ in Telegram and are pinned there. */
  important: boolean
  /** When the post unpins itself; null: until an admin unpins it. */
  relevantUntil: string | null
  /** Important, published and not unpinned yet. */
  pinned: boolean
  unpinnedAt: string | null
  /** Where its copies were pinned; only in the answer for one important post. */
  pins?: AdminPin[]
  /** The project this post is an update of. */
  project?: { id: number; title: string }
}

/** One place a post's copy was pinned in. */
export interface AdminPin {
  chatTitle: string
  topicTitle: string
  pinnedAt: string
  unpinnedAt: string | null
  /** Why unpinning failed; '' when it worked. */
  error: string
}

/** A published feed post in the cabinet. */
export interface CabinetPost {
  id: number
  body: string
  imageUrl: string | null
  publishedAt: string
  /** The author's first name. */
  authorName: string
  important: boolean
  /** Important and still pinned: highlighted and first on the cabinet home. */
  pinned: boolean
  /** When a pinned post unpins itself, if it has a date. */
  relevantUntil: string | null
  /** The project this post is an update of, while it can be opened. */
  project?: { id: number; title: string }
}

/** A simple page of the Pages module (/p/<slug>). */
export interface SimplePage {
  id: number
  slug: string
  visibility: Visibility
  createdAt: string
  updatedAt: string
}

/** A simple page in the admin list. */
export interface SimplePageItem extends SimplePage {
  /** In the community's default language. */
  title: string
  live: { edition: number; publishedAt: string } | null
  drafts: number
}

export type SimpleVersionStatus = 'draft' | 'published' | 'archived'

/** A draft or an edition of a simple page. */
export interface SimpleVersion {
  id: number
  pageId: number
  status: SimpleVersionStatus
  /** null for a draft. */
  edition: number | null
  note: string
  title: LocalizedText
  createdBy: { id: number; name: string } | null
  /** The agent's name when written through MCP. */
  createdVia: string
  updatedBy: { id: number; name: string } | null
  publishedBy: { id: number; name: string } | null
  createdAt: string
  updatedAt: string
  publishedAt: string | null
}

/** A place on a page that can be linked: "3.2" or a heading. */
export interface PageAnchor {
  id: string
  kind: 'item' | 'heading'
  level: number
  text: string
}

export interface PageWarning {
  code: 'duplicate_anchor'
  anchor: string
}

/** Markdown rendered by the server. */
export interface RenderedMarkdown {
  html: string
  outline: PageAnchor[]
  warnings: PageWarning[]
}

/** A version with its Markdown and its rendering per language. */
export interface SimpleVersionFull extends SimpleVersion {
  body: LocalizedText
  render: Record<string, RenderedMarkdown>
}

export interface PagesSettings {
  defaultRulesPageId: number | null
  rulesOverrides: { chatId: number; topicId: number | null; pageId: number }[]
}

/** A page as a reader gets it. */
export interface SimplePageRead {
  slug: string
  title: string
  edition: number
  publishedAt: string
  /** The live edition; null when the page is withdrawn. */
  current: { edition: number; publishedAt: string } | null
  withdrawn: boolean
  lang: Locale
  /** The text is not in the language asked for. */
  fallback: boolean
  visibility: Visibility
  html: string
  outline: PageAnchor[]
}

/** A page the signed-in user may read, for the cabinet. */
export interface VisibleSimplePage {
  slug: string
  title: string
  url: string
}
