import { Anchor, Text, type AnchorProps } from '@mantine/core'
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { useMe } from '../api/public'
import { canOpen } from '../lib/permissions'

/**
 * A link to an admin panel page that links only when the person may open the page (spec §7: a page that links across
 * areas, like a penalty to a person's card); otherwise the text alone.
 */
export function PageLink({ to, children, ...props }: AnchorProps & { to: string; children: ReactNode }) {
  const me = useMe().data
  if (!canOpen(me, to)) return <Text span size={props.size} fw={props.fw}>{children}</Text>
  return <Anchor component={Link} to={to} {...props}>{children}</Anchor>
}
