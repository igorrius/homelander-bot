/**
 * Page names a published site may not use: they would take over an app or server route.
 * Keep in sync with ReservedPageNames in internal/domain/page.go (a test checks both).
 */
export const reservedPages: readonly string[] = [
  'admin', 'login', 'register', 'oauth', 'site', 'api', 'mcp', 'healthz', 'my',
  'assets', 'telegram', 'favicon', 'robots', 'sitemap', 'p', 'tg', 'c',
]

/**
 * Names of the app's own default pages (the Projects list at /projects, Documents at /documents): a new site page may not take one, but a
 * site that already publishes one keeps it and wins. Keep in sync with ModulePageNames in internal/domain/page.go.
 */
export const modulePages: readonly string[] = ['projects', 'documents']
