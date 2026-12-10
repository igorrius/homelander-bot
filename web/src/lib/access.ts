import { pickText } from '../api/installedModules'
import type { AccessGrant, Label } from '../api/types'

/** A module access setting as an admin reads it: "Gates: Barrier users". */
export function grantName(g: AccessGrant, lang: string): string {
  return `${pickText(g.moduleName, lang) || g.module}: ${pickText(g.fieldLabel, lang) || g.field}`
}

/** The grants the labels with these ids carry, each once. */
export function grantsOf(ids: number[], labels: Label[]): AccessGrant[] {
  const out: AccessGrant[] = []
  for (const l of labels) {
    if (!ids.includes(l.id)) continue
    for (const g of l.grants ?? []) {
      if (!out.some((x) => x.module === g.module && x.field === g.field)) out.push(g)
    }
  }
  return out
}
