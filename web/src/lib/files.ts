/** A file as a picker shows it once it is uploaded. */
export interface PickedFile {
  id: number
  name: string
  contentType: string
  /** A link that opens it, when there is one. */
  url?: string
}

/** The kinds of files the core keeps (#499): photos and PDF. */
export type FileKind = 'image' | 'pdf'

const acceptOf: Record<FileKind, string> = { image: 'image/png,image/jpeg,image/webp', pdf: 'application/pdf' }

/** The browser's accept list for the kinds (none: both). */
export function acceptFor(kinds?: FileKind[]): string {
  return (kinds?.length ? kinds : (['image', 'pdf'] as FileKind[])).map((k) => acceptOf[k]).join(',')
}
