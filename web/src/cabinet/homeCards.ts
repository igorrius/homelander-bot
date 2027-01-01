import type { ComponentType } from 'react'
import { ConsentReminderCard } from '../pages/cabinet/ConsentReminderCard'
import { DoorCallsCard } from '../pages/cabinet/DoorCallsCard'
import { FeedCard } from '../pages/cabinet/FeedCard'
import { InstallCard } from '../pages/cabinet/InstallCard'
import { MeetingsHomeCard } from '../pages/cabinet/meetings/MeetingsHomeCard'
import { ModuleActionsCard } from '../pages/cabinet/ModuleActionsCard'
import { ModulePagesCard } from '../pages/cabinet/ModulePagesCard'
import { MyHomeCard } from '../pages/cabinet/MyHomeCard'
import { PenaltiesCard } from '../pages/cabinet/PenaltiesCard'
import { PetCallsCard } from '../pages/cabinet/PetCallsCard'
import { PollsHomeCard } from '../pages/cabinet/PollsHomeCard'
import { ProfileCard } from '../pages/cabinet/ProfileCard'
import { SimplePagesCard } from '../pages/cabinet/SimplePagesCard'
import { VehicleCallsCard } from '../pages/cabinet/VehicleCallsCard'

/** One card of the cabinet home page. A card that has nothing to show renders null. */
export interface HomeCard {
  key: string
  Component: ComponentType
  /** Shown only while this module is in the person's module list (GET /modules). */
  module?: string
  /** Shown only to a resident: a role holder without residency sees the cabinet read-only (no voting, no own home). */
  needs?: 'resident'
}

/**
 * The cabinet home, top to bottom. Modules add their card here (the feed's
 * latest posts go first) without changing the page.
 */
export const cabinetHomeCards: readonly HomeCard[] = [
  { key: 'consent', Component: ConsentReminderCard },
  // Someone stands at the door: above everything else.
  { key: 'doorCalls', Component: DoorCallsCard, module: 'doorbell', needs: 'resident' },
  // A call to the person's car is urgent too.
  { key: 'vehicleCalls', Component: VehicleCallsCard, module: 'vehicles', needs: 'resident' },
  { key: 'petCalls', Component: PetCallsCard, module: 'pets', needs: 'resident' },
  // What the person may do now (open the gate): above the news.
  { key: 'actions', Component: ModuleActionsCard, needs: 'resident' },
  // Cards of modules' own pages (a page with card: true), for whoever its permission lets open it.
  { key: 'modulePages', Component: ModulePagesCard },
  { key: 'feed', Component: FeedCard, module: 'feed' },
  { key: 'meetings', Component: MeetingsHomeCard, module: 'meetings', needs: 'resident' },
  { key: 'polls', Component: PollsHomeCard, module: 'polls', needs: 'resident' },
  { key: 'penalties', Component: PenaltiesCard, module: 'penalties', needs: 'resident' },
  { key: 'pages', Component: SimplePagesCard, module: 'pages' },
  { key: 'install', Component: InstallCard },
  { key: 'myHome', Component: MyHomeCard, needs: 'resident' },
  { key: 'profile', Component: ProfileCard },
]

/** What decides which cards a person sees: the codes of their modules (GET /modules) and whether they are a resident (/me). */
export interface CardInput {
  modules: readonly string[]
  resident: boolean
}

/** The cards this person sees: same checks as the server menu (module on, resident), the rest render nothing. */
export function visibleCards({ modules, resident }: CardInput): readonly HomeCard[] {
  return cabinetHomeCards.filter((c) => (!c.module || modules.includes(c.module)) && (c.needs !== 'resident' || resident))
}
