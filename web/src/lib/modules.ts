import { useAdminModules } from '../api/modules'

/** Whether a module is on, for a part of a page that works through another module. */
export const useModuleOn = (code: string) => useAdminModules().data?.find((m) => m.code === code)?.enabled === true
