# Projects: admins manage everything in the admin panel (#107)

> Owner's decision (2026-12-03): an admin manages everything about every project in the admin panel, whether or
> not they are on the team. The team (residents with Money / Work / Project ticks) keeps working in the cabinet.
> Before step 3, so step 3's screens appear in both places.

**Today:** the admin panel's project page has list / create / team / publish / delete / reopen and "Manage in the
cabinet"; the cabinet's My projects lists every project for an admin and its To confirm tab holds the projects
without a Money member.

## Calls

1. **Admin routes for every management action.** The cabinet's management handlers are registered a second time
   under `/api/v1/admin/projects/...` (same handler functions, behind `RequireAdmin` like every admin route):
   `PATCH {id}`, cover upload / delete, stages, contributions (list, one with history, record, edit, confirm,
   reject, cancel), `options`, `premises`, `queue`. No handler is written twice.
2. **The cabinet acts on the person as a resident and team member.** Every cabinet project route sees the user
   through `domain.CabinetUser(u)`: admin rights dropped, an admin counted as a resident (so they still see
   published projects). The permission check stays in `ProjectAccess.Can`; nothing else decides. So in the cabinet
   an admin who is not in a team sees a project as a resident does (no Manage, no management view, drafts 404, not
   in My projects); one in a team gets exactly their ticks. A write through a cabinet route by an admin without
   ticks is refused — the admin panel is where admins act. Exception: `GET /projects/{id}/cover` keeps full rights,
   because the admin panel shows the same cover URL for drafts.
3. **Two queues.** The cabinet's To confirm (`GET /projects/queue`): the projects of the person's Money ticks, not
   finished. The admin panel's To confirm (`GET /admin/projects/queue`): every project with the collection on and
   no active Money member (the #137 rule), finished ones included. An admin with a Money tick confirms that
   project in the cabinet, or from its admin page.
4. **Bot link.** The "To confirm" link in a new "I contributed" message goes to the admin panel's To confirm when
   the message goes to admins (no Money member), to the cabinet's otherwise.
5. **Admin project page** = header with draft/status, the admin's own card (publish, reopen, delete, View in the
   cabinet when published), the shared management blocks with full rights, then the team editor. The projects
   list gets a **To confirm** tab with the count.

## Web

- Shared management in `web/src/components/projects/`: `ProjectManage.tsx` (the blocks from the cabinet's
  manage page), `ContributionsBlock.tsx` (list, record, decisions, history, `QueueList`), `ContributionStateBadge`.
- `ProjectsPlace` context (`'cabinet' | 'admin'`, default cabinet) in `api/projects.ts` picks the API base, the
  cache key of the project and the links (`/my/projects/:id/manage` vs `/admin/modules/projects/:id`). A change
  stores the answer under its own place's key and invalidates the other place's, so the two views never mix.
- Cabinet: `ProjectCard` loses "as admin"; `QueueList` loses the admin note; tabs follow the answers (team only).

## Tests

- httpapi: an admin not in the team does every management action through the admin routes (patch, cover, stage
  add / patch / delete, record, edit, confirm, reject, cancel, list, history, options, premises); the same admin
  gets resident rights through the cabinet (Manage false, drafts 404, writes refused, `mine` empty,
  `managesAny` false, cabinet queue empty); an admin in a team gets their ticks; admin queue = no-Money projects;
  team routes unchanged.
- domain: `CabinetUser`; queue split.
- web: admin page shows management blocks and no "Manage in the cabinet", saves through `/admin/projects/...`;
  admin To confirm tab; cabinet: admin without team gets no tabs / Manage.
- Layout: `admin-project-manage` (with money), `admin-project-manage-nomoney`, `admin-projects-queue`.

## Docs

- Design §8, §10, §15 (owner's decision), §2 goal 1.
- Guide `projects.md` (EN + UK): who manages where; cabinet page (EN + UK): My projects / To confirm are the team's.
