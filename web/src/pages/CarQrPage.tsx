import { Alert, Button, Container, Loader, Stack, Text, Title } from '@mantine/core'
import { IconBrandTelegram } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import { ApiError } from '../api/client'
import { useSite } from '../api/public'
import { useCarQr } from '../api/vehicles'
import { SiteHeader } from '../components/SiteHeader'
import { errorText } from '../lib/errors'
import { useLocalized } from '../lib/localized'

/** The page a printed QR code opens, a car's or a door's: it leads to the bot, where the call is made. */
export function CarQrPage() {
  const { t } = useTranslation()
  const { code = '' } = useParams()
  const text = useLocalized()
  const site = useSite()
  const q = useCarQr(code)
  const door = q.data?.kind === 'door'
  const what = !door ? 'car' : q.data?.rings === false ? 'action' : 'door'
  const dead = q.error instanceof ApiError && q.error.status === 404
  return (
    <>
      <SiteHeader title={text(site.data?.communityName) || t('home.title')} />
      <Container size="xs" py="xl">
        <Stack>
          <Title order={1} size="h2">{q.isPending ? null : dead ? t('carQr.deadTitle') : door ? q.data?.place : t('carQr.title')}</Title>
          {q.isPending && <Loader />}
          {q.isError && <Alert color={dead ? 'yellow' : 'red'}>{dead ? t('carQr.dead') : errorText(t, q.error)}</Alert>}
          {q.data && (
            <>
              <Text>{t({ car: 'carQr.intro', door: 'carQr.doorIntro', action: 'carQr.actionIntro' }[what])}</Text>
              <Text>{t({ car: 'carQr.phone', door: 'carQr.doorPhone', action: 'carQr.actionPhone' }[what])}</Text>
              <Button component="a" href={q.data.botLink} size="md" leftSection={<IconBrandTelegram size={20} />} data-testid="car-qr-open">
                {t('carQr.open')}
              </Button>
              <Text size="sm" c="dimmed">{t('carQr.needTelegram')}</Text>
            </>
          )}
        </Stack>
      </Container>
    </>
  )
}
