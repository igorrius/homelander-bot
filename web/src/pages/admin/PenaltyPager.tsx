import { Group, Pagination } from '@mantine/core'
import { penaltyPageSize } from '../../api/penalties'

/** Page links under a list, when it has more than one page. */
export function PenaltyPager({ total, page, onChange }: { total: number; page: number; onChange: (p: number) => void }) {
  const pages = Math.ceil(total / penaltyPageSize)
  if (pages <= 1) return null
  return (
    <Group justify="center" mt="md">
      <Pagination total={pages} value={page} onChange={onChange} size="sm" siblings={1} />
    </Group>
  )
}
