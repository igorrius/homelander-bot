import { createContext } from 'react'
import type { SettingField } from '../../api/installedModules'
import type { LocalizedText } from '../../api/types'

export type Values = Record<string, unknown>

export type Period = { mode?: 'off' | 'on' | 'dates'; from?: string; to?: string; yearly?: boolean }

/** A file a files field names: what the server said about it (#499). */
export interface FormFileRef {
  id: number
  name: string
  kind: 'image' | 'pdf'
  type: string
  size: number
  url?: string
}

/** How a form's files fields upload (field key, file) and what the files it was prefilled with are, by id. */
export const FormFilesContext = createContext<{ upload?: (field: string, file: File) => Promise<FormFileRef>; known: Record<string, FormFileRef> }>({ known: {} })

/** Who a person field may name, by module permission key (the holders of that permission). */
export const PeopleContext = createContext<Record<string, { id: number; name: string }[]>>({})

/** The form's starting values: what is saved, else the default; secrets start empty. */
export function initial(fields: SettingField[], saved: Record<string, unknown>): Values {
  const out: Values = {}
  for (const f of fields) {
    if (f.type === 'secret') out[f.key] = ''
    else out[f.key] = saved[f.key] ?? f.default ?? null
  }
  return out
}

/** What is sent: empty inputs are left out (the default applies, a secret keeps its value). */
export function payload(fields: SettingField[], values: Values): Values {
  const out: Values = {}
  for (const f of fields) {
    let x = values[f.key]
    if (f.type === 'list' && Array.isArray(x)) x = (x as Values[]).map((row) => payload(f.fields ?? [], row ?? {}))
    if (f.type === 'localized_text' && x && typeof x === 'object') {
      const m = Object.fromEntries(Object.entries(x as LocalizedText).filter(([, s]) => (s ?? '').trim() !== ''))
      x = Object.keys(m).length ? m : null
    }
    if (f.type === 'period' && x && typeof x === 'object' && !(x as Period).mode) x = null
    if (f.type === 'time_range' && x && typeof x === 'object') {
      const r = x as { from?: string; to?: string }
      x = r.from || r.to ? r : null
    }
    if (x === null || x === undefined || x === '' || (Array.isArray(x) && x.length === 0)) continue
    out[f.key] = x
  }
  return out
}
