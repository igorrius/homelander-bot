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

const photoTypes = 'image/png,image/jpeg,image/webp'

const acceptOf: Record<FileKind, string> = { image: photoTypes, pdf: 'application/pdf' }

/** The browser's accept list for the kinds (none: both). */
export function acceptFor(kinds?: FileKind[]): string {
  const list = (kinds?.length ? kinds : (['image', 'pdf'] as FileKind[])).map((k) => acceptOf[k]).join(',')
  return list === photoTypes ? acceptPhotos() : list
}

/** The same with GIF, for pictures of the site. */
export const pictureTypes = `${photoTypes},image/gif`

/**
 * The accept list of an input for pictures alone. When every type is a picture, Chrome on Android skips its usual
 * chooser (camera, gallery, files) and opens the system's photo picker, which on some phones shows little but Google
 * Photos. A type of no picture, which no file has, brings the chooser back. Other systems get the list as it is.
 */
export function acceptPhotos(types: string = photoTypes): string {
  return /Android/i.test(navigator.userAgent) ? `${types},android/allowCamera` : types
}

/** The address of a photo's small copy, for lists: of photos people only need to recognise, such as pets. */
export const smallPhoto = (url: string) => url && `${url}${url.includes('?') ? '&' : '?'}size=small`
