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

/** The page a car's printed QR code opens: it leads to the bot, where the call is made. */
export function CarQrPage() {
  const { t } = useTranslation()
  const { code = '' } = useParams()
  const text = useLocalized()
  const site = useSite()
  const q = useCarQr(code)
  const dead = q.error instanceof ApiError && q.error.status === 404
  return (
    <>
      <SiteHeader title={text(site.data?.communityName) || t('home.title')} />
      <Container size="xs" py="xl">
        <Stack>
          <Title order={1} size="h2">{t('carQr.title')}</Title>
          {q.isPending && <Loader />}
          {q.isError && <Alert color={dead ? 'yellow' : 'red'}>{dead ? t('carQr.dead') : errorText(t, q.error)}</Alert>}
          {q.data && (
            <>
              <Text>{t('carQr.intro')}</Text>
              <Text>{t('carQr.phone')}</Text>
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
