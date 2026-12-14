# Roles and access, stage 3: module permissions and the MCP `roles` scope — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a module declare its own permissions that administrators put into roles, tell the module what the
person who pressed holds, guard module actions by such a permission, and let an Administrator's AI agent read and
change roles under the `roles` scope without ever widening anyone's rights on its own.

**Architecture:**
- A module's permissions live only in its installed manifest (`permissions`); a role holds them as rows
  `module:<code>.<key>` in `role_permissions`, beside the core keys. The role editor's catalog is the core catalog
  plus the installed modules' declarations, computed on read. Install, upgrade, rollback and removal prune the rows a
  manifest no longer declares.
- The runtime adds `permissions` (the presser's keys among this module's own) and `resident` to button and action
  events, and checks an action's `permission` with `User.Can` where it checks `access` labels today.
- MCP gets the scope `roles` and seven tools. Reads and narrowing act directly through `RoleService` with an MCP
  actor, which the domain itself limits; widening (`role.save` on a role in use, `role.assign`) and deleting a held
  role become proposals of three new kinds that an applier with the kind's permission applies in the panel, under the
  same no-escalation rules as the panel.

**Tech Stack:** Go 1.27, SQLite (no migration in this stage), QuickJS module runtime (`internal/modrt`), MCP Go SDK,
React + Mantine, Vitest, `make test`, `make lint`.

**Spec:** `docs/superpowers/specs/2026-12-13-roles-and-access-design.md` (§9 Modules, §10 MCP, §8 Security, §12 stage
3, §13). ADR-0004. Issue #417.

**Stacks on stage 2 (PR #422, branch `feat/roles-stage-2`), not on today's main.** Execute after #422 merges; until
then branch from `feat/roles-stage-2`. Stage 2 provides `role_editor.go` (`RoleInput`, `RoleView`, `checkRole`,
`alertRisk`, `queueHolders`, `Create/Update/Delete/Views/Holders`), `invitation.go` (`RoleNeedsPhone`,
`OpenNamingRole`), `bot_menu.go` (`queueMenus`, `Menus.EnqueueAll`), `GET /admin/permissions`, `RoleEditor.tsx`,
`InviteModal.tsx`, `web/src/lib/permissions.ts` (`effective`), and the carried item: `RoleService.mayChange` must
refuse `Via == "mcp"` for giving roles (Task 6).

## Open questions for the owner

The plan is written on the recommended default of each; each is a small, local change to revert.

1. **`role_unassign` is direct (spec §10), and `role_get` shows holder counts.** An agent can learn whether a phone
   held a role by removing it and watching the count drop. The removal is real, audited with the agent's grant, and
   only Administrators connect agents (Q7). **Default: keep it direct, as the spec says** (Task 6, Task 8). The
   alternative is to make `role_unassign` a proposal too.
2. **A removed module that left no data has no 30-day record (#208), so nothing "hides" its permissions.**
   **Default: its permissions are taken from every role at removal, audited** (Task 3). A module that left data keeps
   them hidden until its data is deleted or kept, as the spec says. The alternative is to keep a removal record for
   every removed module that declared permissions.

## Builder decisions (spec §13, my calls)

- **D1 — hidden permissions survive edits.** A role keeps the `module:` keys of a removed module whose data waits,
  even when the editor or an agent saves the role without them (they are not in the catalog, so nobody can send
  them). Reinstalling the module brings them back for the keys it still declares.
- **D2 — "a role in use"** (spec §10: "a role that has holders") counts holders of any status **and** open
  invitations naming the role, since accepting one gives the widened role.
- **D3 — the agent never sees a `role.assign` preview or result.** The preview names the person found for the panel;
  `proposal_get` leaves it out for that kind, and the proposal never fails because of the phone. Its target is
  `role:<id>/assign:<16 hex of HMAC(app secret, phone)>`, so a second proposal for the same role and phone replaces
  the first and no phone is in audit targets.
- **D4 — `permission_catalog` names core permissions in English from the panel's own locale file**
  (`web/src/locales/en.json`, `admin.perm.<key>.name/.description`, embedded through `web.Locales()`), and module
  permissions from their manifest. No second copy of the names.
- **D5 — every module's button and action events gain `permissions` and `resident`.** A module without a
  `permissions` field gets `"permissions": []`; the fields are additive, and existing modules ignore them.
- **D6 — a module permission with `"risk": true` is risky everywhere a core one is**: the editor's sensitive block,
  the `riskPermissionAdded` alert, and the invitation phone rule.
- **D7 — menus follow module actions.** Installing, upgrading, rolling back or removing a module whose set of action
  guards changes queues every person's menu (`/services` may appear or go).

## Global Constraints

- **Security first.** When in doubt, refuse (`ErrForbidden`; HTTP 403 `permission_denied`; MCP tool error). Every
  check runs on the server; hiding a menu or a button is convenience only.
- **Single source of truth.** A module permission exists only while an installed (or removed-with-data) manifest
  declares it; no table copies the declarations. Core permission names live only in `web/src/locales/*.json`; module
  permission names only in the manifest. `resident` is `User.Resident()`, never a stored flag.
- **Universal examples.** No one country's places, phone numbers, institutions or currencies in docs, UI texts,
  guides or recipes. Use a barrier, a gate, a boiler room, `+<country code> …`.
- **Docs in English and Ukrainian** (`docs/…` and `docs/uk/…`), the MCP `module_guide` resource and the server
  instructions in English.
- **Never break** the housing stock, ownership and powers of attorney, poll and questionnaire eligibility.
- **Installed modules keep working unchanged after the upgrade** (on live instances: k7residents, a join cleaner,
  member tags, telemetry, outage modules). A manifest without `permissions` validates, installs, upgrades and runs
  exactly as before; `ModuleHash` of such a manifest is unchanged (every new manifest field is `omitempty`); actions
  guarded by `access` and every `access` settings field work as today.
- **Manifest `permissions`:** at most 20; `key` matches `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`, at most 32 characters,
  unique in the manifest; `name` required, per language, at most 60 characters; `description` optional, at most 300;
  `risk` boolean. Full key: `module:<code>.<key>`.
- **Actions:** exactly one of `access` (a settings field of type `access`) or `permission` (a key of the module's own
  `permissions`).
- **Events:** `permissions` lists the presser's keys among **this module's own** permissions, short form, manifest
  order; never a core key or another module's. Someone unregistered or not active: `[]` and `"resident": false`.
- **Administrator** holds every module permission now and later (`PermAll`); it is never created, changed, given or
  taken through MCP.
- **MCP `roles` scope:** never in `MCPDefaultScopes`, never pre-ticked on the consent screen even when the agent asks
  for it, granted only by an explicit tick of an Administrator. Agents act as Administrators only (owner Q7: no
  agents for other people now).
- **The agent never gets people:** no tool returns names, phones, ids or premises of people; `role_assign` always
  answers with a proposal and the same shape whether or not the phone is known; an unknown phone can only be
  rejected; proposals never create accounts.
- **No escalation through proposals:** applying re-checks spec §8 as the applier (`roles.assign` / `roles.manage`,
  coverage of every effective permission, nobody changes their own roles).
- **Alerts only:** `adminGranted`, `adminRemoved`, `riskPermissionAdded` (core or module risk, D6),
  `agentRoleProposal` (an agent's widening proposal: `role.save` on a role in use, `role.assign`). Everything else
  about roles is an audit entry (with `via`, `client`, `grant` for agents).
- **Texts in every shipped language:** bot `locales/{en,uk}.json`, panel `web/src/locales/{en,uk}.json`.
- `make test` and `make lint` pass after every task.
- Stage 3 merges to main after #422; stages 2 and 3 are then released together (the owner cuts the release).

## Review Focus

1. **An existing installed module after the upgrade.** A stored manifest without `permissions` (actions guarded by
   `access`) loads, keeps its hash, lists its actions to the same people and runs them; its events gain only
   `permissions: []` and `resident`. Tests: Task 1 (`TestManifestWithoutPermissionsUnchanged`), Task 4
   (`TestAccessActionUnchanged`).
2. **An agent probing phones.** `role_assign` for a known and an unknown phone: same answer shape, both proposals
   pending, `proposal_get` without preview or person, the unknown one never `failed`. Tests: Task 7
   (`TestRoleAssignProposalUnknownPhone`), Task 8 (`TestMCPRoleAssignSameAnswer`).
3. **A module removed and installed again** (same code, maybe a different author). Roles keep only the keys the new
   manifest declares, and the install preview says how many roles already hold each. Test: Task 3
   (`TestModuleReinstallKeepsDeclaredPermissions`).
4. **Saving a role that holds a removed module's permission.** The key survives the save (D1); an editor without it
   cannot change the role at all. Test: Task 2 (`TestRoleUpdateKeepsHiddenModulePermission`).
5. **Applying a role proposal as someone who would gain from it** (the person the phone names, an applier lacking
   an added permission, a proposal touching Administrator). Refused, proposal stays pending. Test: Task 7
   (`TestRoleProposalApplierRules`).

---

## File map

| File | Responsibility |
|---|---|
| `internal/domain/module_role_perms.go` (new) | `ModuleRolePermission`, key helpers, manifest checks, `ModulePermissionCatalog`, `RiskPermissions`, `pruneModulePerms` |
| `internal/domain/module_manifest.go`, `module_actions.go`, `module_diff.go`, `module_proposals.go` | manifest field, action guard, install diff and preview |
| `internal/domain/module_runtime.go`, `module_remove.go` | prune on install / remove / data deletion; menus when guards change |
| `internal/domain/module_messages.go`, `module_actions.go` | `permissions` and `resident` in events; actions by permission |
| `internal/domain/role_editor.go`, `invitation.go`, `invitation_accept.go` | module keys in roles, hidden keys kept, module risk |
| `internal/domain/role_service.go`, `role_agent.go` (new) | MCP limits, `InUse`, `NeedsApproval`, `UnassignByPhone` |
| `internal/domain/role_proposals.go` (new), `proposal.go`, `proposal_service.go`, `proposal_perms.go`, `access_alerts.go` | three proposal kinds, `Proposed` hook, agent alert |
| `internal/domain/mcp_scopes.go`, `mcp_auth_service.go`, `internal/httpapi/oauth.go` | scope `roles` |
| `internal/domain/permissions_locales.go` (new) | `LoadPermissionTexts` from the panel locales |
| `internal/mcpserver/role_tools.go` (new), `scopes.go`, `proposal_tools.go`, `server.go` | the tools, hidden previews, instructions |
| `internal/httpapi/admin_roles.go` | module entries in `GET /admin/permissions` |
| `web/src/pages/admin/RoleEditor.tsx`, `InstalledModulePage.tsx`, `ProposalPage.tsx`, `OAuthAuthorizePage.tsx`, `web/src/api/*.ts` | panel |
| `cmd/homelander/main.go` | wiring |
| docs (en + uk), `internal/mcpserver/module_guide.md` | docs |

---

### Task 1: Manifest `permissions` and actions guarded by a permission

**Files:**
- Create: `internal/domain/module_role_perms.go`, `internal/domain/module_role_perms_test.go`
- Modify: `internal/domain/module_manifest.go` (field + `Validate` calls `checkRolePermissions`),
  `internal/domain/module_actions.go` (`ModuleAction.Permission`, `checkActions`),
  `internal/domain/module_diff.go` (`ModulePermissions.RolePermissions`, action strings, `added`, `Empty`)

**Interfaces:**
- Produces:
  - `type ModuleRolePermission struct { Key string \`json:"key"\`; Name map[string]string \`json:"name"\`; Description map[string]string \`json:"description,omitempty"\`; Risk bool \`json:"risk,omitempty"\` }`;
  - `ModuleManifest.Permissions []ModuleRolePermission \`json:"permissions,omitempty"\``;
  - `ModuleAction.Access string \`json:"access,omitempty"\``, `ModuleAction.Permission string \`json:"permission,omitempty"\``;
  - `const ModulePermPrefix = "module:"`; `func ModulePermission(code, key string) Permission` (`"module:"+code+"."+key`);
    `func ParseModulePermission(p Permission) (code, key string, ok bool)` (splits at the first dot after the prefix; a
    module code has no dot);
  - `func (m *ModuleManifest) RolePermission(key string) (ModuleRolePermission, bool)`;
  - `ModulePermissions.RolePermissions []string \`json:"rolePermissions"\`` — `"key"` or `"key (risk)"`; an action
    reads `"name (access)"` as today or `"name (permission: key)"`.
- Validation codes: `permissions` `too_many` (> 20); `permissions.<i>.key` `invalid` / `duplicate`;
  `permissions.<i>.name` via `checkLocalized(…, 60, true)`; `permissions.<i>.description` via `checkLocalized(…, 300, false)`;
  action with both → `actions.<i>.permission` `access_and_permission`; with neither → `actions.<i>.access`
  `no_access_setting` (today's code); unknown permission → `actions.<i>.permission` `unknown_permission`.

- [ ] **Step 1: Write the failing tests** in `module_role_perms_test.go` (reuse `manifest(...)` from
  `module_runtime_test.go`):
  - `TestManifestPermissions`: a manifest `gate` with `[{key:"open", name:{en:"Open the barrier"}}, {key:"cameras.view", name:{en:"See the cameras"}, risk:true}]` → valid;
    keys `"Open"`, `"1open"`, `"open."`, 33 characters → `permissions.0.key: invalid`; the same key twice →
    `permissions.1.key: duplicate`; empty `name` → `permissions.0.name: required`; 21 entries → `permissions: too_many`.
  - `TestActionGuard`: action `open` with `permission:"open"` and no settings → valid; with `permission:"open"` and
    `access:"users"` (an access field exists) → `actions.0.permission: access_and_permission`; with neither →
    `actions.0.access: no_access_setting`; with `permission:"nope"` → `actions.0.permission: unknown_permission`.
  - `TestModulePermissionKey`: `ModulePermission("gate","cameras.view") == "module:gate.cameras.view"`;
    `ParseModulePermission` of it → `("gate","cameras.view",true)`; of `"feed.publish"` and `"module:gate"` → `ok == false`.
  - `TestManifestWithoutPermissionsUnchanged`: a manifest with one `access` action marshals with `"access":"users"` and
    without the substrings `"permissions"` and `"permission"`; `ModuleHash(m, src)` equals `ModuleHash` of the same
    manifest unmarshalled from its own JSON.
  - `TestDiffRolePermissions`: `permissionsOf` lists `["open", "cameras.view (risk)"]` and the action
    `"open (permission: open)"`; `added` against a version with only `open` → `RolePermissions == ["cameras.view (risk)"]`; `Empty()` false.
- [ ] **Step 2:** `go test ./internal/domain -run 'ManifestPermissions|ActionGuard|ModulePermissionKey|ManifestWithoutPermissions|DiffRolePermissions'` → FAIL.
- [ ] **Step 3:** Implement as the Interfaces block says. `ModuleRolePermission` keys are short; only
  `ModulePermission` builds the full form.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain -run 'Module'` → PASS (existing manifests and
  versions tests unchanged).
- [ ] **Step 5:** Commit `feat(modules): a module declares its own permissions; actions may need one`.

### Task 2: Module permissions in roles

**Files:**
- Modify: `internal/domain/module_role_perms.go`, `internal/domain/role_editor.go`, `internal/domain/invitation.go`,
  `internal/domain/invitation_accept.go`, `internal/domain/invitation_test.go`
- Test: `internal/domain/role_editor_test.go`

**Interfaces:**
- Consumes: Task 1 `ModulePermission`, `ParseModulePermission`, `ModuleManifest.Permissions`.
- Produces:
  - `type ModulePermissionInfo struct { Key Permission; Module string; ModuleName, Name, Description map[string]string; Risk bool }`;
  - `func ModulePermissionCatalog(ctx context.Context, r Repos) ([]ModulePermissionInfo, error)` — every installed
    module (on, off or paused), by module code, then manifest order;
  - `func RiskPermissions(ctx context.Context, r Repos) (PermSet, error)` — core risky keys plus module risky keys;
  - `func RoleNeedsPhone(r Role, risk PermSet) bool` (signature change; callers in `invitation.go` and
    `invitation_accept.go` load `RiskPermissions` once per call);
  - `checkRole(in RoleInput, modules PermSet) (RoleInput, error)` — accepts core catalog keys and keys in `modules`;
    output order: core catalog order, then `modules` keys in catalog order;
  - `alertRisk(ctx, name string, had, now []Permission, risk PermSet, a Actor) error`.

- [ ] **Step 1: Write the failing tests** (install a module with `moduleEnv`/`install` from `module_runtime_test.go`;
  roles with `mkRole`, users with `mkUser`, `holding`, `actor`):
  - `TestRoleEditorModulePermission`: `gate` installed with `open` and `cameras.view` (risk). An Administrator creates
    `{module:gate.open}` → ok, stored; `module:gate.nope`, `module:other.open` (not installed) → `permissions: invalid`;
    an editor with `{roles.manage, feed.publish}` creating `{module:gate.open}` → `ErrForbidden`; an editor whose
    role holds `{roles.manage, module:gate.open}` creating it → ok.
  - `TestModuleRiskPermissionAlert`: update adding `module:gate.cameras.view` → one `riskPermissionAdded` alert; adding
    `module:gate.open` → none.
  - `TestRoleUpdateKeepsHiddenModulePermission`: a role holding `feed.publish` and `module:gone.x` (inserted with
    `e.r.Roles.Create`; no module `gone` installed). An Administrator renames it and sends `[feed.publish, polls.manage]`
    → stored `[feed.publish, polls.manage, module:gone.x]`; sending `module:gone.x` → `permissions: invalid`; an
    editor with `{roles.manage, feed.publish, polls.manage}` updating it → `ErrForbidden` (they don't hold `module:gone.x`).
  - `TestRoleNeedsPhone` (existing, adapted): `RoleNeedsPhone(Role{Permissions: [module:gate.cameras.view]}, risk)` → true;
    with `module:gate.open` → false.
  - `TestInvitationModuleRiskNeedsPhone`: inviting to a role `{module:gate.cameras.view}` without a phone →
    `phone: required`.
- [ ] **Step 2:** `go test ./internal/domain -run 'RoleEditorModule|ModuleRiskPermission|KeepsHiddenModule|RoleNeedsPhone|InvitationModuleRisk'` → FAIL.
- [ ] **Step 3:** Implement. `Create` and `Update` load `ModulePermissionCatalog` into a `PermSet` for `checkRole`.
  `Update` appends to the cleaned input every key of the stored role that is a `module:` key absent from that set
  (D1), before the coverage check and the write.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain` → PASS.
- [ ] **Step 5:** Commit `feat(roles): roles hold module permissions; risky ones alert and need a phone`.

### Task 3: Module lifecycle keeps roles in step with the manifest

**Files:**
- Modify: `internal/domain/module_role_perms.go`, `internal/domain/module_runtime.go` (`install`),
  `internal/domain/module_remove.go` (`Remove`, `KeepData`, `DeleteData`), `internal/domain/module_proposals.go`
  (`ModuleInstallPreview`)
- Test: `internal/domain/module_role_perms_test.go`

**Interfaces:**
- Consumes: Task 1 keys; stage 2 `queueMenus`, `RoleRepo.List/Update`, `Users.List(UserFilter{RoleKey})`,
  `ActRoleUpdated`, `RoleTarget`.
- Produces:
  - `func pruneModulePerms(ctx context.Context, r Repos, now Clock, code string, keep []string, a Actor, reason string) error`
    — removes from every role the `module:<code>.*` keys whose short key is not in `keep` (nil: all); per changed role
    one `role.updated` audit entry `{"role", "name", "removed": [full keys], "reason"}` and the holders' menus queued;
  - `const StripModuleUpgrade = "module_upgrade"`, `StripModuleRemoved = "module_removed"`;
  - `type ModulePermissionPreview struct { Key string; Name, Description map[string]string; Risk bool; Roles int }`
    (JSON camelCase), `ModuleInstallPreview.RolePermissions []ModulePermissionPreview \`json:"rolePermissions"\``
    (`Roles` = how many roles hold the full key now).
- Rules: `install` (install, upgrade, rollback, reinstall) prunes to the new manifest's keys with
  `StripModuleUpgrade`, inside its transaction. `Remove` prunes all with `StripModuleRemoved` only when no removal
  record is written (open question 2). `KeepData` and `DeleteData` (so also `pruneRemoved`) prune all with
  `StripModuleRemoved`.

- [ ] **Step 1: Write the failing tests:**
  - `TestModuleUpgradeDropsPermission`: v1.0.0 declares `open`, `cameras.view`; role `R` `{feed.publish, module:gate.open, module:gate.cameras.view}`
    held by `H`; install v1.1.0 declaring `open` → `R` = `{feed.publish, module:gate.open}`; one `role.updated` with
    `removed: ["module:gate.cameras.view"]`, `reason: module_upgrade`; `H` is in the menu queue. Rolling back to v1.0.0
    removes nothing more; rolling forward again from a version without `open` removes `open`.
  - `TestModuleRemoveWithoutDataDropsPermissions`: module with no data; `Remove` → `R` loses its `module:gate.*` keys,
    `reason: module_removed`.
  - `TestModuleReinstallKeepsDeclaredPermissions`: module with data (`gate.state` value); `Remove` → `R` keeps both
    keys; its install preview for a new draft declaring only `open` shows `rolePermissions` `[{key:"open", roles:1}]`;
    installing it → `R` keeps `module:gate.open` only.
  - `TestModuleDataGoneDropsPermissions`: after `Remove` with data, `DeleteData` → keys gone; another module, `KeepData`
    → keys gone.
  - `TestManifestWithoutPermissionsTouchesNoRole`: install and upgrade a module without `permissions` → no
    `role.updated` entry, no menu queued.
- [ ] **Step 2:** `go test ./internal/domain -run 'ModuleUpgradeDrops|ModuleRemoveWithout|ModuleReinstall|ModuleDataGone|TouchesNoRole'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain` → PASS.
- [ ] **Step 5:** Commit `feat(modules): roles lose a module's permissions when its manifest drops them`.

### Task 4: Events carry the presser's rights; actions guarded by a permission

**Files:**
- Modify: `internal/domain/module_messages.go` (`OnButton`), `internal/domain/module_actions.go` (`ActionsFor`,
  `RunAction`), `internal/domain/module_runtime.go` and `module_remove.go` (D7)
- Test: `internal/domain/module_actions_test.go`, `internal/domain/module_messages_test.go`,
  `internal/domain/module_actions_bot_test.go`

**Interfaces:**
- Consumes: Task 1 `ModuleAction.Permission`, `ModulePermission`; `User.Can`, `User.Resident`.
- Produces:
  - `func (r *ModuleRuntime) presserRights(ctx context.Context, m InstalledModule, userID int64) (perms []string, resident bool, err error)`
    — `[]string{}` (never nil) and false for 0, an unknown or a not active user;
  - `func (r *ModuleRuntime) mayRun(ctx context.Context, m InstalledModule, a ModuleAction, u User) (bool, error)` —
    `permission`: `u.Can(ModulePermission(m.Code, a.Permission))`; `access`: today's label check (active only);
  - button payload `{data, user, premises?, permissions, resident}`; action payload
    `{action, user, surface, request, premises?, permissions, resident}`;
  - D7: `install` and `Remove` call `r.R.Menus.EnqueueAll` (when `Menus` is set) if the list of
    `name + guard` of the module's actions differs before and after.

- [ ] **Step 1: Write the failing tests:**
  - `TestButtonEventCarriesRights`: `gate` declares `open`, `cameras.view`, listens to `button`; role `{module:gate.open}`
    held by `H` without a premise; a resident `Res` with no role; an Administrator `A`. Their presses queue events whose
    payloads hold `permissions` `["open"]` / `[]` / `["open","cameras.view"]` and `resident` `false` / `true` / per
    their premises; an unregistered presser → `"user": null, "permissions": [], "resident": false`; a disabled `H` →
    `[]`. A module without `permissions` gets `"permissions": []`.
  - `TestActionByPermission`: action `open` with `permission: "open"`; `ActionsFor(H)` lists it and `RunAction(H)` runs
    with payload `permissions: ["open"]`; `ActionsFor(Res)` doesn't list it and `RunAction(Res)` →
    `ErrActionForbidden`, audited `forbidden`; `A` sees and runs it; switched off (`ActionsOff`) → unavailable for all.
  - `TestAccessActionUnchanged`: in the same module an `access`-guarded action is listed exactly to the label holders,
    not to `H` and not to `A` without the label.
  - `TestServicesMenuForPermissionHolder` (bot): `InMenuFor(H)` true, `InMenuFor(Res)` false.
  - `TestMenusQueuedWhenActionsChange`: installing a module with an action queues every linked person; upgrading
    without a change to its actions queues nobody.
- [ ] **Step 2:** `go test ./internal/domain -run 'ButtonEventCarriesRights|ActionByPermission|AccessActionUnchanged|ServicesMenuForPermission|MenusQueuedWhenActions'` → FAIL.
- [ ] **Step 3:** Implement. `ActionsFor` loads the user once and no longer returns early when the person has no
  labels. `RunAction` checks `mayRun` where it checks `HasAccess` today.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain ./internal/httpapi` → PASS (`/me/actions` unchanged).
- [ ] **Step 5:** Commit `feat(modules): events say what the presser may do; actions by permission`.

### Task 5: Module permissions in the panel

**Files:**
- Modify: `internal/httpapi/admin_roles.go` (`listPermissions`), `internal/httpapi/admin_roles_test.go`,
  `web/src/api/types.ts`, `web/src/api/installedModules.ts`, `web/src/pages/admin/RoleEditor.tsx`,
  `web/src/pages/admin/InstalledModulePage.tsx`, `web/src/pages/admin/ProposalPage.tsx` (module install block),
  `web/src/locales/{en,uk}.json`
- Test: `web/src/pages/admin/RolesPage.test.tsx`, `InstalledModulePage.test.tsx`, `ProposalsPage.test.tsx`,
  `InviteModal.test.tsx`

**Interfaces:**
- Consumes: Task 2 `ModulePermissionCatalog`; Task 3 `ModuleInstallPreview.RolePermissions`.
- Produces: `GET /api/v1/admin/permissions` (route and permission `staff` unchanged; golden file unchanged) appends,
  after the core keys, `{key, group: "module", risk, implies: [], module, moduleName, name, description}` per module
  permission. Web: `PermissionDef` gains `group: … | 'module'` and optional `module`, `moduleName`, `name`,
  `description` (`Record<string, string>`); `ModuleAction.access?: string`, `permission?: string`; manifest
  `permissions?: { key; name; description?; risk? }[]`.

- [ ] **Step 1: Write the failing tests:**
  - Go `TestPermissionCatalogEndpointModules`: with `gate` installed, the answer is the 29 core entries, then
    `module:gate.open` (`group: "module"`, `module: "gate"`, `name.en: "Open the barrier"`, `risk: false`), then
    `module:gate.cameras.view` (`risk: true`).
  - RoleEditor: below the four core groups one block per module titled with its name in the viewer's language,
    holding its non-risky permissions; the "Sensitive permissions" block also holds `«Gate»: See the cameras`; a
    module permission the viewer lacks is disabled; saving sends the ticked module keys.
  - InstalledModulePage: an action with `permission: "open"` reads "Who may use it: roles with «Open the barrier»" and,
    for a viewer with `roles.manage`, links to `/admin/roles`; an `access` action reads as today.
  - ProposalPage module install: lists "Permissions for roles": each name, a risk badge on the risky one, and "Roles
    that already hold it: 1" when `roles > 0`.
  - InviteModal: a role holding only `module:gate.cameras.view` makes the phone required.
- [ ] **Step 2:** `go test ./internal/httpapi -run PermissionCatalog && (cd web && npx vitest run src/pages/admin)` → FAIL.
- [ ] **Step 3:** Implement. The editor names a core permission from `admin.perm.<key>` as today and a module one
  from `name`/`description` with `pickText`.
- [ ] **Step 4:** Same command → PASS; `make lint` → PASS.
- [ ] **Step 5:** Commit `feat(roles): module permissions in the role editor and the module pages`.

### Task 6: What an agent may do to roles directly

**Files:**
- Create: `internal/domain/role_agent.go`, `internal/domain/role_agent_test.go`
- Modify: `internal/domain/role_service.go` (`mayChange`, fields), `internal/domain/role_editor.go` (`Update`, `Delete`)

**Interfaces:**
- Consumes: stage 2 `RoleService`, `checkRole`, `Invitations.OpenNamingRole`, `CountHolders`; Task 2 `checkRole` signature.
- Produces:
  - `RoleService.Region string`, `RoleService.Secret []byte` (wired in Task 8);
  - `mayChange(ctx, a Actor, target User, role Role, widen bool) error` — first:
    `if a.Via == ViaMCP && (widen || role.Key == RoleKeyAdmin) { return ErrForbidden }` (`Assign` passes `true`,
    `Unassign` `false`);
  - `func (s *RoleService) InUse(ctx context.Context, id int64) (bool, error)` — holders of any status or open
    invitations naming it (D2);
  - `func (s *RoleService) NeedsApproval(ctx context.Context, id int64, in RoleInput) (bool, error)` — the cleaned
    input's effective set is not covered by the stored role's effective set, and `InUse`;
  - `Update`: an MCP actor for whom `NeedsApproval` is true → `ErrForbidden`; `Delete`: an MCP actor on a role with
    holders of any status → `ErrForbidden`; `Create` unchanged (direct for agents, spec §10);
  - `func (s *RoleService) UnassignByPhone(ctx context.Context, phone string, roleID int64, a Actor) error` — phone via
    `NormalizePhone(phone, s.Region)` (`ValidationError{"phone": "invalid"}`); the role must exist and, for an MCP
    actor, not be Administrator (`ErrForbidden`), both before any person lookup; no person, an erased one or one not
    holding the role → `nil` with nothing written; otherwise `Unassign`.

- [ ] **Step 1: Write the failing tests** (`agent(u) Actor` helper: `UserID`, `Via: ViaMCP`, `Client: "agent"`, `GrantID: 7`):
  - `TestAgentNeverGivesRoles`: an Administrator's agent `Assign` of `news` → `ErrForbidden`, no row; `Unassign` of
    `news` from a holder → ok, the `role.unassigned` details carry `via: "mcp"`, `client`, `grant: 7`; `Unassign` of
    Administrator from another Administrator → `ErrForbidden`.
  - `TestAgentRoleEditRules`: agent `Create {feed.publish}` → ok; `Update` removing a permission from a held role → ok;
    adding one to a held role → `ErrForbidden`; adding to a role nobody holds → ok; adding to a role nobody holds but an
    open invitation names → `ErrForbidden`; renaming a held role without new permissions → ok; `Delete` of a held role
    (holder disabled counts) → `ErrForbidden`; of an unheld role → ok.
  - `TestNeedsApproval`: table over (held / unheld / invited) × (wider / narrower / same set with a new name /
    `polls.results.view` added to a role holding `polls.manage`, which implies it → not wider).
  - `TestUnassignByPhone`: unknown phone → nil, no audit entry; a person not holding the role → nil; a holder → role
    gone; `"12"` → `phone: invalid`; an unknown role id → `ErrNotFound`.
  - Existing `TestAssignNoEscalation`, `TestNoSelfChange` still pass with panel actors.
- [ ] **Step 2:** `go test ./internal/domain -run 'AgentNeverGives|AgentRoleEdit|NeedsApproval|UnassignByPhone|AssignNoEscalation|NoSelfChange'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain` → PASS.
- [ ] **Step 5:** Commit `feat(roles): agents narrow roles directly and never widen them`.

### Task 7: Role proposals

**Files:**
- Create: `internal/domain/role_proposals.go`, `internal/domain/role_proposals_test.go`
- Modify: `internal/domain/proposal.go` (`ProposalKind.Proposed`), `internal/domain/proposal_service.go` (`Propose`
  calls it), `internal/domain/proposal_perms.go`, `internal/domain/proposal_perms_test.go`,
  `internal/domain/access_alerts.go`, `locales/{en,uk}.json`

**Interfaces:**
- Consumes: Task 6 `RoleService` (`Update`, `Delete`, `Assign`, `Region`, `Secret`); `HashSecret`, `MaskPhone`,
  `Users.GetByPhone`, `Residencies.ListByUser`.
- Produces:
  - `const ProposalRoleSave = "role.save"`, `ProposalRoleDelete = "role.delete"`, `ProposalRoleAssign = "role.assign"`;
    in `proposalPerms`: save and delete → `PermRolesManage`, assign → `PermRolesAssign`;
  - payloads: `RoleSavePayload{RoleID int64 \`json:"role_id"\`; Name, Description string; Permissions []Permission}`,
    `RoleDeletePayload{RoleID}`, `RoleAssignPayload{RoleID; Phone string}` (E.164, normalized by the caller);
  - previews: `RoleSavePreview{RoleID; Name, OldName, Description string; Added, Removed, Risky []Permission; Holders, Invitations int}`,
    `RoleDeletePreview{RoleID; Name string; Holders, Invitations int}`,
    `RoleAssignPreview{RoleID; RoleName string; Permissions []Permission; Phone string /* MaskPhone */; Person *RoleAssignPerson}`,
    `RoleAssignPerson{ID int64; Name string; Status UserStatus; Premises []RoleAssignPremise{HouseID int64; Number string; Type PremiseType}}`
    (JSON camelCase);
  - `func RoleProposalKinds(s *RoleService, tr *i18n.Bundle) map[string]ProposalKind`;
  - `func (s *RoleService) AssignTarget(roleID int64, phone string) string` — `RoleTarget(roleID) + "/assign:" + hex(HashSecret(s.Secret, "role-assign:"+phone))[:16]`;
    save and delete use `RoleTarget(roleID)`;
  - `func ProposalHidesPreview(kind string) bool` — true for `role.assign` only;
  - `ProposalKind.Proposed func(ctx context.Context, p Proposal, a Actor) error` — optional, run inside `Propose`'s
    transaction after the proposal is stored;
  - `const AlertAgentRoleProposal = "agentRoleProposal"`; bot keys `bot.access.agentRoleProposal` ("{{.By}}'s AI agent
    proposes wider rights: {{.Subject}}"), `proposal.summary.role_save`, `.role_delete`, `.role_assign` ("Give the role
    «{{role}}» to {{phone}}", phone masked).
- Rules:
  - every `Check` refuses Administrator (`ErrForbidden`) and a missing role (`ErrNotFound`); `role.assign`'s `Check`
    never fails because of the phone: no person or an erased one → `Person: nil`; its summary names only the role and
    the masked phone;
  - `Apply` runs the stage 2 methods as the applier (a panel actor): `role.save` → `Update`, `role.delete` → `Delete`,
    `role.assign` → `GetByPhone` (none or erased → `ErrConflict`, the proposal stays pending) then `Assign`, result
    `{"role": key, "assigned": true}` (no user id);
  - `Proposed` for `role.save` and `role.assign` calls `s.Alerts.Tell(ctx, AlertAgentRoleProposal, p.Summary, a)`.

- [ ] **Step 1: Write the failing tests** (a `ProposalService` with `RoleProposalKinds`; agent actor from Task 6):
  - `TestRoleAssignProposalUnknownPhone`: proposing for an unknown phone and for a known one gives two pending
    proposals whose summaries differ only in the masked digits and never hold a name; the unknown one's preview has
    `person: null`; `Recheck` keeps it pending; `Apply` → `ErrConflict`, still pending; `Reject` → rejected.
  - `TestRoleProposalApplierRules`: the person the phone names applying it → `ErrForbidden` (self); an applier with
    `{roles.assign}` and not the role's permissions → `ErrForbidden`; an applier with only `roles.manage` → `ErrNotFound`;
    an Administrator → assigned, `role.assigned` audited with the applier as actor and no `via`. `role.save` adding
    `polls.manage`, applied by `{roles.manage, feed.publish}` → `ErrForbidden`; by an Administrator → role widened.
    A proposal naming the Administrator role → `ErrForbidden` at `Propose`.
  - `TestRoleAssignTarget`: two proposals for the same role and phone → the first superseded; another phone → both
    pending; the target holds no digit of the phone.
  - `TestAgentRoleProposalAlert`: `role.save` widening and `role.assign` each send one `agentRoleProposal` to every
    active Administrator; `role.delete` sends none.
  - `TestRoleDeleteProposal`: preview counts holders and open invitations; applied → role gone, holders' roles
    unassigned with `reason: role_deleted`.
  - `TestEveryProposalKindHasPermission` (existing) covers the three kinds.
- [ ] **Step 2:** `go test ./internal/domain -run 'RoleAssignProposal|RoleProposalApplier|RoleAssignTarget|AgentRoleProposalAlert|RoleDeleteProposal|EveryProposalKind'` → FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Same command → PASS; `go test ./internal/domain` → PASS; `go test ./cmd/homelander -run Locale` → PASS.
- [ ] **Step 5:** Commit `feat(roles): agents propose wider rights; the applier's rights decide`.

### Task 8: The MCP `roles` scope and tools

**Files:**
- Create: `internal/domain/permissions_locales.go`, `internal/mcpserver/role_tools.go`,
  `internal/mcpserver/role_tools_test.go`
- Modify: `internal/domain/mcp_scopes.go`, `internal/domain/mcp_scopes_test.go`, `internal/domain/mcp_auth_service.go`
  (`Approve`), `internal/httpapi/oauth.go` (`authorizeInfo`), `internal/httpapi/oauth_test.go`,
  `internal/mcpserver/scopes.go` (`toolScopes`, `scopeWords`), `internal/mcpserver/proposal_tools.go`
  (`toProposal`), `internal/mcpserver/server.go` (`Deps.Roles`, `Deps.PermissionTexts`, `addRoles`, `instructions`),
  `cmd/homelander/main.go`, `web/src/locales/{en,uk}.json` (`oauth.scope.roles`)

**Interfaces:**
- Consumes: Tasks 2, 6, 7.
- Produces:
  - `const ScopeRoles = "roles"`, placed in `MCPScopes` after `modules`; not in `MCPDefaultScopes`; `ParseScopes`
    drops it (so a requested `roles` is never granted by itself); `Approve` takes it only from `req.Granted` and
    refuses it (`ErrForbidden`) unless `u.IsAdministrator()`; `authorizeInfo` always puts `roles` in `offered`, never
    in `scopes`;
  - `type PermissionText struct{ Name, Description string }`;
    `func LoadPermissionTexts(web fs.FS, locale string) (map[Permission]PermissionText, error)` (reads
    `admin.perm.<key>.name/.description`; main loads `"en"` from `web.Locales()`);
  - `Deps.Roles *domain.RoleService`, `Deps.PermissionTexts map[domain.Permission]domain.PermissionText`; tools only
    when `Roles != nil`; `scopeWords[ScopeRoles] = "see and change roles"`;
  - tools, all `ScopeRoles`:
    - `role_list` → `{roles: [{id, key, name, description, system, permissions, holders}]}` (holders = active count);
    - `role_get {id}` → one of them;
    - `permission_catalog` → `{permissions: [{key, group, risk, implies, name, description, module?}]}`; module names
      in English, else the first language in sorted order;
    - `role_save {id?, name, description?, permissions, note?}` → `{role?, proposal?}`: no id → `Create`;
      `NeedsApproval` → proposal `role.save` on `RoleTarget(id)`; else `Update`;
    - `role_delete {id, note?}` → `{deleted, proposal?}`: holders (any status) → proposal `role.delete`; else `Delete`;
    - `role_assign {phone, role_id, note?}` → `{proposal}` always (`NormalizePhone` with `Roles.Region`; an invalid
      phone is an input error);
    - `role_unassign {phone, role_id}` → `{done: true, note: "If a person with this phone held the role, they no longer do."}`
      via `UnassignByPhone`;
    - any of them on Administrator → `plainError("the Administrator role is never changed through an agent; an Administrator does it in the panel")`;
  - `toProposal`: when `domain.ProposalHidesPreview(p.Kind)`, `Preview` and `Result` stay empty;
  - `instructions`: one bullet: roles are read with `role_list`, `role_get`, `permission_catalog`; creating, renaming
    and narrowing a role and taking a role from a phone the admin gives happen at once; adding permissions to a role
    in use, deleting a held role and giving a role are proposals; you never see people; Administrator is never
    changed;
  - `main.go`: `roles := &domain.RoleService{R, Now, Alerts, DefaultLocale, Region: cfg.DefaultPhoneRegion, Secret: cfg.AppSecret}`
    used by `httpapi.API.Roles`, `RoleProposalKinds(roles, tr)` and `mcpserver.Deps.Roles`.

- [ ] **Step 1: Write the failing tests:**
  - domain `TestParseScopes` (extend): `"read roles"` → `[read]`; `TestMCPScopesConsent`: an Administrator ticking
    `roles` (`Granted`) → granted; `Granted` with `roles` for a user without Administrator → `ErrForbidden`.
  - httpapi `TestOAuthScopes` (extend): `scope=read roles` → `scopes` `["read"]`, `offered` contains `roles`.
  - `TestMCPRolesScope`: without the scope no `role_*` tool is listed and a call answers `insufficient_scope`;
    `TestMCPEveryToolHasAScope` passes.
  - `TestMCPRoleReads`: `role_list` shows `holders: 1` for a held role; the whole response body contains neither the
    holder's phone, name nor id; `permission_catalog` holds `people.view` with its English panel name and
    `module:gate.open` with `module: "gate"`.
  - `TestMCPRoleSave`: create → `role` set; narrowing a held role → `role`; widening a held role → `proposal` with
    `admin_url`, role unchanged; widening an unheld one → `role`.
  - `TestMCPRoleAssignSameAnswer`: for a known and an unknown phone the two answers have the same keys and status
    `pending`; `proposal_get` of each has no `preview`, no `result`, and neither body contains the known person's name.
  - `TestMCPRoleUnassign`: unknown phone and holder give the same text; the holder loses the role; `role_unassign`,
    `role_save`, `role_delete`, `role_assign` on Administrator → the Administrator error.
  - `TestLoadPermissionTexts`: every catalog key has a non-empty English name and description.
- [ ] **Step 2:** `go test ./internal/domain -run 'ParseScopes|MCPScopesConsent|LoadPermissionTexts' && go test ./internal/httpapi -run OAuthScopes && go test ./internal/mcpserver` → FAIL.
- [ ] **Step 3:** Implement; add the consent label `oauth.scope.roles` (en, uk: "See and change roles; giving
  roles and wider rights wait for an administrator").
- [ ] **Step 4:** Same command → PASS; `make test` → PASS.
- [ ] **Step 5:** Commit `feat(mcp): roles scope: read roles, narrow them, propose wider rights`.

### Task 9: Role proposals in the panel

**Files:**
- Modify: `web/src/pages/admin/ProposalPage.tsx`, `web/src/api/types.ts`, `web/src/locales/{en,uk}.json`
- Test: `web/src/pages/admin/ProposalsPage.test.tsx`

**Interfaces:**
- Consumes: Task 7 previews (`RoleSavePreview`, `RoleDeletePreview`, `RoleAssignPreview`); Task 5 catalog with
  module names; stage 2 `roleName`.

- [ ] **Step 1: Write the failing tests:**
  - `role.save`: shows the old and new name, "Adds" and "Removes" lists with permission names (core from locales,
    module from the catalog), a warning when `risky` is not empty, and "People who hold it: 2".
  - `role.delete`: "People who hold it lose it: 2", "Open invitations revoked: 1".
  - `role.assign` with a person: role name, masked phone, the person's name linking to `/admin/users/<id>` and their
    premises; **Apply** enabled. With `person: null`: "Nobody has this phone. Reject the proposal; to bring a new
    person in, send an invitation." and **Apply** disabled.
- [ ] **Step 2:** `cd web && npx vitest run src/pages/admin/ProposalsPage.test.tsx` → FAIL.
- [ ] **Step 3:** Implement three blocks beside the existing kinds.
- [ ] **Step 4:** Same command → PASS; `make lint` → PASS.
- [ ] **Step 5:** Commit `feat(roles): role proposals in the panel`.

### Task 10: Docs

**Files:**
- Modify (each with its `docs/uk/…` twin): `docs/guide/people.md` (Roles: module permissions, agents and roles,
  alerts), `docs/mcp.md` (Permissions table row `roles`, Proposals list, a "Roles" section), `docs/guide/modules.md`
  (installed modules: permissions, actions for roles, what removal does to roles),
  `docs/guide/build-a-module.md` (resident actions row: label access or a module permission),
  `docs/guide/module-playbook.md` (new recipe), `internal/mcpserver/module_guide.md` (English only).

- [ ] **Step 1: people.md.** Module permissions appear in the editor under the module's name; risky ones in the
  sensitive block; an Administrator holds them all; updating a module that drops one takes it from roles (audited);
  removing a module hides them with its data for 30 days. Agents and roles: what is direct, what is a proposal, who
  applies, that agents never see people. Alerts: add the risky module permission and the agent's proposal.
- [ ] **Step 2: mcp.md.** `roles` in the permissions table ("never ticked by default; only an Administrator ticks
  it"); the seven tools; the proposals list gains "adding permissions to a role in use", "deleting a role someone
  holds", "giving a role"; a note that "any admin can decide" now reads "whoever holds the permission the change
  needs".
- [ ] **Step 3: module_guide.md.** Manifest: `permissions` (format and limits from Global Constraints) and an action's
  `permission` (exactly one of `access` or `permission`); Events table: `button` and `action:<name>` payloads gain
  `permissions` and `resident`, with what an empty list means; Testing: a `button` test event may carry
  `permissions` and `resident`. State that `permissions` never lists core or other modules' keys, and that a module
  must still check `permissions` itself for anything it does on a `button` press.
- [ ] **Step 4: module-playbook.md — recipe "Staff-only controls" (`#staff-controls`).** A module declares
  `boiler.reset` (risk) and `boiler.view`; its `reset` action needs `boiler.reset`; its status message's buttons
  answer `msg.reply` with details only when the press event's `permissions` include `boiler.view`. Steps: install,
  put the permissions into a role in **Residents → Roles**, give the role. Universal wording, no real places or
  numbers.
- [ ] **Step 5:** `npm run docs:build` → "build complete", no dead links; `go test ./internal/mcpserver` → PASS.
- [ ] **Step 6:** Commit `docs(roles): module permissions and the roles scope for agents`.

**Not in this stage:** agents for people who are not Administrators (owner Q7); people search for agents; the full
screenshot refresh and presentations (issue #418).

---

## Shipping

- One PR for the stage, opened after #422 merges (or stacked on `feat/roles-stage-2` until then). Tasks 1–4 are the
  module side; 6–8 the MCP side; 5 and 9 the panel; 10 last.
- Before merging: check on a copy of a live database (back up first) that every installed module loads with an
  unchanged hash (`module_get` / panel versions) and its actions list the same people.
- No migration: permissions are rows in stage 1's `role_permissions`.

## Self-review notes

- **Spec coverage:** §9 manifest field, key format, install shows permissions, dropped version removes (audited),
  removal hides for 30 days → Tasks 1, 3 (open question 2); events `permissions` + `resident` → Task 4; action
  `permission`, exactly one, shown only to who may run → Tasks 1, 4, 5; editor under module name → Task 5. §10 scope
  never default, admin only → Task 8; `role_list`, `role_get` counts, `permission_catalog` → Task 8; `role_save` /
  `role_delete` direct or proposal → Tasks 6, 8; `role_assign` always a proposal, never tells → Tasks 7, 8 (D3);
  `role_unassign` direct, audited → Tasks 6, 8 (open question 1); Administrator refused → Tasks 6–8; applier
  re-check → Task 7; audit with grant → Task 6. §8.4 alerts (module risk, `agentRoleProposal`) → Tasks 2, 7. §12 docs
  incl. playbook recipe → Task 10. Stage 2 carried item (`mayChange` refuses MCP) → Task 6.
- **Types:** `ModulePermission`/`ParseModulePermission` (Task 1) used in 2–5; `checkRole(in, modules)` (Task 2) used
  by `NeedsApproval` (Task 6); `RoleService.Region/Secret` (Task 6) wired in Task 8; `ProposalHidesPreview` (Task 7)
  used in Task 8.
