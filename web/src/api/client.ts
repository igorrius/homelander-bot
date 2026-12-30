import { isGatewayStatus, suspectOutage } from '../lib/outage'
import { noteBuild } from '../lib/release'

/** Error returned by the API as {"error":{"code":...}}. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** Field name → reason code; only for code "validation". */
  readonly fields: Record<string, string>
  /** More about one problem, e.g. { path } of a refused page file. */
  readonly details: Record<string, string>

  constructor(status: number, code: string, fields: Record<string, string> = {}, details: Record<string, string> = {}) {
    super(`API error ${status}: ${code}`)
    this.status = status
    this.code = code
    this.fields = fields
    this.details = details
  }
}

/**
 * Calls the JSON API under /api/v1. Sends the CSRF backstop header and the
 * session cookie; throws ApiError on a non-2xx answer.
 */
export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('X-Requested-With', 'homelander')
  headers.set('Accept', 'application/json')
  if (init.body !== undefined && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  const res = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'same-origin' })
  noteBuild(res)
  const body: unknown = res.status === 204 ? null : await res.json().catch(() => null)
  if (!res.ok) {
    const error = (body as { error?: { code?: string; fields?: Record<string, string>; details?: Record<string, string> } } | null)?.error
    if (!error?.code && isGatewayStatus(res.status)) void suspectOutage()
    throw new ApiError(res.status, error?.code ?? 'unknown', error?.fields ?? {}, error?.details ?? {})
  }
  return body as T
}

/**
 * Downloads a file from the API under /api/v1 (a report, an export) as a
 * Blob; throws ApiError with the server's code on a non-2xx answer, so a busy
 * renderer reads as a sentence and not as a broken file.
 */
export async function apiBlob(path: string): Promise<Blob> {
  const res = await fetch(`/api/v1${path}`, { headers: { 'X-Requested-With': 'homelander' }, credentials: 'same-origin' })
  noteBuild(res)
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: { code?: string } } | null
    if (!body?.error?.code && isGatewayStatus(res.status)) void suspectOutage()
    throw new ApiError(res.status, body?.error?.code ?? 'unknown')
  }
  return res.blob()
}
