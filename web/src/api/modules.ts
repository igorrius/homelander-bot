import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { api, ApiError } from './client'
import type { AdminModule, CabinetModule } from './types'

/** Query keys of modules: the signed-in user's list lives under 'cabinet' so logout drops it. */
export const qkm = {
  mine: ['cabinet', 'modules'] as const,
  admin: ['admin', 'modules'] as const,
}

/** Modules that are turned on, with their cabinet navigation entries. */
export function useMyModules(enabled = true) {
  return useQuery({ enabled, queryKey: qkm.mine, queryFn: () => api<CabinetModule[]>('/modules') })
}

/** Every built-in module with its state, for admins. */
export function useAdminModules() {
  return useQuery({ queryKey: qkm.admin, queryFn: () => api<AdminModule[]>('/admin/modules') })
}

/** Whether the module with this code is on; undefined while the list loads or failed. */
export function useModuleEnabled(code: string): boolean | undefined {
  const q = useAdminModules()
  return q.data?.find((m) => m.code === code)?.enabled
}

/** A module's localized name by its code; the code itself until the list loads. */
/** Owners of data items that are parts of the system, not modules (they cannot be turned off). */
export const isCoreOwner = (code: string | null | undefined) => code === 'premises' || code === 'site'

export function useModuleName(code: string, names?: Record<string, string>): string {
  return useModuleNames()(code, names)
}

/** The same for a list: a function that names any module by its code. */
export function useModuleNames(): (code: string, names?: Record<string, string>) => string {
  const { t, i18n } = useTranslation()
  const modules = useAdminModules().data
  return (code, names) => {
    const m = modules?.find((x) => x.code === code)
    if (m) return t(m.nameKey)
    // A module an agent built carries its own name, by language.
    if (names && Object.keys(names).length > 0) return names[i18n.language] ?? names.en ?? Object.values(names)[0]
    // Parts of the system that are not modules (the housing stock, the site) have their own name.
    return t(`admin.data.coreOwner.${code}`, { defaultValue: code })
  }
}

/** Turns a module on or off. */
export function useSetModuleEnabled() {
  const qc = useQueryClient()
  return useMutation<AdminModule, ApiError, { code: string; enabled: boolean }>({
    mutationFn: ({ code, enabled }) => api<AdminModule>(`/admin/modules/${code}`, { method: 'PUT', body: JSON.stringify({ enabled }) }),
    onSuccess: (m) => {
      qc.setQueryData<AdminModule[]>(qkm.admin, (list) => list?.map((x) => (x.code === m.code ? m : x)))
      void qc.invalidateQueries({ queryKey: qkm.admin })
      void qc.invalidateQueries({ queryKey: qkm.mine })
      // A module's pages and its owned data items change with it.
      void qc.invalidateQueries({ queryKey: ['admin', m.code] })
      void qc.invalidateQueries({ queryKey: ['admin', 'data'] })
    },
  })
}
