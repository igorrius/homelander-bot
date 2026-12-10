import type { ComponentType } from 'react'
import { ConsentReminderCard } from '../pages/cabinet/ConsentReminderCard'
import { FeedCard } from '../pages/cabinet/FeedCard'
import { InstallCard } from '../pages/cabinet/InstallCard'
import { ModuleActionsCard } from '../pages/cabinet/ModuleActionsCard'
import { MyHomeCard } from '../pages/cabinet/MyHomeCard'
import { PenaltiesCard } from '../pages/cabinet/PenaltiesCard'
import { PollsHomeCard } from '../pages/cabinet/PollsHomeCard'
import { QuestionnairesHomeCard } from '../pages/cabinet/questionnaires/QuestionnairesPage'
import { ProfileCard } from '../pages/cabinet/ProfileCard'
import { SimplePagesCard } from '../pages/cabinet/SimplePagesCard'
import { VehicleCallsCard } from '../pages/cabinet/VehicleCallsCard'

/** One card of the cabinet home page. A card that has nothing to show renders null. */
export interface HomeCard {
  key: string
  Component: ComponentType
}

/**
 * The cabinet home, top to bottom. Modules add their card here (the feed's
 * latest posts go first) without changing the page.
 */
export const cabinetHomeCards: readonly HomeCard[] = [
  { key: 'consent', Component: ConsentReminderCard },
  // A call to the person's car is urgent: it goes above everything else.
  { key: 'vehicleCalls', Component: VehicleCallsCard },
  // What the person may do now (open the gate): above the news.
  { key: 'actions', Component: ModuleActionsCard },
  { key: 'feed', Component: FeedCard },
  { key: 'polls', Component: PollsHomeCard },
  { key: 'questionnaires', Component: QuestionnairesHomeCard },
  { key: 'penalties', Component: PenaltiesCard },
  { key: 'pages', Component: SimplePagesCard },
  { key: 'install', Component: InstallCard },
  { key: 'myHome', Component: MyHomeCard },
  { key: 'profile', Component: ProfileCard },
]
