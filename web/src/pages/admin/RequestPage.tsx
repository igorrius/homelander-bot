import { Stack } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { BackLink } from '../../components/BackLink'
import { RequestDetail } from '../../components/requests/RequestDetail'
import { ModuleGate } from './ModuleOff'

/** One request in the panel: both parts side by side, the moves and the dispatcher's tools. */
export function RequestPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  return (
    <Stack>
      <BackLink to="/admin/requests">{t('requests.admin.title')}</BackLink>
      <ModuleGate code="requests"><RequestDetail key={id} id={id} /></ModuleGate>
    </Stack>
  )
}
