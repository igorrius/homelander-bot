import { Badge, type BadgeProps } from '@mantine/core'

/**
 * A small count next to a label (tabs, nav links). One digit stays a circle;
 * longer numbers grow into a pill so "13" or "999" is never cut to "1..".
 */
export function CountBadge({ n, ...props }: { n: number } & Omit<BadgeProps, 'children' | 'circle'>) {
  return (
    <Badge {...props} circle={n < 10} style={{ flexShrink: 0, maxWidth: 'none', overflow: 'visible' }}>
      {n}
    </Badge>
  )
}
