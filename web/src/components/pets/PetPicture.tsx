import { Avatar } from '@mantine/core'
import { IconCat, IconDog, IconPaw, type Icon } from '@tabler/icons-react'
import type { Pet, PetKind } from '../../api/pets'

const icons: Record<PetKind, Icon> = { dog: IconDog, cat: IconCat, other: IconPaw }

/** A pet's photo, or the sign of its kind. */
export function PetPicture({ p, size }: { p: Pick<Pet, 'kind' | 'photoUrl' | 'about'>; size: number }) {
  const Sign = icons[p.kind]
  return <Avatar src={p.photoUrl || null} alt={p.about} size={size} radius="md" color="teal"><Sign size={size * 0.55} stroke={1.5} /></Avatar>
}
