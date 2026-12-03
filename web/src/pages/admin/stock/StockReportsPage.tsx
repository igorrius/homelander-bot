import { Card, Loader, Stack } from '@mantine/core'
import { useAdminModules } from '../../../api/modules'
import { CommunityReportTabs } from '../../../components/CommunityReports'
import { StockHeader } from './StockHeader'

/** The housing stock's reports: who is in the system and, while Property is on, the register of ownership. */
export function StockReportsPage() {
  const modules = useAdminModules()
  const register = modules.data?.some((m) => m.code === 'property' && m.enabled) ?? false
  return (
    <Stack>
      <StockHeader view="reports" />
      <Card>
        {modules.isPending ? <Loader /> : <CommunityReportTabs register={register} />}
      </Card>
    </Stack>
  )
}
