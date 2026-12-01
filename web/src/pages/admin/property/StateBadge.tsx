import { Badge } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { RecordState } from '../../../api/property'

const stateColor: Record<RecordState, string> = { pending: 'yellow', verified: 'green', rejected: 'red' }

/** A record's check state: to check, verified or rejected. */
export function StateBadge({ state }: { state: RecordState }) {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color={stateColor[state]} style={{ flexShrink: 0 }}>
      {t(`admin.property.state.${state}`)}
    </Badge>
  )
}
