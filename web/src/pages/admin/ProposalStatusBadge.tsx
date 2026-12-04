import { Badge } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { ProposalStatus } from '../../api/proposals'

const colors: Record<ProposalStatus, string> = {
  pending: 'yellow', applied: 'green', rejected: 'red', superseded: 'gray', expired: 'gray', failed: 'orange',
}

/** Where a proposal is, as a coloured badge. */
export function ProposalStatusBadge({ status }: { status: ProposalStatus }) {
  const { t } = useTranslation()
  return <Badge variant="light" color={colors[status]}>{t(`admin.proposals.status.${status}`)}</Badge>
}
