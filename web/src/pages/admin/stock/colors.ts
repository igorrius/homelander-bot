import type { PremiseType } from '../../../api/types'

/** Cell colours by premise type: Mantine "light" colours, which follow the colour scheme. */
export const typeColor: Record<PremiseType, string> = {
  apartment: 'blue',
  nonresidential: 'orange',
  technical: 'gray',
  parking: 'violet',
  storage: 'teal',
}

export const registrationColor = { registered: 'green', empty: 'gray' } as const

/** Cell colours by ownership: every current owner verified, some to check, or no verified owner. */
export const ownershipColor = { verified: 'green', pending: 'yellow', none: 'gray' } as const

export const light = (color: string) => `var(--mantine-color-${color}-light)`
export const strong = (color: string) => `var(--mantine-color-${color}-light-color)`
