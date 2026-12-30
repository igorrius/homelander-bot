import { ThemeIcon } from '@mantine/core'
import { IconFileText, IconFileTypePdf, IconFileTypeXls, IconLink, IconPhoto, type Icon } from '@tabler/icons-react'
import type { DocumentKind } from '../../api/documents'

const look: Record<DocumentKind, { icon: Icon; color: string }> = {
  pdf: { icon: IconFileTypePdf, color: 'red' },
  image: { icon: IconPhoto, color: 'blue' },
  word: { icon: IconFileText, color: 'indigo' },
  excel: { icon: IconFileTypeXls, color: 'green' },
  link: { icon: IconLink, color: 'gray' },
}

export function DocumentIcon({ kind }: { kind: DocumentKind }) {
  const { icon: IconC, color } = look[kind] ?? look.link
  return (
    <ThemeIcon variant="light" color={color} size={36} radius="md" aria-hidden>
      <IconC size={20} stroke={1.6} />
    </ThemeIcon>
  )
}
