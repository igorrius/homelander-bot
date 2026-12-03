import { useTranslation } from 'react-i18next'
import { ApiError } from '../api/client'
import { maxFileSize } from '../api/projects'

/** The message for a "files" validation error of the file store (size, type, count). */
export function useFileError(error: unknown): string | null {
  const { t } = useTranslation()
  if (!(error instanceof ApiError)) return null
  const code = error.fields.files
  return code ? t(`manage.files.err.${code}`, { defaultValue: t('validation.invalid') }) : null
}

/** Whether the picked files may be sent (none over the size). */
export const filesOk = (files: File[]) => files.every((f) => f.size <= maxFileSize)
