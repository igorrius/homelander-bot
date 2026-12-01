import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'

export type BackupSettings = {
  enabled: boolean
  everyHours: number
  /** UTC hour of the first run of the day. */
  atHour: number
  keepDaily: number
  keepWeekly: number
  keepMonthly: number
  /** age public key ("age1…"); "" stores backups unencrypted. */
  publicKey: string
  /** Send backups to the S3 storage set up on the server (only when one is). */
  s3Enabled: boolean
  /** Label whose chats, topics and people get backup files in Telegram; 0: none. */
  telegramLabelId: number
  telegramEvery: 'backup' | 'day' | 'week'
}

/** The S3 storage set up by the server's BACKUP_S3_* variables; the keys are never sent. */
export type BackupS3 = {
  endpoint: string
  region: string
  bucket: string
  prefix: string
  keysSet: boolean
}

export type BackupRun = {
  id: number
  startedAt: string
  finishedAt: string | null
  trigger: 'schedule' | 'manual' | 'cli'
  status: 'running' | 'ok' | 'partial' | 'failed'
  file: string
  size: number
  encrypted: boolean
  destinations: { name: string; ok: boolean; error: string }[]
  error: string
}

export type BackupStatus = {
  settings: BackupSettings
  /** The local folder, set by the operator (BACKUP_DIR). */
  dir: string
  /** null: no S3 storage is set up. */
  s3: BackupS3 | null
  /** The label backup files go to and how many places it reaches; null: none. */
  telegram: { labelId: number; labelName: string; places: number } | null
  /** BACKUP_DISABLED: nothing runs on schedule. */
  disabledByEnv: boolean
  runs: BackupRun[]
  lastSuccessAt: string | null
  nextAt: string | null
  stale: boolean
  /** The newest finished run wrote the local copy but did not reach every storage. */
  partial: boolean
  /** The property module's documents: each is backed up once on its own (S3 or Telegram). */
  documents?: { total: number; backedUp: number; waiting: number; lastError: string }
}

export const qkb = { status: ['admin', 'backup'] as const }

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** Backup status; polls every few seconds while a run is going. */
export function useBackup() {
  return useQuery({
    queryKey: qkb.status,
    queryFn: () => api<BackupStatus>('/admin/backup'),
    refetchInterval: (q) => (q.state.data?.runs[0]?.status === 'running' ? 3000 : false),
  })
}

export function useSaveBackupSettings() {
  const qc = useQueryClient()
  return useMutation<BackupStatus, ApiError, BackupSettings>({
    mutationFn: (body) => api<BackupStatus>('/admin/backup/settings', json('PUT', body)),
    onSuccess: (data) => qc.setQueryData(qkb.status, data),
  })
}

export function useRunBackup() {
  const qc = useQueryClient()
  return useMutation<unknown, ApiError, void>({
    mutationFn: () => api('/admin/backup/run', json('POST')),
    onSuccess: () => {
      // The run starts in the background; look again shortly to pick it up.
      void qc.invalidateQueries({ queryKey: qkb.status })
      setTimeout(() => void qc.invalidateQueries({ queryKey: qkb.status }), 2000)
    },
  })
}

export function useTestBackupS3() {
  return useMutation<{ ok: boolean; error: string }, ApiError, void>({
    mutationFn: () => api('/admin/backup/s3/test', json('POST')),
  })
}
