# Roles and access, stage 1: foundation — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the user flags `is_resident`, `is_admin` and `is_operator` with roles (sets of permissions) and a
computed resident, and put a named permission on every admin route and staff action. Administrators should notice
nothing.

**Architecture:**
- A core permission catalog in `domain`, and roles stored in SQLite (`roles`, `role_permissions`, `user_roles`).
- Each user is loaded with their roles, their effective permission set and a residency flag. The flag is computed
  by the query, never stored.
- One `User.Can(p)` check, used by an HTTP route table that names a permission per route, and by every domain call
  site. Phones are masked by one helper keyed on `people.contacts`.

**Tech Stack:** Go 1.27, SQLite (modernc, SQL migrations in `internal/storage/sqlite/migrations`), React + Mantine
(web), Vitest, `make test`, `make lint`.

**Spec:** `docs/superpowers/specs/2026-12-13-roles-and-access-design.md` (§3–§5, §8, §11, §12 stage 1). ADR-0004.

**Later plans:**
- Stage 2: the roles UI, invitations, and menus by permission (bot per-chat menus).
- Stage 3: module permissions and MCP `roles`.

Each is written when this one lands, against the interfaces it produces.

## Global Constraints

- Administrator role key: `admin`; system role; holds every permission now and later (sentinel `*`).
- Permission keys exactly as spec §4 table; `staff` = pseudo-permission "holds any role", never shown in an editor.
- Implied permissions (spec §4): every `*.manage` implies the reads of its area. In addition:
  - `polls.manage` implies `polls.results.view`;
  - `people.manage`, `applications.review` and `roles.assign` imply `people.view`;
  - `privacy.manage` implies `people.contacts`.
- Resident = `Status == active` and at least one row in `residencies`. Never stored.
- No escalation (spec §8.1): assign only roles whose every effective permission the actor holds; nobody changes their
  own roles; the last active Administrator can't lose the role or be disabled (`ErrLastAdmin`).
- First administrator (`Source == bootstrap`) keeps today's protection (`ErrFirstAdmin`): no disable, erase, move
  out, Administrator removal or unlink. No recovery on sign-in.
- Alerts only: `adminGranted` (exists), `adminRemoved` (new), `riskPermissionAdded` (new, used from stage 2).
  `operatorGranted` is removed.
- Audit actions: `role.assigned`, `role.unassigned` (details `{"role": key}`); migration entries
  `migration.operator_role`, `migration.resident_without_residency`, `migration.residency_closed`.
- Masked phone format = `domain.MaskPhone` (`resident_list.go:137`); a nameless person shown without
  `people.contacts` is `#<id>`.
- Docs in English and Ukrainian (`docs/`, `docs/uk/`). Examples stay universal, not tied to one country.
- One release with stages 2 and 3: this stage merges to main but needs no release of its own.

## Review Focus

1. **A role is taken away mid-session.** The next request must answer 403. Permissions load with the user on every
   request (`Authenticate` → `Users.Get`) and are never cached in the session. Test in Task 5.
2. **A manager who also lives in the building.** They hold a role and a residency. They vote for their premise, see
   the panel parts of the role, and count once in reports. Test in Task 6.
3. **The last Administrator is closed through a side door.** Moving out, erasing or disabling them must hit
   `ErrLastAdmin` / `ErrFirstAdmin` as `Unassign` does. Test in Task 4.
4. **Migration on a pending applicant.** `pending_approval` with `is_resident = 1` and residencies must keep its
   residencies; only `is_resident = 0` *with* residencies loses them. Test in Task 2.
5. **A phone leaks through a nested DTO.** For example, the owner inside a vehicle call, or an appeal's author. The
   masking table test walks every admin `GET` route body, not only the people endpoints. Test in Task 7.

---

### Task 1: Permission catalog

**Files:**
- Create: `internal/domain/permissions.go`
- Test: `internal/domain/permissions_test.go`

**Interfaces:**
- Produces:
  - `type Permission string`;
  - constants `PermPeopleView … PermIntegrationsManage`, plus `PermStaff Permission = "staff"` and
    `PermAll Permission = "*"`;
  - `type PermissionDef struct{ Key Permission; Group string; Risk bool; Implies []Permission }`;
  - `var PermissionCatalog []PermissionDef`, in the spec §4 order;
  - `type PermSet map[Permission]bool`;
  - `func EffectivePerms(granted []Permission) PermSet`. It is closed under `Implies`. `PermAll` stays a single
    sentinel and is not expanded;
  - `func (s PermSet) Has(p Permission) bool`. True when `s[PermAll]` or `s[p]`;
  - `func (s PermSet) Covers(other PermSet) bool`. Every key of `other` is `Has` in `s`;
  - `func KnownPermission(p Permission) bool`.

- [ ] **Step 1: Write failing tests**
  - `TestCatalogKeysUniqueAndKnown`: there are 29 keys and no duplicates; `KnownPermission` is true for every
    catalog key, for `PermStaff` and for `PermAll`, and false for `"nope"`.
  - `TestRiskFlags`: exactly these five are risky: `people.contacts`, `people.erase`, `roles.assign`,
    `roles.manage`, `integrations.manage`. Spec §4 also marks `privacy.manage` ⚠, which makes six.
  - `TestEffectiveImplies`:
    - `EffectivePerms([polls.manage]).Has(polls.results.view)`;
    - `EffectivePerms([privacy.manage]).Has(people.contacts)`;
    - `!EffectivePerms([feed.publish]).Has(people.view)`.
  - `TestAllSentinel`: `PermSet{PermAll: true}.Has(PermPeopleErase)`, and
    `PermSet{PermAll: true}.Covers(EffectivePerms(all catalog keys))`.
- [ ] **Step 2:** `go test ./internal/domain -run 'Catalog|Risk|Effective|AllSentinel'` → FAIL (undefined).
- [ ] **Step 3:** Implement in `permissions.go`. Fix the `TestRiskFlags` count to the six of spec §4. `Group`
  values are `people`, `communication`, `work`, `system`.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit `feat(roles): permission catalog with implied reads`.

### Task 2: Migration `0071_roles.sql`

**Files:**
- Create: `internal/storage/sqlite/migrations/0071_roles.sql` (use the next free number if 0071 is taken)
- Test: `internal/storage/sqlite/migrate_roles_test.go` (pattern: `migrate_property_test.go`)

**Interfaces:**
- Produces these tables:
  - `roles(id INTEGER PK, key TEXT UNIQUE NOT NULL, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', system INTEGER NOT NULL DEFAULT 0, created_at, updated_at) STRICT`;
  - `role_permissions(role_id REFERENCES roles ON DELETE CASCADE, permission TEXT NOT NULL, PRIMARY KEY(role_id, permission)) STRICT`;
  - `user_roles(user_id REFERENCES users, role_id REFERENCES roles, granted_by INTEGER, granted_at TEXT NOT NULL, PRIMARY KEY(user_id, role_id)) STRICT`.
- Also `labels.role_id INTEGER REFERENCES roles(id)` with a unique partial index, as for `residency_status_id`.
- Columns dropped: `users.is_resident`, `users.is_admin`, `users.is_operator`.

- [ ] **Step 1: Write the failing test** `TestMigrateRoles`. Build the database at version 0070, insert these
  fixtures, then migrate to latest:
  - A: `is_admin = 1`;
  - B: `is_operator = 1`;
  - C: `is_resident = 1` with no residency;
  - D: `is_resident = 0` with one residency;
  - E: `pending_approval`, `is_resident = 1`, with a residency;
  - F: an ordinary resident with a residency.

  Assert:
  - the role `admin` exists with `system = 1` and one row `role_permissions(admin, '*')`;
  - A holds `admin`;
  - a role `operator` exists, B holds it, and its permissions equal the operator set below;
  - one `audit_log` row `migration.operator_role` with target `user:<B>`;
  - C keeps no residencies, and there is one `migration.resident_without_residency` audit row;
  - D has 0 residencies, and there is one `migration.residency_closed` row with details
    `{"premise":…, "status":…}`;
  - E and F keep their residencies;
  - `PRAGMA table_info(users)` no longer lists the three columns.
- [ ] **Step 2:** `go test ./internal/storage/sqlite -run TestMigrateRoles` → FAIL.
- [ ] **Step 3:** Write the SQL.
  - The operator role's permissions mirror today's `roles.go`: `people.view`, `people.manage`,
    `applications.review`, `property.manage`, `chats.manage`, `feed.publish`, `polls.manage`,
    `questionnaires.manage`, `projects.manage`, `vehicles.manage`, `pages.manage`, `penalties.manage`,
    `reports.view`, `invite.send`.
  - Create the operator role only `WHERE EXISTS (SELECT 1 FROM users WHERE is_operator = 1)`.
  - Audit `at` uses `strftime('%Y-%m-%dT%H:%M:%fZ','now')`, in the format of the other migrations.
  - Drop the columns last, after any index that names them. Grep migrations for `is_admin` and `is_resident`
    indexes.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/storage/sqlite -run TestMigrate` → PASS.
- [ ] **Step 5:** Commit `feat(roles): migration to roles, computed residents`.

### Task 3: Roles repository and user loading

**Files:**
- Create: `internal/domain/role.go` (types, repo interface), `internal/storage/sqlite/roles.go`
- Modify:
  - `internal/domain/user.go`: drop `IsResident`, `IsAdmin` and `IsOperator`; add `Roles []RoleRef`,
    `Perms PermSet` and `HasResidency bool`;
  - in `UserFilter`: replace `IsAdmin`/`IsOperator`/`Staff`/`IsResident` with `RoleKey string`,
    `HasRole bool`, `Resident *bool` and `Permission Permission`.
- Modify: `internal/storage/sqlite/users.go`, `internal/storage/sqlite/repos.go`, `internal/domain/repos.go` (add `Roles RoleRepo`)
- Test: `internal/storage/sqlite/roles_test.go`, `internal/storage/sqlite/users_test.go`

**Interfaces:**
- Produces:
  - `type RoleRef struct{ ID int64; Key, Name string; System bool }`;
  - `type Role struct{ ID int64; Key, Name, Description string; System bool; Permissions []Permission; CreatedAt, UpdatedAt time.Time }`;
  - `const RoleKeyAdmin = "admin"`;
  - `type RoleRepo interface`, with these methods:
    - `Get(ctx, id) (Role, error)`;
    - `GetByKey(ctx, key) (Role, error)`;
    - `List(ctx) ([]Role, error)`;
    - `Create(ctx, *Role) error`;
    - `Update(ctx, *Role) error`;
    - `Delete(ctx, id) error`;
    - `Assign(ctx, userID, roleID int64, by *int64) error` (idempotent);
    - `Unassign(ctx, userID, roleID int64) error`;
    - `CountHolders(ctx, roleID int64, activeOnly bool) (int, error)`.
  - `Users.Get`, `GetByPhone` and `List` fill:
    - `Roles`;
    - `Perms = EffectivePerms(union of role permissions)`;
    - `HasResidency = EXISTS(residencies)`.

    Each is one query per user with `LEFT JOIN`/`json_group_array`, not N+1 per role.
  - `Users.Create` inserts `user_roles` for each `u.Roles[i]`, resolved by `Key` when `ID == 0`. `Update` never
    touches roles.
  - `CountActiveAdmins` counts active holders of `admin`.

- [ ] **Step 1: Failing tests**
  - `TestRolesCRUDAndAssign`: create role `manager` with `[feed.publish, polls.results.view]`; assign it to U;
    `Users.Get(U)`:
    - `.Roles` holds `manager`;
    - `.Perms.Has(feed.publish)`;
    - `.Perms.Has(polls.results.view)`;
    - `!Perms.Has(people.view)`.

    Unassign it, and `Perms` is empty.
  - `TestUserHasResidency`: a user with one residency → `HasResidency`; without one → not.
  - `TestUserListFilters`, replacing the old `check("admins"…)` / `check("residents"…)` table in `users_test.go`:
    - `RoleKey: "admin"` returns 1;
    - `Resident: ptr(true)` returns the users with residencies and active status;
    - `Permission: penalties.manage` returns holders through any role, Administrator included.
  - `TestCreateWithAdminRole`: `Create(&User{Roles: []RoleRef{{Key: "admin"}}})`, then `Get(...).Perms.Has(PermAll)`.
- [ ] **Step 2:** `go test ./internal/storage/sqlite -run 'Roles|HasResidency|ListFilters|CreateWithAdmin'` → FAIL.
- [ ] **Step 3:** Implement. This breaks compilation across the repo, and that is intended: Tasks 4–6 fix the call
  sites. Keep `go vet ./internal/storage/...` building by finishing the sqlite package here.
- [ ] **Step 4:** The same test command → PASS. (Other packages compile again after Task 6.)
- [ ] **Step 5:** Commit `feat(roles): role repository, users load roles and residency`.

### Task 4: User checks and the role service

**Files:**
- Modify: `internal/domain/user.go`:
  - remove `Staff`, `ActiveStaff`, `Role` and `RoleAdmin`/`RoleOperator`;
  - add `func (u User) Can(p Permission) bool`;
  - add `func (u User) Resident() bool`;
  - add `func (u User) HasRole() bool`;
  - add `func (u User) IsAdministrator() bool` (active and holds `admin`);
  - `MCPEnabled() = IsMCP && IsAdministrator()`.
- Create: `internal/domain/role_service.go`, `internal/domain/role_labels.go` (pattern: `status_labels.go`)
- Modify: `internal/domain/access_alerts.go` (add `AlertAdminRemoved`, `AlertRiskPermission`; delete `AlertOperatorGranted`), `internal/domain/users_service.go` (`guardStaff` → `guardTarget`; drop `IsAdmin`/`IsOperator`/`IsResident` from `UserPatch` and `NewUser`), `internal/domain/user_leave.go`
- Test: `internal/domain/role_service_test.go`

**Interfaces:**
- Consumes: Task 3 `RoleRepo`, and the `User` fields `Roles`, `Perms` and `HasResidency`.
- Produces:
  - `type RoleService struct{ R Repos; Now Clock; Alerts *AccessAlerts; DefaultLocale func(ctx) string }`;
  - `func (s *RoleService) Assign(ctx, userID, roleID int64, a Actor) error`;
  - `func (s *RoleService) Unassign(ctx, userID, roleID int64, a Actor) error`;
  - `func (s *RoleService) StripAll(ctx, u User, a Actor, reason string) error`. Callers are disable, move out and
    erase. It runs inside their transaction;
  - `func SyncRoleLabels(ctx, r Repos, now Clock, locale string, a Actor) error`;
  - errors reused: `ErrForbidden`, `ErrLastAdmin`, `ErrFirstAdmin`.

- [ ] **Step 1: Failing tests** in `role_service_test.go`, with `newEnv` and `admin`/`manager` fixtures:
  - `TestAssignNoEscalation`: an actor with `roles.assign` + `feed.publish` can't assign a role holding
    `polls.manage` (`ErrForbidden`), but can assign a role holding only `feed.publish`.
  - `TestAssignAdministratorOnlyByAdministrator`: a non-Administrator actor holding every catalog permission gets
    `ErrForbidden` assigning `admin`.
  - `TestNoSelfChange`: an Administrator assigning or unassigning any role on themselves → `ErrForbidden`.
  - `TestUnassignLastAdmin` → `ErrLastAdmin`. `TestUnassignFirstAdmin` (`Source = bootstrap`) → `ErrFirstAdmin`.
  - `TestAdminAlerts`: assign `admin` → one `adminGranted` alert; unassign → one `adminRemoved`; assign `manager`
    → no alert, one audit row `role.assigned` with details `{"role":"manager"}`.
  - `TestGuardTarget`:
    - a `people.manage` holder can't `Update` or `Disable` an Administrator (`ErrForbidden`);
    - they can disable a plain resident.
  - `TestDisableStripsRoles`: disabling a manager removes `user_roles` rows, with a `role.unassigned` audit and
    reason `disabled`. Moving out and erasing do the same.
  - `TestMoveOutLastAdmin` (Review Focus 3) → `ErrLastAdmin`, and nothing changes.
  - `TestRoleLabelFollowsHolders`: after `SyncRoleLabels`, the `manager` role's label hangs on exactly its holders.
    Its name equals the role name.
- [ ] **Step 2:** `go test ./internal/domain -run 'Assign|NoSelf|Unassign|AdminAlerts|GuardTarget|Strips|MoveOutLast|RoleLabel'` → FAIL.
- [ ] **Step 3:** Implement.
  - `guardTarget(actor, target)`: the actor's `Perms.Covers(target.Perms)`, and the target is not the actor for role
    changes.
  - Call `StripAll` from `closeAccount`, `MoveOut` and `Erase`. Erase still refuses a person with roles
    ("must lose their role first", unchanged). `StripAll` then runs only from disable and move out.
  - `SyncRoleLabels` runs after `Assign`, `Unassign` and `StripAll`, and at startup next to `SyncStatusLabels`.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit `feat(roles): role service with no-escalation rules and role labels`.

### Task 5: Admin routes name their permission

**Files:**
- Modify: `internal/httpapi/admin.go` and every `register*` helper it calls. The route values become
  `adminRoute{perm domain.Permission; fn http.HandlerFunc}`.
- Modify: `internal/httpapi/auth.go`: add `func RequirePermission(p domain.Permission, h http.Handler) http.Handler`;
  delete `RequireAdmin` and `RequireStaff`.
- Delete: `internal/httpapi/roles.go`, `internal/httpapi/roles_test.go`
- Modify: `internal/httpapi/public.go` `me`, and `dto.go` `userDTO`:
  - `/me` returns `permissions []string` (effective set; `["*"]` for Administrator), `resident bool` and
    `roles [{id,key,name}]`;
  - drop `isResident`, `isAdmin` and `isOperator` from every DTO;
  - admin user DTOs carry `roles` and `resident`.
- Create: `internal/httpapi/admin_routes_test.go`, `internal/httpapi/testdata/admin_route_permissions.txt`
- Add endpoints:
  - `POST /api/v1/admin/users/{id}/roles` with body `{roleId}` (`roles.assign`);
  - `DELETE /api/v1/admin/users/{id}/roles/{roleId}` (`roles.assign`);
  - `GET /api/v1/admin/roles` (`staff`). Stage 2 builds the editor on these.

**Interfaces:**
- Consumes: Task 4 `RoleService`, `User.Can`.
- Produces: `func AdminRoutePermissions(api API) map[string]domain.Permission`, the table the tests read. Stage 2
  reuses it.

- [ ] **Step 1: Failing tests**
  - `TestEveryAdminRouteHasKnownPermission`: every value is `KnownPermission` and not `PermAll`.
  - `TestAdminRoutePermissionsGolden`: compares the sorted lines `METHOD path → perm` with the golden file;
    `-update` rewrites it.
  - `TestNoRoleGets403Everywhere`: an active resident without a role gets 403 on every route (path params filled
    with `1`).
  - `TestRoleSeesExactlyItsRoutes`, table-driven over the catalog. For each permission P, a user holding a role
    `{P}` never gets 403 on routes whose permission is in `EffectivePerms([P])` or is `staff`, and always gets 403
    on the others.
  - `TestAdministratorSeesAll`: no 403 anywhere.
  - `TestRoleRemovedMidSession` (Review Focus 1): sign in as a manager, `GET /admin/feed/posts` → 200; unassign →
    the same request → 403.
- [ ] **Step 2:** `go test ./internal/httpapi -run 'AdminRoute|NoRole|RoleSees|AdministratorSees|MidSession'` → FAIL.
- [ ] **Step 3:** Map each route.
  - Start from the areas of spec §5.2, and from today's `operatorReads` mapped to `staff`.
  - `adminOnly` entries map to `people.erase`, or to `privacy.manage` for the CSV exports.
  - Section settings take the section's own permission.
  - `mcp-grants` and `service-accounts` → `integrations.manage`; `audit` and metrics → `audit.view`.
  - Write the golden file with `-update` and review it line by line before committing: it is the access table.
- [ ] **Step 4:** Same command → PASS.
- [ ] **Step 5:** Commit `feat(roles): every admin route names its permission`.

### Task 6: Domain call sites

**Files:** the spec §5.3 table, verbatim. These include:
- `poll_service.go`, `questionnaire_service.go`, `questionnaire_notify.go`, `data_service.go`, `vehicle_call.go`;
- `project_service.go`, `project_perms.go`, `project_contributions.go`;
- `chat_service.go`, `penalty_service.go`, `penalty_appeal.go`, `vehicle_notify.go`;
- `report_cards.go`, `report_library.go`, `report_cards_bot.go`, `poll_report.go`, `poll_bot.go`;
- `questionnaire_files.go`, `simple_page_read.go`, `health_bot.go`;
- `user_leave.go`, `module_members.go`, `privacy_export.go`, `notices.go`, `auth_service.go`;
- `oauth.go`, `mcp_auth_service.go`.

Also update the test helpers that set the old flags: 49 test files. Replace `IsAdmin = true` with
`Roles = []RoleRef{{Key: RoleKeyAdmin}}`, and `IsResident: true` with a residency made through the package's
helper.

**Interfaces:**
- Consumes: `Can`, `Resident`, `HasRole`, `IsAdministrator`, `UserFilter{Resident, Permission, RoleKey}`.

- [ ] **Step 1: Failing tests**, one per behaviour change, in the existing test files of each service:
  - `TestPollEligibilityNeedsResidencyOnly`: an active user with an allowed residency votes. There is no flag to
    set any more.
  - `TestManagerWhoLives` (Review Focus 2): a user with residency + role `{feed.publish}`:
    - votes once for their premise;
    - `CanReadResidents`;
    - `feed.publish` passes;
    - `polls.manage` is refused.
  - `TestReportCardsByKind`: a holder of `polls.results.view` gets the poll card in the bot and does not get the
    ownership register. A holder of `property.manage` gets the register.
  - `TestAppealsGoToPenaltyManagers`: an appeal notice reaches the holders of `penalties.manage` and not a holder of
    `feed.publish`.
  - `TestHealthNeedsAuditView`.
- [ ] **Step 2:** `go test ./internal/domain -run 'EligibilityNeedsResidency|ManagerWhoLives|ReportCardsByKind|AppealsGo|HealthNeeds'` → FAIL.
- [ ] **Step 3:** Change each call site as in spec §5.3. Then:
  - `grep -rn 'Staff()\|IsAdmin\|IsResident\|IsOperator' internal` must return nothing, apart from the
    `MCPEnabled` doc comment;
  - `NoticeToAdmins` resolves through `UserFilter{RoleKey: "admin"}`;
  - bootstrap (`auth_service.go:344`) creates the user with `Roles: []RoleRef{{Key: RoleKeyAdmin}}`.
- [ ] **Step 4:** `make test` → PASS; `make lint` → clean (see the memory note: build CI's golangci-lint v2.15.0
  with Go 1.27.3 if the preinstalled one refuses).
- [ ] **Step 5:** Commit `refactor(roles): domain checks name their permission`.

### Task 7: Contacts masked without `people.contacts`

**Files:**
- Create: `internal/domain/contacts.go`: `func ContactsFor(viewer User, phone, username string) (string, string)`
  and `func DisplayName(viewer User, u User) string`, which falls back to `#<id>` when the viewer can't see the
  phone.
- Modify: every admin DTO builder that sets a phone or username. Find them with
  `grep -rn 'Phone\|Username' internal/httpapi/*.go | grep -v _test`. Also modify the bot's staff notices in
  `domain` (application notices, appeals, escalations, report cards).
- Test: `internal/httpapi/contacts_mask_test.go`, `internal/domain/contacts_test.go`

**Interfaces:**
- Consumes: Task 5 `AdminRoutePermissions`.

- [ ] **Step 1: Failing tests**
  - `TestContactsFor`: the viewer holds `people.contacts`, so values are unchanged. Without it, the phone is
    `MaskPhone(phone)` and the username `""`.
  - `TestNoPhoneLeaksWithoutContacts` (Review Focus 5):
    - seed fixtures in every area, with phone `+380501234567` and username `leaky_user`;
    - for each `GET` route R, sign in a user holding exactly `{perm(R)}` (or a role `{feed.publish}` for `staff`
      routes);
    - fail if the body contains `501234567` or `leaky_user`.
  - `TestBotStaffNoticeMasked`: the application notice to a `applications.review` holder without
    `people.contacts` shows the masked phone.
- [ ] **Step 2:** `go test ./internal/httpapi -run NoPhoneLeaks` and `go test ./internal/domain -run 'ContactsFor|StaffNoticeMasked'` → FAIL.
- [ ] **Step 3:** Route every phone and username through `ContactsFor` or `DisplayName` with the request's user.
  Exports stay under `privacy.manage`, which implies the permission.
- [ ] **Step 4:** Same commands → PASS.
- [ ] **Step 5:** Commit `feat(roles): mask contacts for staff without people.contacts`.

### Task 8: Web follows `/me` permissions

**Files:**
- Delete: `web/src/lib/roles.ts`
- Create: `web/src/lib/permissions.ts`:
  - `type Permission` (string union of the catalog keys plus `'staff'`);
  - `function can(me: Me | undefined, p: Permission): boolean` (`'*'` matches all);
  - `function useCan(p: Permission): boolean`;
  - `const pagePermission: Record<string, Permission>`. It maps each `/admin/...` page to the permission of its
    main `GET` route, the same values as the golden file.
- Modify the 28 files that read `isAdmin`/`isOperator`/`isResident`. These include:
  - `AdminLayout.tsx` (sidebar shows only pages the user `can`);
  - `UserSummary.tsx` (the role picker becomes an "Administrator" switch calling the Task 5 endpoints; the
    "Resident" checkbox goes, and residency is shown from `resident`);
  - `AddUserModal.tsx` (phone, names and an Administrator switch; invitations replace it in stage 2);
  - `SiteHeader.tsx`, `LoginPage.tsx` (panel link when `can(me,'staff')`);
  - `UsersPage.tsx` filters (role and resident).
- Modify `web/src/api/types.ts` to match the DTOs of Task 5.
- Test: `web/src/lib/permissions.test.ts`; update the existing page tests that set `isAdmin`.

- [ ] **Step 1: Failing tests**
  - `permissions.test.ts`:
    - `can({permissions:['*']}, 'people.erase')`;
    - `!can({permissions:['feed.publish']}, 'people.view')`;
    - `can({permissions:['feed.publish','staff']}, 'staff')`.
  - `AdminLayout.test.tsx`: a user with `['feed.publish','staff']` sees "News" and not "Backups".
- [ ] **Step 2:** `cd web && npx vitest run src/lib/permissions.test.ts src/pages/admin/AdminLayout.test.tsx` → FAIL.
- [ ] **Step 3:** Implement.
  - `grep -rn 'isAdmin\|isOperator\|isResident\|operatorMayOpen\|roleOf' web/src` returns nothing.
  - Texts go in `web/src/locales/en.json` and `uk.json`.
- [ ] **Step 4:** `cd web && npm test` → PASS. The known timeouts of `PollReport`, `ProjectReport` and
  `CommunityReports` in cloud containers pass in CI. `npm run lint` → clean.
- [ ] **Step 5:** Commit `feat(roles): web reads permissions from /me`.

### Task 9: Docs and screenshots

**Files:**
- Modify: `docs/guide/people.md` and `docs/uk/guide/people.md`. Replace the "Operators" section with "Roles and
  permissions": what Administrator is, that role editing and invitations come in the next update, and that phones
  need `people.contacts`.
- Modify: other `docs/` and `docs/uk/` pages that mention operators or the Resident checkbox. Today these are
  `docs/guide/index.md`, `chats.md`, `build-a-module.md`, `module-playbook.md` and `docs/uk/mcp.md`. Step 1 finds
  the current list.
- Regenerate: `docs/public/screenshots/{en,uk}/admin-users-*.webp` and `admin-overview-*.webp`. These show the role
  picker and the role-gated menu.

- [ ] **Step 1:** `grep -rln -i 'operator\|оператор\|isResident' docs --include=*.md` lists every page to change.
- [ ] **Step 2:** Edit them. The examples stay universal, with no instance names or addresses.
- [ ] **Step 3:** `make screenshots ONLY=admin-users,admin-overview`. Use `ONLY=`, because a full run breaks on
  main at `admin-stock-entrances`. Check that both themes and both languages changed.
- [ ] **Step 4:** `npm run docs:build` → "build complete", no dead links.
- [ ] **Step 5:** Commit `docs(roles): roles replace operators`.

**Not in this stage:**
- The full screenshot refresh, the repo presentation deck (`docs/public/presentation/`, `docs/public/uk/presentation/`)
  and the admins' presentation happen once, after stage 3. Stage 2 changes the same screens again with the role
  editor, invitations and menus.
- That work is its own issue in the epic.

---

## Self-review notes

- **Spec coverage:**
  - §3 → Tasks 2–4;
  - §4 → Task 1;
  - §5.1 → Tasks 3–4;
  - §5.2 → Task 5;
  - §5.3 → Tasks 4 and 6;
  - §5.4 → Task 7;
  - §8 → Task 4. The risk alert is defined here and fires from stage 2's editor;
  - §11 → Task 2.
  - §6, §7, §9 and §10 belong to stages 2 and 3 by spec §12.
- **Known breakage window:** Tasks 3–6 don't compile alone outside the sqlite package. Execute them on one branch
  and merge as one PR after Task 6. Tasks 7–9 can follow as separate PRs.
