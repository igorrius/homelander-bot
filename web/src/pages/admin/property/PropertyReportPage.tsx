import { Card, Stack } from '@mantine/core'
import { CommunityReportPanel } from '../../../components/CommunityReports'
import { ModuleGate } from '../ModuleOff'
import { PropertyHeader } from './PropertyHeader'

/** The register of ownership as a report: the same as on the housing stock's Reports. */
export function PropertyReportPage() {
  return (
    <ModuleGate code="property">
      <Stack>
        <PropertyHeader view="report" />
        <Card>
          <CommunityReportPanel kind="register" />
        </Card>
      </Stack>
    </ModuleGate>
  )
}
