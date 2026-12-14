# Roles and access, stage 2: roles in the panel, invitations, menus — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let an administrator compose roles from the permission catalog, give them to people, invite staff by a
personal one-time link, and show every person (panel, cabinet, bot) only what they may use.

**Architecture:**
- The role editor is three new `RoleService` methods (create, update, delete) under the no-escalation rules, served
  by `/admin/roles` and the catalog by `/admin/permissions`. The panel names each permission from its own locales.
- Invitations are rows (`invitations`, `invitation_roles`, `invitation_premises`) plus a short-lived claim that ties
  a Telegram account to the code it opened. The bot's contact step accepts the claim inside `AuthService.activate`,
  following the spec §6 table, and re-checks the inviter's rights.
- Bot menus: the default private menu is `/start` only. Each linked person gets a `BotCommandScopeChat` menu built
  from `InMenuFor(ctx, u)`, refreshed from a small queue table by a rate-limited worker.

**Tech Stack:** Go 1.27, SQLite (modernc, SQL migrations), gotgbot v2.0.0-rc.37 (`BotCommandScopeChat`), React +
Mantine, Vitest, `make test`, `make lint`.

**Spec:** `docs/superpowers/specs/2026-12-13-roles-and-access-design.md` (§3–§8, §12 stage 2). ADR-0004.
Builds on stage 1 (branch `feat/roles-stage-1`, PR #420): `permissions.go`, `role.go`, `role_service.go`,
`role_labels.go`, `contacts.go`, `AdminRoutePermissions`, `web/src/lib/permissions.ts`. Stage 1 already shipped
`/me` permissions and the removal of `roles.ts`; this stage does not redo them.

**Owner decisions this plan builds in (recommended defaults; each is one line to revert):**
- **D1 — `modules.manage` is risk-flagged** (spec §4 change). A module runs code with the community's data and can
  message everyone, so adding it to a role should warn and alert, and an invitation granting it needs a phone.
  Task 1 makes it the seventh risky key. If the owner declines, drop that line and keep six.
- **D2 — disabling or moving out a person who holds a role also needs `roles.assign`.** Today a `people.manage`
  holder whose rights cover a peer can strip the peer's roles by disabling them (spec §8.5 strips roles on disable).
  Task 4 adds the check. If the owner declines, drop it.
- **D3 — labels on people are guarded.** A label that receives backups needs `backups.manage`; a label any notice
  route uses needs `notifications.manage`; nobody but an Administrator changes their own labels. Task 4.

## Global Constraints

- Every admin action is safe by default: when in doubt, refuse (`ErrForbidden`, HTTP 403 `permission_denied` from
  the route, domain refusals keep their codes).
- No escalation (spec §8.1): `roles.assign` gives or takes only roles whose every effective permission the actor
  holds; `roles.manage` adds only permissions the editor holds; nobody changes their own roles; Administrator only by
  an Administrator; last and first Administrator keep the role (`ErrLastAdmin`, `ErrFirstAdmin`).
- `roles.manage` never writes `*` (`PermAll`) or `staff` (`PermStaff`) or an unknown key into a role, even for an
  Administrator. The system role (`admin`) is never edited or deleted.
- Alerts only: `adminGranted`, `adminRemoved`, `riskPermissionAdded` (fires from the editor, subject = role name).
  Every other role change is an audit entry only.
- Audit actions: `role.created`, `role.updated`, `role.deleted`, `role.assigned`, `role.unassigned`;
  `invitation.created`, `invitation.accepted`, `invitation.revoked`, `invitation.expired`.
- Invitation: link `https://t.me/<bot>?start=inv_<code>`; code = 16 random bytes, base64url without padding
  (22 chars), stored only as `HashSecret(secret, code)`; lifetime default 7 days, at most 30; at least one role or
  one premise; phone required when a role is Administrator or holds (effectively) a risk-flagged permission.
- Neutral answer: one text (`bot.invitation.invalid`) for unknown, used, revoked, expired, wrong phone and any
  failed re-check. A refused invitation never offers the registration form.
- Phones and messenger usernames shown to staff go through `ContactsFor` / `DisplayName` / `MaskIfPhone` with the
  reader as viewer, in the panel and in bot notices (inviter messages included).
- Bot menus: default private scope = `/start` only; per-person `BotCommandScopeChat`; at most `MenuPerSecond = 4`
  Telegram calls a second; 429 honours `RetryAfter`; commands are still checked on use.
- Single source of truth: menus come from the same checks as the routes (`Can`, `Resident`, `HasRole`); the panel
  reads permission names from locales keyed by the catalog key, and a test ties the two.
- Texts in every shipped language: bot `locales/{en,uk}.json`, panel `web/src/locales/{en,uk}.json`. Docs en + uk.
  Examples universal (no one country's places, numbers or institutions).
- Stage 2 merges to main but is released together with stage 3.

## Review Focus

1. **A forwarded invitation link.** Two people open it; the first to share a matching phone wins, the second gets
   the neutral answer, and the inviter's own phone never accepts it (self-change). Test in Task 6.
2. **A resident without Telegram (#242).** "Activate without Telegram" on an invitation makes an active account
   with the premise and no channel; later the person shares the phone in the bot and the existing active-account
   path links it. Test in Task 6.
3. **The role editor as a side door.** `*`, `staff`, an unknown key, a permission the editor lacks, the system
   role, or a role whose rights exceed the editor's: all refused, nothing stored. Test in Task 1.
4. **A stale per-person menu after disable or erase.** The chat scope is deleted although the channel may be gone
   by the time the worker runs; a module toggle in a large community trickles at 4 calls/s and survives a 429.
   Test in Task 9.
5. **Rights change between invite and accept.** The inviter loses `roles.assign`, the role gains a risky
   permission while the invitation has no phone, or the role is deleted: refused (or revoked), inviter told why.
   Tests in Tasks 5 and 6.

---

### Task 1: Role editor in the domain

**Files:**
- Create: `internal/domain/role_editor.go`, `internal/domain/role_editor_test.go`
- Modify: `internal/domain/permissions.go` (D1: `modules.manage` gets `Risk: true`),
  `internal/domain/permissions_test.go` (`TestRiskFlags` → seven keys),
  `internal/domain/label_service.go` (extract the body of `Delete` after the managed check into
  `removeLabel(ctx, r Repos, now Clock, l Label, a Actor) error`, used by `Delete` and by role deletion)

**Interfaces:**
- Consumes: stage 1 `RoleService`, `RoleRepo`, `mayChange`, `coversTarget`, `actingUser`, `SyncRoleLabels`,
  `AccessAlerts.Tell(ctx, kind, subject, actor)`.
- Produces:
  - `type RoleInput struct{ Name, Description string; Permissions []Permission }`;
  - `type RoleView struct{ Role; Holders int; LabelID *int64 }` (Holders = active holders);
  - `func (s *RoleService) Views(ctx) ([]RoleView, error)` (Administrator first, then by name);
  - `func (s *RoleService) Create(ctx, in RoleInput, a Actor) (Role, error)`;
  - `func (s *RoleService) Update(ctx, id int64, in RoleInput, a Actor) (Role, error)`;
  - `func (s *RoleService) Delete(ctx, id int64, a Actor) error`;
  - `func (s *RoleService) Holders(ctx, id int64) ([]User, error)` (every status, sorted by name);
  - constants `ActRoleCreated = "role.created"`, `ActRoleUpdated = "role.updated"`, `ActRoleDeleted = "role.deleted"`,
    `StripRoleDeleted = "role_deleted"` (the `reason` of each `role.unassigned` a deletion writes);
  - `const MaxRoleName = 64`, `MaxRoleDescription = 500`.

- [ ] **Step 1: Write failing tests** in `role_editor_test.go` (reuse `newEnv`, `mkRole`, `holding` from
  `role_service_test.go`):
  - `TestRoleCreateNoEscalation`: actor with `{roles.manage, feed.publish}` creates `{feed.publish}` → ok, key matches
    `^r_[a-z2-7]{8}$`, audit `role.created` with `{"role": key, "name": …, "permissions": ["feed.publish"]}`;
    creating `{polls.manage}` → `ErrForbidden`, no row.
  - `TestRoleRefusesSentinels`: an Administrator actor; permissions `["*"]`, `["staff"]`, `["nope"]` each →
    `*ValidationError` with `Fields["permissions"] == "invalid"`; no role stored.
  - `TestRoleNameRules`: `""` / spaces → `name: required`; 65 runes → `name: too_long`; `"manager"` then `"Manager"` →
    `name: taken`; description of 501 runes → `description: too_long`.
  - `TestSystemRoleNotEditable`: Administrator `Update` or `Delete` of `admin` → `ErrForbidden`.
  - `TestRoleUpdateNeedsCoverage`: role `{feed.publish, polls.manage}`; an editor with `{roles.manage, feed.publish}`
    removing `polls.manage` → `ErrForbidden` (they must cover the role's current and new effective sets).
  - `TestRiskPermissionAlert`: create with `people.contacts` → one `riskPermissionAdded` alert, subject = role name;
    update adding `feed.publish` → none; update adding `modules.manage` → one (D1); update re-saving the same risky
    set → none (only *added* risky keys alert).
  - `TestRoleRenameRenamesLabel`: rename `Manager` → `Caretaker`; its label's name is `Caretaker`.
  - `TestRoleDeleteRemovesHoldersAndLabel`: role with two holders and its label used by a notice route; `Delete` →
    no `user_roles` rows, label `ErrNotFound`, the notice route no longer names it, two `role.unassigned` audit rows
    with `reason: role_deleted`, one `role.deleted`, holders' sessions gone.
  - `TestRoleDeleteOwnRoleRefused`: a holder of the role (with `roles.manage`) deleting it → `ErrForbidden`.
  - `TestRiskFlags` (existing, in `permissions_test.go`): exactly seven risky keys, the six of stage 1 plus
    `modules.manage`.
- [ ] **Step 2:** `go test ./internal/domain -run 'RoleCreate|RoleRefuses|RoleName|SystemRole|RoleUpdate|RiskPermission|RoleRename|RoleDelete|RiskFlags'` → FAIL.
- [ ] **Step 3:** Implement in `role_editor.go`.
  - Every write: actor `Can(roles.manage)`; the role is not `System`; `by.Perms.Covers(EffectivePerms(old))` and
    `Covers(EffectivePerms(new))`. A service actor (`a.Service != ""`) is refused (stage 3 adds MCP proposals).
  - Permission check: each key must be in `PermissionCatalog` (not `KnownPermission`, which accepts the sentinels).
    Store them deduplicated and in catalog order.
  - Key: `"r_"` + 5 random bytes in lowercase base32 without padding, made once on create, never changed.
  - Risk alert: for each key in `new \ old` whose `PermissionDef.Risk`, one `AlertRiskPermission` per call (not per
    key), subject = role name.
  - `Update` and `Create` end with `SyncRoleLabels`. `Delete`, in one transaction: unassign every holder (any status)
    with `StripRoleDeleted`, delete their sessions, `removeLabel` its label, `Roles.Delete`, audit. FKs have no
    `ON DELETE` on `user_roles.role_id` and `labels.role_id`, so holders and label go first.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain` → PASS.
- [ ] **Step 5:** Commit `feat(roles): role editor with no-escalation rules`.

### Task 2: Role editor API

**Files:**
- Modify: `internal/httpapi/admin_roles.go`, `internal/httpapi/testdata/admin_route_permissions.txt`
- Create: `internal/httpapi/admin_roles_test.go`, `internal/domain/permissions_locales_test.go`
- Modify: `web/src/locales/en.json`, `web/src/locales/uk.json` (names only; the page is Task 3)

**Interfaces:**
- Consumes: Task 1 `RoleService.Views/Create/Update/Delete/Holders`, `RoleInput`.
- Produces (routes):
  - `GET /api/v1/admin/permissions` → `staff`: `[{key, group, risk, implies: []}]` in catalog order;
  - `POST /api/v1/admin/roles` → `roles.manage`, body `{name, description, permissions}` → 201 `roleDTO`;
  - `PATCH /api/v1/admin/roles/{id}` → `roles.manage` → 200 `roleDTO`;
  - `DELETE /api/v1/admin/roles/{id}` → `roles.manage` → 204;
  - `GET /api/v1/admin/roles/{id}/holders` → `people.view`: `[{id, name, status}]`, `name` = `DisplayName(viewer, u)`;
  - `roleDTO` gains `holders int` and `labelId *int64` (`GET /admin/roles` now serves `Views`).
- Produces (locales): `admin.perm.<key>.name` and `admin.perm.<key>.description` for every catalog key, nested by
  the key's dots (`admin.perm.polls.results.view.name`).

- [ ] **Step 1: Write failing tests**
  - `TestRoleEditorEndpoints`: as Administrator, create → 201 with `key` starting `r_` and `holders: 0`; patch name
    → 200; `GET /admin/roles` lists it with a `labelId`; delete → 204; patch `admin` → 403 code `forbidden`.
  - `TestRoleEditorRefusesSentinel`: `POST` with `permissions: ["*"]` → 400, field `permissions`.
  - `TestPermissionCatalogEndpoint`: 29 entries, first `people.view`, `polls.manage` implies `polls.results.view`,
    `risk` true exactly for the seven risky keys.
  - `TestRoleHoldersMaskNameless`: a nameless holder seen by a `people.view` holder without `people.contacts` →
    `name == "#<id>"`.
  - `TestCatalogNamesInWebLocales` (domain): reads `../../web/src/locales/{en,uk}.json`; for every catalog key the
    nested `admin.perm.<key>.name` and `.description` are non-empty strings.
  - `TestAdminRoutePermissionsGolden`: regenerate with `-update`; the diff adds exactly the five lines above.
- [ ] **Step 2:** `go test ./internal/httpapi -run 'RoleEditor|PermissionCatalog|RoleHolders|AdminRoute' && go test ./internal/domain -run CatalogNames` → FAIL.
- [ ] **Step 3:** Implement the handlers; write the 29 names and descriptions in en and uk (plain words of what
  each opens, spec §4 "Opens" column).
- [ ] **Step 4:** Same command → PASS; `TestNoPhoneLeaksWithoutContacts` and `TestRoleSeesExactlyItsRoutes` → PASS.
- [ ] **Step 5:** Commit `feat(roles): role editor and permission catalog endpoints`.

### Task 3: Role editor and role holders in the panel

**Files:**
- Create: `web/src/api/roles.ts` (move `useRoles` here from `api/admin.ts`; add `usePermissionCatalog`,
  `useCreateRole`, `useUpdateRole`, `useDeleteRole`, `useRoleHolders`, `useAssignRole`, `useUnassignRole`),
  `web/src/pages/admin/RolesPage.tsx`, `web/src/pages/admin/RoleEditor.tsx`, `web/src/pages/admin/RolesPage.test.tsx`
- Modify: `web/src/pages/admin/adminNav.ts` (People group: `/admin/roles` after Users, label `admin.nav.roles`),
  `web/src/App.tsx` (routes `roles`, `roles/new`, `roles/:id`), `web/src/lib/permissions.ts`
  (`'/admin/roles': 'roles.manage'`; add `effective(perms, catalog)` closing over `implies`),
  `web/src/pages/admin/UserSummary.tsx` (roles section), `web/src/api/types.ts`, locales.

**Interfaces:**
- Consumes: Task 2 routes and DTOs; stage 1 `coversRoles`, `roleName`, `canAll`.
- Produces: `type PermissionDef = { key: Permission; group: 'people'|'communication'|'work'|'system'; risk: boolean; implies: Permission[] }`;
  `type Role = { id; key; name; description; system; permissions: Permission[]; holders: number; labelId: number | null }`.

- [ ] **Step 1: Write failing tests** in `RolesPage.test.tsx` (and extend `UserCardPage.test.tsx`):
  - the list shows Administrator first, with no edit or delete button, and each role's holder count;
  - the editor shows four group headings (People, Communication, Community work, System) without the risky keys,
    and a separate "Sensitive permissions" block holding exactly the seven risky keys, with its warning text;
  - ticking `polls.manage` shows `polls.results.view` ticked and disabled;
  - a permission the viewer lacks is disabled (viewer `['roles.manage','feed.publish','staff']`: only Feed is
    enabled);
  - the holders tab lists names from `/roles/{id}/holders` linking to `/admin/users/{id}`, hidden without
    `people.view`;
  - the role's label name is shown with a link to `/admin/chats/labels`;
  - delete asks for confirmation naming the holder count;
  - user card: lists every role held with a remove button only when `coversRoles`; the "Add role" select offers only
    roles the viewer covers and not held (replaces stage 1's Administrator switch; Administrator appears only for
    `canAll` viewers).
- [ ] **Step 2:** `cd web && npx vitest run src/pages/admin/RolesPage.test.tsx src/pages/admin/UserCardPage.test.tsx` → FAIL.
- [ ] **Step 3:** Implement. Names and descriptions come from `t(\`admin.perm.${key}.name\`)`. Server errors show
  through the existing error notification; the client checks are convenience.
- [ ] **Step 4:** `cd web && npm test` → PASS (known container timeouts excepted); `npm run lint` → clean;
  `permissions.test.ts` golden pin still passes with the new page.
- [ ] **Step 5:** Commit `feat(roles): role editor and role holders in the panel`.

### Task 4: Self-grant guards and leftover contact leaks

Stage 1 parked items. Independent of Tasks 1–3.

**Files:**
- Modify: `internal/domain/label_service.go` (`SetLabels` on a person), `internal/domain/users_service.go`
  (`AddResidency`, `UpdateResidency`, `RemoveResidency`, `review`, `Disable`), `internal/domain/user_leave.go`
  (`MoveOut`), `internal/domain/vehicle.go` + `internal/storage/sqlite/vehicles.go` (`VehicleQuery.NoContacts`),
  `internal/httpapi/vehicles*.go` (set it from the viewer), `internal/domain/property_service.go` +
  `internal/httpapi/property.go` (`Suggestions(ctx, ownerID int64, viewer User)`),
  `internal/domain/contacts.go` (`MaskPhonesInText`), `internal/domain/module_private.go` (`shadowPrivate`)
- Test: `internal/domain/user_labels_test.go`, `users_service_test.go`, `contacts_test.go`,
  `module_private_test.go`, `property_service_test.go`, `internal/storage/sqlite/vehicles_test.go`

**Interfaces:**
- Produces: `func MaskPhonesInText(viewer *User, text string) string` — every run of `+` and 9–15 digits (spaces,
  `-`, `(`, `)` allowed inside) becomes `MaskPhone("+"+digits)`; unchanged when `viewer != nil &&
  viewer.Can(people.contacts)`; a nil viewer (a chat or topic) always masks.
- Produces: `VehicleQuery.NoContacts bool`; `PropertyService.Suggestions(ctx, ownerID int64, viewer User) ([]User, error)`.

- [ ] **Step 1: Write failing tests**
  - `TestUserLabelsGuard` (D3): a `people.manage` holder setting their own labels → `ErrForbidden`; an Administrator
    setting their own → ok; a `people.manage` holder adding the backup label (`BackupSettings.TelegramLabelID`) to a
    resident → `ErrForbidden`, with `backups.manage` → ok; adding a label a notice route uses without
    `notifications.manage` → `ErrForbidden`; labelling an Administrator → `ErrForbidden` (coversTarget).
  - `TestResidencySelfGrantRefused`: a `people.manage` holder adding, changing or removing their own residency →
    `ErrForbidden`, nothing stored; an Administrator → ok.
  - `TestApproveOwnApplicationRefused`: actor == applicant for `Approve` and `Reject` → `ErrForbidden`.
  - `TestDisableRoleHolderNeedsRolesAssign` (D2): `{people.manage, feed.publish}` disabling a `{feed.publish}` holder
    → `ErrForbidden`; with `roles.assign` added → ok and roles stripped. Same for `MoveOut`. A role-less resident →
    ok without `roles.assign`.
  - `TestVehicleSearchNoContacts` (sqlite): owner phone `+15550101234`; `Q: "5550101234"` finds the car with
    `NoContacts: false`, not with `true`; `Q: <owner's first name>` finds it either way.
  - `TestOwnerSuggestionsNoPhoneMatchWithoutContacts`: owner notes hold a registered person's phone; a
    `property.manage` viewer without `people.contacts` gets no suggestion from it; with `privacy.manage` gets it.
  - `TestMaskPhonesInText`: `"Call +1 555 010 1234 now"` → masked for a viewer without contacts, unchanged with;
    `"Flat 12, 3 cars"` unchanged; nil viewer masks.
  - `TestShadowPrivateMasksPhones`: a shadow module's private message `"Owner: +15550101234"`; the shadow-label
    person without `people.contacts` receives the masked number; an Administrator receives it whole.
- [ ] **Step 2:** `go test ./internal/domain -run 'UserLabelsGuard|ResidencySelfGrant|ApproveOwn|DisableRoleHolder|OwnerSuggestions|MaskPhonesInText|ShadowPrivateMasks' && go test ./internal/storage/sqlite -run VehicleSearchNoContacts` → FAIL.
- [ ] **Step 3:** Implement. Guards load the actor with `actingUser`; the system actor (no user) passes. Vehicles
  search uses `rtrim(u.search_text, '0123456789 ')` like `Users.List`. `shadowPrivate` calls `shadowSendFor` with
  `MaskPhonesInText(reader, m.Text)`.
- [ ] **Step 4:** Same commands → PASS; `make test` → PASS.
- [ ] **Step 5:** Commit `fix(roles): no self-grants through labels or residencies; mask leftover phones`.

### Task 5: Invitations: storage and creation

**Files:**
- Create: `internal/storage/sqlite/migrations/0072_invitations.sql` (next free number),
  `internal/storage/sqlite/invitations.go`, `internal/storage/sqlite/invitations_test.go`,
  `internal/domain/invitation.go`, `internal/domain/invitation_test.go`
- Modify: `internal/domain/users_service.go` (`Repos.Invitations InvitationRepo`), `internal/storage/sqlite/repos.go`,
  `internal/domain/role_editor.go` (`Delete` revokes open invitations naming the role), `internal/domain/audit.go`,
  `cmd/homelander/main.go` (housekeeping loop next to `CleanRegistrationTokens` calls `ExpireDue`)

**Interfaces:**
- Produces (SQL):
  - `invitations(id INTEGER PK, code_hash BLOB NOT NULL UNIQUE, first_name TEXT NOT NULL, last_name TEXT NOT NULL DEFAULT '', phone TEXT, created_by INTEGER NOT NULL REFERENCES users(id), created_at TEXT NOT NULL, expires_at TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','accepted','revoked','expired')), closed_at TEXT, accepted_user_id INTEGER REFERENCES users(id)) STRICT`;
  - `invitation_roles(invitation_id → invitations ON DELETE CASCADE, role_id → roles ON DELETE CASCADE, PK both) STRICT`;
  - `invitation_premises(invitation_id → invitations ON DELETE CASCADE, premise_id → premises ON DELETE CASCADE, status_id → residency_statuses ON DELETE CASCADE, PK (invitation_id, premise_id)) STRICT`
    (cascades so the housing stock is never blocked by an invitation);
  - `invitation_claims(channel_type TEXT, external_id TEXT, invitation_id → invitations ON DELETE CASCADE, created_at TEXT NOT NULL, PK (channel_type, external_id)) STRICT`.
- Produces (domain):
  - `type InvitationStatus string` with `InvitationOpen`, `InvitationAccepted`, `InvitationRevoked`, `InvitationExpired`;
  - `type InvitationPremise struct{ PremiseID, StatusID int64 }`;
  - `type Invitation struct{ ID int64; CodeHash []byte; FirstName, LastName, Phone string; RoleIDs []int64; Premises []InvitationPremise; CreatedBy int64; CreatedAt, ExpiresAt time.Time; Status InvitationStatus; ClosedAt *time.Time; AcceptedUserID *int64 }`;
  - `InvitationRepo`: `Create(ctx, *Invitation) error`; `Get(ctx, id) (Invitation, error)`;
    `GetByCodeHash(ctx, []byte) (Invitation, error)`; `List(ctx, status *InvitationStatus) ([]Invitation, error)`
    (newest first); `Close(ctx, id int64, st InvitationStatus, at time.Time, acceptedUserID *int64) error`
    (`ErrConflict` unless open); `OpenNamingRole(ctx, roleID) ([]Invitation, error)`;
    `OpenExpired(ctx, now) ([]Invitation, error)`; `SetClaim(ctx, typ, externalID string, invitationID int64, at time.Time) error`
    (replaces the account's claim); `TakeClaim(ctx, typ, externalID string, since time.Time) (int64, error)`
    (deletes it; `ErrNotFound` when none or older than `since`); `CleanClaims(ctx, before time.Time) (int, error)`;
  - `type NewInvitation struct{ FirstName, LastName, Phone string; RoleIDs []int64; Premises []InvitationPremise; Days int }`;
  - `type InvitationService struct{ R Repos; Now Clock; Secret []byte; Region string; Rand io.Reader; Limits *ratelimit.Limiter; Notifier *Notifier; Messengers Messengers; I18n Translator; PublicURL string; DefaultLocale func(ctx) string; Alerts *AccessAlerts; OnActivated func(ctx, User) error; Events func(ctx, string, map[string]any); Log *slog.Logger }`;
  - `func (s *InvitationService) Create(ctx, in NewInvitation, a Actor) (Invitation, string, error)` (string = raw code, returned once);
  - `func (s *InvitationService) List(ctx) ([]Invitation, error)`; `Revoke(ctx, id int64, a Actor) error`; `ExpireDue(ctx) (int, error)`;
  - `func RoleNeedsPhone(r Role) bool` — `r.Key == RoleKeyAdmin`, or any key of `EffectivePerms(r.Permissions)` is
    `PermAll` or risky;
  - constants `InvitationStartPrefix = "inv_"`, `InvitationCodeBytes = 16`, `InvitationDefaultDays = 7`,
    `InvitationMaxDays = 30`, `InvitationClaimTTL = time.Hour`; audit actions as in Global Constraints, target
    `"invitation:<id>"`.

- [ ] **Step 1: Write failing tests**
  - `TestInvitationRepo` (sqlite): create with two roles and one premise; `GetByCodeHash` returns them; `Close` twice
    → second `ErrConflict`; `TakeClaim` after `SetClaim` returns the id once, then `ErrNotFound`; a claim older than
    `since` → `ErrNotFound`; deleting the premise removes its `invitation_premises` row and leaves the invitation.
  - `TestInvitationCreateRules`: no role and no premise → `access: required`; `Days: 0` → expires in 7 days;
    `Days: 31` → `days: too_long`; a role with `people.contacts`, or `admin`, without phone → `phone: required`; the
    same with a phone → ok and the phone stored normalized; an ordinary role without phone → ok; empty first name →
    `firstName: required`; the raw code is 22 chars of `[A-Za-z0-9_-]`, the stored hash equals
    `HashSecret(secret, code)`, and no column holds the raw code; audit `invitation.created` without the code.
  - `TestInvitationNoEscalation`: inviter `{people.manage, roles.assign, feed.publish}` naming a `{polls.manage}` role
    → `ErrForbidden`; inviter without `roles.assign` naming any role → `ErrForbidden`, premises-only → ok; a
    non-Administrator naming `admin` → `ErrForbidden`.
  - `TestInvitationRevokeAndExpire`: revoke → `revoked` + audit; revoke again → `ErrConflict`; a revoker whose rights
    don't cover the invitation's roles → `ErrForbidden`; `ExpireDue` after 7 days + 1s → `expired` + one
    `invitation.expired` audit, and stale claims are cleaned.
  - `TestRoleDeleteRevokesInvitations` (Review Focus 5): deleting a role an open invitation names → invitation
    `revoked`, audit details `{"reason":"role_deleted"}`.
- [ ] **Step 2:** `go test ./internal/storage/sqlite -run InvitationRepo && go test ./internal/domain -run 'InvitationCreate|InvitationNoEsc|InvitationRevoke|RoleDeleteRevokes'` → FAIL.
- [ ] **Step 3:** Implement. Creation checks, in order: `Can(people.manage)`; roles → `Can(roles.assign)`, each role
  `by.Perms.Covers(EffectivePerms(role.Permissions))`, `admin` only by `IsAdministrator()`; premises through the
  rules of `UserService.checkResidencyAt` (move its body to a package function
  `checkResidencyRules(ctx, r Repos, v validation, premiseField, statusField string, premiseID, statusID int64) error`
  that both services call); phone through `NormalizePhone(phone, Region)`.
- [ ] **Step 4:** Same commands → PASS.
- [ ] **Step 5:** Commit `feat(roles): invitations stored hashed, created under no-escalation rules`.

### Task 6: Accepting an invitation in the bot

**Files:**
- Create: `internal/domain/invitation_accept.go`, `internal/domain/invitation_accept_test.go`
- Modify: `internal/domain/auth_service.go` (field `Invitations InvitationAcceptor`; `activate` asks it first; new
  results), `internal/messenger/telegram/telegram.go` (`handleContact` cases),
  `internal/messenger/telegram/telegram_test.go`, `cmd/homelander/main.go` (`bot.HandleStart("inv_", invitations)`,
  `auth.Invitations = invitations`), `locales/en.json`, `locales/uk.json`

**Interfaces:**
- Consumes: Task 5 `InvitationRepo`, `InvitationService`, `RoleNeedsPhone`; stage 1 `RoleService.assign`,
  `mayChange`, `ContactsFor`, `DisplayName`; `linkAccount`, `userActivatedPayload`.
- Produces:
  - `type InvitationAcceptor interface{ AcceptClaim(ctx, typ, externalID, chatID, username, phone string) (Activation, bool, error) }`
    — `bool` false: the account has no live claim, ordinary activation continues;
  - `ActivationResult`s `InvitationAccepted = "invitation_accepted"` (an active account got roles or premises; no
    consent step, no `user.activated`) and `InvitationRefused = "invitation_refused"` (the neutral answer);
    a new, awaiting, or rejected account that becomes active returns `Activated` (consent step and `user.activated`
    as today);
  - `func (s *InvitationService) OnStart(ctx, messenger, fromExternalID, chatID, payload string) (bool, error)`:
    rate limit `"invstart:"+typ+":"+id`, 10 an hour; an open, unexpired code → `SetClaim`, return `false` (the bot
    then asks for the contact as on `/start`); otherwise send `bot.invitation.invalid` to the chat, return `true`;
  - `func (s *InvitationService) ActivateWithoutMessenger(ctx, id int64, a Actor) (User, error)` (#242);
  - bot texts: `bot.invitation.invalid`, `bot.invitation.accepted` {Name}; inviter notices
    `bot.invitation.acceptedNotice` {Name, Phone, Username, URL}, `bot.invitation.wrongPhone` {Name},
    `bot.invitation.disabled` {Name}, `bot.invitation.pending` {Name}, `bot.invitation.rightsChanged` {Name}.

- [ ] **Step 1: Write failing tests** — `TestInvitationAcceptance`, table-driven, one subtest per row of spec §6
  plus the re-checks. Each runs `OnStart("inv_"+code)` then `ActivateChannel` with the verified phone:
  - `unknown code`, `used`, `revoked`, `expired`: `OnStart` → `true`, one `bot.invitation.invalid` message, no claim.
  - `wrong phone`: → `InvitationRefused`; invitation still open; inviter gets one `wrongPhone` notice; a second try
    within the hour sends none.
  - `unknown phone`: → `Activated`; new active user with the invitation's names, roles and residencies, Telegram
    linked; invitation `accepted` with `AcceptedUserID`; audit `invitation.accepted`; inviter (no
    `people.contacts`) gets `acceptedNotice` containing `MaskPhone(phone)`, not the phone, and the URL
    `<PublicURL>/admin/users/<id>`.
  - `known active`: → `InvitationAccepted`; roles added, old residencies kept, `OnActivated` not called, no
    `user.activated` event.
  - `known awaiting activation`: → `Activated`, active and linked.
  - `known disabled` → `InvitationRefused`, nothing changed, inviter gets `disabled`.
  - `pending application` → `InvitationRefused`, inviter gets `pending`.
  - `rejected`: → `Activated`; `RejectedAt == nil`, `ApplicationNote == ""`, same user id.
  - `erased` (phone `#<id>`): → a new account.
  - `inviter lost roles.assign`, `inviter disabled`, `role gained people.erase, no phone`: → `InvitationRefused`,
    invitation stays open, inviter gets `rightsChanged` (none when the inviter is disabled).
  - `own link` (inviter's phone): → `InvitationRefused` (self-change).
  - `forwarded, second person` (Review Focus 1): A accepts; B opened the same link earlier and shares their phone
    after → `InvitationRefused`.
  - `account linked to another person`: the Telegram account is linked to an active user with another phone →
    `InvitationRefused`.
  - `no claim`: `AcceptClaim` → `false`; ordinary activation runs (an unknown phone gets `ApplyLink`).
  - A refused invitation never returns `ApplyLink`.
  - `TestActivateWithoutMessenger` (Review Focus 2): phone + premise, no role → active, no channel, residency,
    invitation `accepted`, audit details `{"manual":true}`; then `ActivateChannel` from that phone with no claim →
    `Activated` and linked (existing path). With a role → `roles: needs_messenger`; without phone →
    `phone: required`; without premise → `premises: required`.
  - Telegram: `TestStartInvitationAsksContact` (handler returns false → reply has a `RequestContact` button);
    `TestContactInvitationRefused` (`InvitationRefused` → the `bot.invitation.invalid` text, keyboard removed);
    `TestContactInvitationAccepted` (`InvitationAccepted` → cabinet link button).
- [ ] **Step 2:** `go test ./internal/domain -run 'InvitationAcceptance|ActivateWithoutMessenger' && go test ./internal/messenger/telegram -run 'StartInvitation|ContactInvitation'` → FAIL.
- [ ] **Step 3:** Implement `accept(ctx, inv Invitation, phone string, acct *account) (Activation, error)` (acct nil
  = manual), used by both entry points, inside the activation transaction:
  - re-check first, as the inviter: active; `Can(people.manage)`; for roles `mayChange` against the target (an
    empty `User{}` for a new account); `RoleNeedsPhone` on each role *now* → invitation phone set; at least one role
    or premise left. Any failure → refused with no writes;
  - then the spec §6 table on `GetByPhone(phone)`; rejected → `Status active`, `RejectedAt nil`,
    `ApplicationNote ""`; residencies skip premises the person already has; `SyncStatusLabels`,
    `SyncRoleLabels`, `premisesChanged`;
  - `Close(accepted)`; notices go through `Notifier.SendToUserID` with texts in the inviter's locale; the wrong-phone
    notice is limited by `Limits.Allow("invwrong:<id>", 1, time.Hour)`.
- [ ] **Step 4:** Same commands → PASS; `make test` → PASS.
- [ ] **Step 5:** Commit `feat(roles): accept invitations in the bot`.

### Task 7: Invitations in the panel; adding by phone removed

Ships with Tasks 5–6 (same PR): this task removes `POST /api/v1/admin/users`, which the web uses until here.

**Files:**
- Create: `internal/httpapi/admin_invitations.go`, `internal/httpapi/admin_invitations_test.go`,
  `web/src/api/invitations.ts`, `web/src/pages/admin/InviteModal.tsx`, `web/src/pages/admin/InviteModal.test.tsx`,
  `web/src/pages/admin/InvitationsList.tsx`
- Modify: `internal/httpapi/admin.go` (drop the `POST /api/v1/admin/users` route and handler),
  `internal/domain/users_service.go` (delete `AddUser`, `NewUser`), `internal/domain/role_service_test.go`
  (`TestAddUserWithRoles` → deleted; its no-escalation cases live in Task 5), `testdata/admin_route_permissions.txt`,
  `internal/httpapi/contacts_mask_test.go` (fixture invitation with phone), `web/src/pages/admin/UsersPage.tsx`
  ("Invite a person", tab "Invitations"); Delete: `web/src/pages/admin/AddUserModal.tsx`, `useAddUser`.

**Interfaces:**
- Consumes: Task 5 `InvitationService.Create/List/Revoke`, Task 6 `ActivateWithoutMessenger`;
  `Messenger.BotURL()`.
- Produces (routes, all `people.manage`):
  - `GET /api/v1/admin/invitations` → `[invitationDTO]`;
  - `POST /api/v1/admin/invitations`, body `{firstName, lastName, phone, roleIds, premises: [{premiseId, statusId}], days}`
    → 201 `{invitation: invitationDTO, link: BotURL()+"?start=inv_"+code}`;
  - `DELETE /api/v1/admin/invitations/{id}` → 204;
  - `POST /api/v1/admin/invitations/{id}/activate` → 200 user card.
  - `invitationDTO = {id, firstName, lastName, phone (ContactsFor viewer), roles: [roleRef], premises: [{premiseId, statusId}], createdBy: {id, name}, createdAt, expiresAt, status, acceptedUser: {id, name} | null}`.

- [ ] **Step 1: Write failing tests**
  - `TestInvitationEndpoints`: create → 201, `link` starts with `<BotURL>?start=inv_` and is 22 chars after the
    prefix; list has the invitation and no `code` or `link` field; revoke → 204, list shows `revoked`; activate on an
    invitation with a role → 400 `roles`.
  - `TestAddUserRouteGone`: `POST /api/v1/admin/users` → 404 or 405.
  - `TestNoPhoneLeaksWithoutContacts` covers `GET /admin/invitations` through the new fixture.
  - `InviteModal.test.tsx`: picking a role whose permissions include `people.contacts` makes the phone required
    (submit disabled until filled); the Administrator role only for `canAll` viewers; roles the viewer doesn't cover
    are absent; days default 7, max 30; after create the link, a QR (`QrLink`) and a copy button for the ready text
    (`admin.invite.readyText` with name and link) show; "Activate without Telegram" shows only with phone, a premise
    and no role.
  - `UsersPage.test.tsx`: "Invite a person" replaces "Add user"; the Invitations tab lists status and lets a revoke
    happen.
- [ ] **Step 2:** `go test ./internal/httpapi -run 'InvitationEndpoints|AddUserRouteGone|NoPhoneLeaks'` and `cd web && npx vitest run src/pages/admin/InviteModal.test.tsx src/pages/admin/UsersPage.test.tsx` → FAIL.
- [ ] **Step 3:** Implement; update the golden file (`-update`, four lines added, one removed) and review the diff.
  `grep -rn 'AddUser\|useAddUser\|NewUser{' internal web/src` returns nothing.
- [ ] **Step 4:** Same commands → PASS; `make test`, `cd web && npm test && npm run lint` → PASS.
- [ ] **Step 5:** Commit `feat(roles): invite a person from the panel; adding by phone removed`.

### Task 8: Panel and cabinet menus by permission

**Files:**
- Modify: `web/src/lib/permissions.ts` (`pagePermission` values `Permission | readonly Permission[]`, any of;
  `'/admin/modules/polls': ['polls.results.view', 'questionnaires.manage']`), `web/src/lib/permissions.test.ts`,
  `web/src/pages/admin/adminNav.ts`, `web/src/pages/admin/PollsAdminPage.tsx` (tabs by permission),
  `web/src/pages/admin/QuestionnairesAdminPage.tsx`
- Modify: `internal/domain/project_perms.go` (add `func SeesCabinet(u User) bool { return u.Resident() || u.HasRole() }`),
  `internal/httpapi/modules.go` (`myModules` returns `[]` when `!SeesCabinet(u)`),
  `web/src/cabinet/homeCards.ts` (`module?: string`, `needs?: 'resident'`), `web/src/pages/cabinet/CabinetHome.tsx`
- Test: `internal/httpapi/modules_test.go` (create), `web/src/pages/admin/Polls.test.tsx`, `web/src/cabinet/homeCards.test.ts` (create)

**Interfaces:**
- Consumes: `/me` `permissions`, `resident`; `useMyModules` (server-filtered).

- [ ] **Step 1: Write failing tests**
  - `TestMyModulesFiltered`: a resident and a role holder without residency (owner Q6) both get the enabled modules'
    sections; an active person with neither gets `[]`.
  - `Polls.test.tsx`: a viewer with `['questionnaires.manage','staff']` sees the sidebar entry, lands on the
    questionnaires tab, and sees no polls tab; `/admin/modules/questionnaires` no longer bounces them away; a viewer
    with only `polls.results.view` sees no questionnaires tab.
  - `homeCards.test.ts`: `visibleCards({modules: [], resident: false})` keeps only `consent`, `profile`, `install`;
    the feed card needs module `feed` in the list; `myHome` needs `resident`.
  - `permissions.test.ts`: the golden pin accepts an any-of entry when its first element is the main `GET` route's
    permission.
- [ ] **Step 2:** `go test ./internal/httpapi -run MyModulesFiltered` and `cd web && npx vitest run src/lib src/cabinet src/pages/admin/Polls.test.tsx` → FAIL.
- [ ] **Step 3:** Implement. `canOpen` is true when any listed permission is held. Export
  `visibleCards(input): HomeCard[]` from `homeCards.ts` and use it on the cabinet home.
- [ ] **Step 4:** Same commands → PASS; `npm test`, `npm run lint` → PASS.
- [ ] **Step 5:** Commit `feat(roles): panel and cabinet show only what the person may open`.

### Task 9: Per-person bot menus

**Files:**
- Create: `internal/storage/sqlite/migrations/0073_bot_menu_queue.sql`, `internal/storage/sqlite/bot_menus.go`,
  `internal/domain/bot_menu.go`, `internal/domain/bot_menu_test.go`
- Modify: `internal/domain/messenger.go` (`CommandHandler.InMenu` → `InMenuFor`), its six implementations
  (`poll_bot.go`, `project_bot.go`, `vehicle_bot.go`, `module_actions_bot.go`, `health_bot.go`,
  `privacy_service.go`), `internal/messenger/telegram/telegram.go` + `buttons.go` + `telegram_test.go`,
  enqueue call sites (`role_service.go`, `role_editor.go`, `users_service.go`, `user_leave.go`, `auth_service.go`,
  `invitation_accept.go`), `internal/domain/users_service.go` (`Repos.Menus MenuQueueRepo`), `cmd/homelander/main.go`

**Interfaces:**
- Produces (SQL): `bot_menu_queue(user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, chat_id TEXT NOT NULL, not_before TEXT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0) STRICT`.
- Produces (domain):
  - `CommandHandler.InMenuFor(ctx context.Context, u User) bool`:
    polls → module on and (`Resident()` or `Can(polls.results.view)`); projects → module on and `SeesCabinet(u)`;
    vehicles → module on and (`Resident()` or `Can(vehicles.manage)`); services → the person has at least one action
    (`ModuleRuntime.ActionsFor(ctx, u.ID)` non-empty); metrics → `Can(audit.view)`; privacy → `Notifier != nil`;
  - `type ChatMenus interface{ SetChatMenu(ctx, chatID string, u User) error; DeleteChatMenu(ctx, chatID string) error }`
    (errors are `*SendError`);
  - `type MenuJob struct{ UserID int64; ChatID string; Attempts int }`;
  - `MenuQueueRepo`: `Enqueue(ctx, userIDs ...int64) error` (the user's Telegram chat; no channel → nothing; an
    existing row gets `not_before = now`, `attempts = 0`); `EnqueueAll(ctx) (int, error)` (every Telegram channel);
    `Due(ctx, now time.Time, limit int) ([]MenuJob, error)`; `Done(ctx, userID) error`;
    `Later(ctx, userID int64, notBefore time.Time) error` (attempts + 1);
  - `type MenuWorker struct{ R Repos; Now Clock; Menus ChatMenus; Log *slog.Logger }` with `Run(ctx)` (ticks every
    second, takes `Due(now, MenuPerSecond)`); constants `MenuPerSecond = 4`, `MenuMaxAttempts = 5`;
  - for each job: user active and holding a Telegram channel → `SetChatMenu`, else `DeleteChatMenu(job.ChatID)`;
    `SendRetry` → `Later(now + max(RetryAfter, 30s))`, dropped after `MenuMaxAttempts`; `SendChatGone` → `Done`.
- Produces (telegram): `func (b *Bot) SetChatMenu(ctx, chatID string, u domain.User) error`:
  `BotCommandScopeChat{ChatId}`, no language code, texts in `b.tr.Pick(u.Locale)`, items `/start`, `/cabinet`,
  `/rules` (when a default rules page exists), then routed commands with `InMenuFor(ctx, u)`;
  `func (b *Bot) DeleteChatMenu(ctx, chatID string) error`. `SetCommands` sets `AllPrivateChats` to `/start` only in
  every enabled language (groups unchanged).

- [ ] **Step 1: Write failing tests**
  - `TestDefaultMenuIsStartOnly` (telegram): every `SetMyCommands` with `BotCommandScopeAllPrivateChats` carries
    exactly `["start"]`.
  - `TestChatMenuForPerson`: a resident with polls on → `start, cabinet, polls` under `BotCommandScopeChat{ChatId: 42}`
    in the person's language; a holder of `audit.view` also gets `metrics`; `DeleteChatMenu("42")` deletes that scope.
  - `TestInMenuFor`: one case per handler above, including "active person with neither residency nor role sees no
    polls, projects or vehicles".
  - `TestMenuQueuedOnRightsChange`: assign a role, unassign it, add a residency, approve, disable, move out, erase,
    unlink, accept an invitation → each leaves the person's row in the queue with their chat id.
  - `TestMenuWorkerDeletesForClosedAccounts` (Review Focus 4): disable, then erase (channel gone) → worker calls
    `DeleteChatMenu` with the queued chat id and never `SetChatMenu`.
  - `TestMenuWorkerRateAndRetry`: 10 queued; one tick calls the fake at most 4 times; a `SendError{Kind: SendRetry,
    RetryAfter: 3s}` → row back with `not_before = now + 30s` (the floor), attempts 1; the fifth failure drops it.
  - `TestModuleToggleEnqueuesAll`: turning a module with commands on → `EnqueueAll` queues every linked person.
- [ ] **Step 2:** `go test ./internal/domain -run 'InMenuFor|MenuQueued|MenuWorker|ModuleToggleEnqueues' && go test ./internal/messenger/telegram -run 'DefaultMenu|ChatMenuFor'` → FAIL.
- [ ] **Step 3:** Implement. `main.go`: start `MenuWorker` with the bot as `ChatMenus`; after `SetCommands` at start,
  `EnqueueAll` once (so existing people get their menus after the upgrade); `refreshMenu` (rules, languages,
  modules) calls `SetCommands` then `EnqueueAll`. Enqueue inside the transaction of each change, before a channel is
  deleted.
- [ ] **Step 4:** Same commands → PASS; `make test`, `make lint` → PASS.
- [ ] **Step 5:** Commit `feat(roles): each person's bot menu shows only their commands`.

### Task 10: Docs, spec and screenshots

**Files:**
- Modify: `docs/guide/people.md`, `docs/uk/guide/people.md` ("Roles and permissions": the editor, sensitive
  permissions, role labels; "Inviting a person": link, lifetime, when a phone is needed, what happens on acceptance,
  activation without Telegram); `docs/guide/bot-commands.md` + uk (per-person menu); `docs/guide/cabinet.md` + uk
  (who sees which sections); other pages that mention "Add user" (`grep -rln -i 'add user\|додати користувача' docs`).
- Modify: the spec — §4 risk flag on `modules.manage` (D1), §6 the claim step and manual activation route, §8 D2
  and D3. Owner decisions recorded with the date.
- Modify: `scripts/screenshots.mjs` (new shots `admin-roles`, `admin-invite`); regenerate
  `docs/public/screenshots/{en,uk}/admin-roles-*.webp`, `admin-invite-*.webp`, `admin-users-*.webp`.

- [ ] **Step 1:** Write the pages in English and Ukrainian. Examples universal: no instance names, addresses or one
  country's numbers.
- [ ] **Step 2:** `make screenshots ONLY=admin-users,admin-roles,admin-invite`; check both themes and languages.
- [ ] **Step 3:** `npm run docs:build` → "build complete", no dead links.
- [ ] **Step 4:** Commit `docs(roles): role editor, invitations, per-person menus`.

**Not in this stage:** module permissions, MCP `roles` (stage 3); the full screenshot refresh and presentations
(issue #418, after stage 3).

---

## Shipping

- One PR for the stage, stacked on `feat/roles-stage-1` until #420 merges. Tasks 5–7 must land together (Task 7
  removes the old add-by-phone route the web used). Task 9 must not split: the default menu shrinks to `/start` only
  in the same change that gives people their own menus.
- Tasks 1–3 and 4 are independent of each other and of 5–9. Task 8 needs nothing from 5–7.
- Before merging: back up 22-24 as in stage 1; the migrations only add tables.

## Self-review notes

- **Spec coverage:** §3.1 role labels in the editor → Tasks 1, 3; §4 catalog groups, risk apart, implied greyed →
  Tasks 2, 3 (D1); §6 every table row, re-check, inviter message, #242, removal of `POST /admin/users` → Tasks 5–7;
  §7 panel, cabinet, bot per-chat → Tasks 8, 9 (`/me` and `roles.ts` done in stage 1); §8.1 editor rules, §8.4
  `riskPermissionAdded`, §8.5 menu scope deleted → Tasks 1, 9; §12 docs → Task 10.
- **Stage 1 ledger items:** `roles.manage` never `*` → Task 1; role delete removes holders and label first → Task 1;
  system role not editable → Task 1; vehicles search and owner suggestions → Task 4; `shadowSendKey` private text →
  Task 4; questionnaires-only menu gap → Task 8; label self-assignment → Task 4 (D3); residency self-grant and own
  application → Task 4; `modules.manage` risk → D1, Task 1; `riskPermissionAdded` from the editor → Task 1;
  `people.manage` strips a peer's roles via disable → D2, Task 4, for the owner to confirm.
- **Carried to stage 3:** `mayChange` refuses `Via == "mcp"` (agents only propose).
