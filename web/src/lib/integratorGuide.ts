import type { TFunction } from 'i18next'
import { pickText } from '../api/installedModules'
import type { ServiceHook } from '../api/serviceAccounts'

/** A value of a schema type, for an example body when the module gives none. */
function sample(type: string): unknown {
  const t = type.replace(/\?$/, '')
  if (t.endsWith('[]')) return [sample(t.slice(0, -2))]
  switch (t) {
    case 'string': return 'text'
    case 'number': return 0
    case 'bool': return true
    case 'time': return '2026-01-01T12:00:00Z'
    default: return {}
  }
}

/** The body to show: the module's own example, else one made from the schema's required fields. */
export function exampleBody(h: ServiceHook): unknown {
  if (h.example !== undefined && h.example !== null) return h.example
  return Object.fromEntries(Object.entries(h.schema).filter(([, t]) => !t.endsWith('?')).map(([k, t]) => [k, sample(t)]))
}

/**
 * Instructions, in Markdown, for whoever connects a system to the given
 * webhooks (often with an AI model): where to post, with which token, what to
 * send and what the answers mean. Without a token it says where to put it.
 */
export function integratorGuide(o: {
  t: TFunction
  lang: string
  origin: string
  account: string
  hooks: ServiceHook[]
  hooksPath: string
  openapiPath: string
  token?: string
}): string {
  const { t, lang, origin } = o
  const token = o.token ?? t('admin.services.guide.tokenPlaceholder')
  const out: string[] = [
    `# ${t('admin.services.guide.title', { name: o.account })}`,
    '',
    t('admin.services.guide.intro'),
    '',
    `- ${t('admin.services.guide.token')}: \`${token}\``,
    `- ${t('admin.services.guide.openapi')}: ${origin}${o.openapiPath}`,
    '',
    '```sh',
    `curl -H "Authorization: Bearer ${token}" ${origin}${o.openapiPath}`,
    '```',
  ]
  for (const h of o.hooks) {
    const url = `${origin}${o.hooksPath}${h.module}/${h.hook}`
    const body = JSON.stringify(exampleBody(h), null, 2)
    out.push('', `## ${pickText(h.moduleName, lang) || h.module} › ${h.hook}`, '')
    const desc = pickText(h.description, lang)
    if (desc) out.push(desc, '')
    out.push(`POST ${url}`, '', `${t('admin.services.guide.fields')}:`)
    const fields = Object.entries(h.schema)
    if (fields.length === 0) out.push(`- ${t('admin.services.guide.anyObject')}`)
    for (const [name, type] of fields.sort(([a], [b]) => a.localeCompare(b))) {
      const optional = type.endsWith('?')
      out.push(`- \`${name}\`: ${type.replace(/\?$/, '')}${optional ? ` (${t('admin.services.guide.optional')})` : ''}`)
    }
    out.push('', `${t('admin.services.guide.example')}:`, '', '```sh',
      `curl -X POST ${url} \\`, `  -H "Authorization: Bearer ${token}" \\`, '  -H "Content-Type: application/json" \\',
      `  -d '${body.replace(/'/g, "'\\''")}'`, '```')
  }
  out.push('', `## ${t('admin.services.guide.answers')}`, '', t('admin.services.guide.answersList'), '')
  return out.join('\n')
}
