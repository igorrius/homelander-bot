import { IconAlertTriangle, IconArrowRight, IconBolt, IconDatabase, IconHome, IconRobot, IconTool, IconWorld, type Icon } from '@tabler/icons-react'
import type { LinkLook, NodeKind } from './graph'

export const linkLook: Record<LinkLook, { color: string; icon: Icon; dash?: string }> = {
  event: { color: 'teal', icon: IconBolt },
  call: { color: 'violet', icon: IconArrowRight },
  data: { color: 'blue', icon: IconDatabase, dash: '2 4' },
  http: { color: 'gray', icon: IconWorld },
  broken: { color: 'orange', icon: IconAlertTriangle, dash: '6 4' },
}

export const nodeIcon: Record<NodeKind, Icon> = { module: IconRobot, core: IconHome, rule: IconTool, outside: IconWorld, none: IconAlertTriangle }
