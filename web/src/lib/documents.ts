import { useTranslation } from 'react-i18next'
import type { DocumentKind } from '../api/documents'
import { formatDate, formatSize } from './format'

/** The line under a document's name: its date, kind and size. */
export function useDocumentMeta() {
  const { t, i18n } = useTranslation()
  return (d: { date?: string; kind: DocumentKind; size?: number }) =>
    [formatDate(d.date, i18n.language), [t(`documents.kind.${d.kind}`), d.size ? formatSize(d.size) : ''].filter(Boolean).join(', ')].filter(Boolean).join(' · ')
}

/** Whether every word of q is in one of the texts. */
export function matches(q: string, ...texts: string[]): boolean {
  const all = texts.join(' ').toLocaleLowerCase()
  return q.toLocaleLowerCase().split(/\s+/).every((w) => all.includes(w))
}

/** Goes to a file in place of the current page, so "back" doesn't open it again. */
export function replacePage(url: string): void {
  location.replace(url)
}
