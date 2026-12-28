import { Alert, Button, Center, Group, Loader, SimpleGrid, Stack, Text } from '@mantine/core'
import { IconDownload } from '@tabler/icons-react'
import { QRCodeCanvas, QRCodeSVG } from 'qrcode.react'
import { useMutation } from '@tanstack/react-query'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { apiBlob } from '../../api/client'
import { useMakeVehicleQr, useRemoveVehicleQr, type MyVehicle } from '../../api/vehicles'
import { saveBlob } from '../../lib/csvLines'
import { errorText } from '../../lib/errors'
import { ConfirmButton } from '../ConfirmButton'

/** Level Q still reads with a quarter of the code dirty or faded; the white margin is the four modules scanners need. */
const look = { level: 'Q', marginSize: 4 } as const
/** Pixels of the PNG: 8 cm at 300 dpi. */
const pngSize = 1000

/** The ready pages to print, drawn by the server. */
const layouts = ['card', 'sticker', 'sheet'] as const
type Layout = (typeof layouts)[number]

/** A car's QR code: made on request, saved as a page to print or as a bare PNG or SVG, replaced or turned off. */
export function VehicleQr({ v }: { v: MyVehicle }) {
  const { t, i18n } = useTranslation()
  const make = useMakeVehicleQr()
  const remove = useRemoveVehicleQr()
  const svg = useRef<SVGSVGElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const name = `qr-${v.plateNorm}`
  const print = useMutation({
    mutationFn: async (layout: Layout) => saveBlob(await apiBlob(`/me/vehicles/${v.id}/qr/${layout}?lang=${i18n.language}`), `${name}-${layout}.pdf`),
  })
  const error = make.error ?? remove.error ?? print.error

  const savePng = () => canvas.current?.toBlob((b) => { if (b) saveBlob(b, `${name}.png`) }, 'image/png')
  const saveSvg = () => {
    if (svg.current) saveBlob(new Blob([new XMLSerializer().serializeToString(svg.current)], { type: 'image/svg+xml' }), `${name}.svg`)
  }
  return (
    <Stack>
      <Text size="sm">{t('vehicles.qr.intro')}</Text>
      <Alert color="yellow" p="xs">{t('vehicles.qr.siteWarning')}</Alert>
      {error && <Alert color="red" p="xs">{errorText(t, error)}</Alert>}
      {v.qrLink ? (
        <>
          <Center pos="relative">
            {make.isPending ? <Loader /> : <QRCodeSVG ref={svg} value={v.qrLink} size={220} title={t('qr.title')} {...look} data-testid="vehicle-qr-code" />}
            <QRCodeCanvas ref={canvas} value={v.qrLink} size={pngSize} {...look} style={{ display: 'none' }} />
          </Center>
          <Text size="sm" fw={600}>{t('vehicles.qr.print')}</Text>
          <Stack gap="xs">
            {layouts.map((l) => (
              <Button key={l} justify="flex-start" leftSection={<IconDownload size={16} />} loading={print.isPending && print.variables === l}
                onClick={() => print.mutate(l)} data-testid={`vehicle-qr-${l}`}>{t(`vehicles.qr.layouts.${l}`)}</Button>
            ))}
          </Stack>
          <Text size="xs" c="dimmed">{t('vehicles.qr.printHint')}</Text>
          <Text size="sm" fw={600}>{t('vehicles.qr.bare')}</Text>
          <SimpleGrid cols={2} spacing="xs">
            <Button variant="light" leftSection={<IconDownload size={16} />} onClick={savePng} data-testid="vehicle-qr-png">PNG</Button>
            <Button variant="light" leftSection={<IconDownload size={16} />} onClick={saveSvg} data-testid="vehicle-qr-svg">SVG</Button>
          </SimpleGrid>
          <Text size="xs" c="dimmed">{t('vehicles.qr.formats')}</Text>
          <Group justify="space-between" gap="xs">
            <ConfirmButton size="xs" variant="light" message={t('vehicles.qr.replaceConfirm')} onConfirm={() => make.mutate({ id: v.id, replace: true })}>
              {t('vehicles.qr.replace')}
            </ConfirmButton>
            <ConfirmButton size="xs" variant="light" color="red" message={t('vehicles.qr.removeConfirm')} onConfirm={() => remove.mutate(v.id)}>
              {t('vehicles.qr.remove')}
            </ConfirmButton>
          </Group>
        </>
      ) : (
        <Button loading={make.isPending} onClick={() => make.mutate({ id: v.id, replace: false })} data-testid="vehicle-qr-make">
          {t('vehicles.qr.make')}
        </Button>
      )}
    </Stack>
  )
}
