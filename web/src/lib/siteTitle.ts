/**
 * The title the browser tab shows at path: a published site page's own <title> where that page shows,
 * else the community's name; '' keeps the one index.html came with.
 */
export function siteTitle(path: string, pageTitles: Record<string, string> | undefined, pages: string[], name: string): string {
  const p = path.replace(/\/+$/, '') || '/'
  if (pages.includes(p)) return pageTitles?.[p] || name
  return name
}
