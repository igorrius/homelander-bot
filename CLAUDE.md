# Rules for agents

- **Back button.** When you change or add functionality, check how the phone's back button behaves there: on the
  community's site, in the cabinet and in the admin panel, in the installed app. Back must return to the previous screen
  and must not close the app from an inner one. The rule is described in `web/src/lib/appHistory.ts` (menus are tabs, links
  inside pages are steps), `closeOnBack.ts` (dialogs) and `oneWindow.ts` (links to our own files). Run `make back`, and add
  a check to `scripts/back-check.mjs` for a new kind of screen or link.
