import { useQuery } from '@tanstack/react-query'
import { apiBlob, ApiError } from './client'

/** A report's level: open (what residents see, fit for chats) or closed (admins and the team). */
export type ReportLevel = 'open' | 'closed'
export type ReportFormat = 'pdf' | 'png' | 'svg' | 'csv'

/** A blob as a data: URL, which needs no revoking. */
function dataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result))
    r.onerror = () => reject(r.error)
    r.readAsDataURL(blob)
  })
}

/** A report's card as an SVG data: URL, for the preview; key names the report, path is its SVG. */
export function useReportPreview(key: readonly unknown[], path: string, enabled = true) {
  return useQuery<string, ApiError>({
    queryKey: [...key, path],
    queryFn: async () => dataUrl(await apiBlob(path)),
    retry: false,
    enabled,
  })
}
