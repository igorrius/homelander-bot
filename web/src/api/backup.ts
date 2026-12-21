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
  telegram: { labelId: number; labelName: string; places: number; kept: boolean } | null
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
  /** How the stored documents are kept on the server's volume; null: not available. */
  documentEncryption?: DocumentEncryption | null
  /** Where the stored files are; null: no S3 storage is set up, so they are on the server. */
  files?: FilePlace | null
}

/** Where the stored files are kept: S3 (with inS3) or the server. */
export type FilePlace = {
  inS3: boolean
  server: number
  s3: number
  /** Files not yet where they should be; they move in the background. */
  pending: number
  moving: boolean
  lastError: string
}

/** Encryption of the stored documents on the volume (DOCUMENTS_KEY). */
export type DocumentEncryption = {
  enabled: boolean
  /** Names the key the server has ("" none), so it can be matched with the one in the safe. */
  keyId: string
  plain: number
  sealed: number
  /** Encrypted with DOCUMENTS_KEY_PREVIOUS; they move to the current key. */
  oldKey: number
  /** Encrypted with a key the server does not have: unreadable. */
  unknownKey: number
  /** Files not yet as the switch wants them. */
  pending: number
  converting: boolean
  lastError: string
  problem: '' | 'unknown_key' | 'no_key'
}

export const qkb = { status: ['admin', 'backup'] as const }

const json = (method: string, body?: unknown): RequestInit => ({ method, body: body === undefined ? undefined : JSON.stringify(body) })

/** Backup status; polls every few seconds while a run is going. */
export function useBackup() {
  return useQuery({
    queryKey: qkb.status,
    queryFn: () => api<BackupStatus>('/admin/backup'),
    refetchInterval: (q) =>
      q.state.data?.runs[0]?.status === 'running' || (q.state.data?.documentEncryption?.pending ?? 0) > 0 ||
      (q.state.data?.files?.pending ?? 0) > 0
        ? 3000
        : false,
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

/** Turns the encryption of stored documents on or off; the files follow in the background. */
export function useSetDocumentEncryption() {
  const qc = useQueryClient()
  return useMutation<BackupStatus, ApiError, boolean>({
    mutationFn: (enabled) => api<BackupStatus>('/admin/backup/documents-encryption', json('PUT', { enabled })),
    onSuccess: (data) => qc.setQueryData(qkb.status, data),
  })
}

/** Makes a documents key to keep and set as DOCUMENTS_KEY; the server keeps no copy. */
export function useNewDocumentsKey() {
  return useMutation<{ key: string }, ApiError, void>({
    mutationFn: () => api('/admin/backup/documents-key', json('POST')),
  })
}
