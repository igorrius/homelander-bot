import { Alert, Box, Button, Center, Group, Loader, SimpleGrid, Stack, Switch, Text } from '@mantine/core'
import { IconDownload } from '@tabler/icons-react'
import { useMutation } from '@tanstack/react-query'
import { QRCodeCanvas, QRCodeSVG } from 'qrcode.react'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { useMakePetQr, useRemovePetQr, useSaveMyPet, type MyPet } from '../../api/pets'
import { saveBlob } from '../../lib/csvLines'
import { errorText } from '../../lib/errors'
import { petTag } from '../../lib/petTag'
import { signPng, svgBlob } from '../../lib/signTemplate'
import { ConfirmButton } from '../ConfirmButton'

/** Pixels of the bare PNG: 8 cm at 300 dpi. */
const pngSize = 1000

function FileButton({ id, label, onClick, loading }: { id: string; label: string; onClick(): void; loading?: boolean }) {
  return <Button variant="light" leftSection={<IconDownload size={16} />} loading={loading} onClick={onClick} data-testid={`pet-qr-${id}`}>{label}</Button>
}

/** A pet's own code: made on request, saved as a round tag to order or bare, replaced or turned off. */
export function PetQr({ p }: { p: MyPet }) {
  const { t } = useTranslation()
  const make = useMakePetQr()
  const remove = useRemovePetQr()
  const save = useSaveMyPet()
  const bare = useRef<SVGSVGElement>(null)
  const engraved = useRef<SVGSVGElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const name = `pet-${p.id}`
  const tag = useMutation({
    mutationFn: async (as: 'svg' | 'png') => {
      if (!engraved.current) return
      const drawn = petTag(engraved.current)
      saveBlob(as === 'svg' ? svgBlob(drawn) : await signPng(drawn), `${name}-tag.${as}`)
    },
  })
  const error = make.error ?? remove.error ?? save.error ?? tag.error
  const savePng = () => canvas.current?.toBlob((b) => { if (b) saveBlob(b, `${name}-qr.png`) }, 'image/png')
  const saveSvg = () => {
    if (bare.current) saveBlob(new Blob([new XMLSerializer().serializeToString(bare.current)], { type: 'image/svg+xml' }), `${name}-qr.svg`)
  }
  return (
    <Stack>
      <Text size="sm">{t('pets.qr.intro')}</Text>
      {error && <Alert color="red" p="xs">{errorText(t, error)}</Alert>}
      {p.qrLink ? (
        <>
          <Center>
            {make.isPending ? <Loader /> : <QRCodeSVG ref={bare} value={p.qrLink} size={220} level="Q" marginSize={4} title={t('qr.title')} data-testid="pet-qr-code" />}
          </Center>
          {/* What the files are made of: the tag's code has no margin of its own and fewer, larger squares. */}
          <Box display="none">
            <QRCodeSVG ref={engraved} value={p.qrLink} level="M" />
            <QRCodeCanvas ref={canvas} value={p.qrLink} size={pngSize} level="Q" marginSize={4} />
          </Box>
          <Text size="sm" fw={600}>{t('pets.qr.tag')}</Text>
          <SimpleGrid cols={2} spacing="xs">
            <FileButton id="tag-svg" label="SVG" onClick={() => tag.mutate('svg')} />
            <FileButton id="tag-png" label="PNG" onClick={() => tag.mutate('png')} loading={tag.isPending && tag.variables === 'png'} />
          </SimpleGrid>
          <Text size="xs" c="dimmed">{t('pets.qr.tagHint')}</Text>
          <Text size="sm" fw={600}>{t('pets.qr.bare')}</Text>
          <SimpleGrid cols={2} spacing="xs">
            <FileButton id="svg" label="SVG" onClick={saveSvg} />
            <FileButton id="png" label="PNG" onClick={savePng} />
          </SimpleGrid>
          {!p.owner && <Switch label={t('pets.qr.showPhone')} description={t('pets.qr.showPhoneHint')} checked={p.showPhone} disabled={save.isPending} data-testid="pet-show-phone"
            onChange={(e) => save.mutate({ id: p.id, kind: p.kind, about: p.about, photoId: p.photoId, tag: p.tag, household: p.household, showPhone: e.currentTarget.checked })} />}
          <Group justify="space-between" gap="xs">
            <ConfirmButton size="xs" variant="light" message={t('pets.qr.replaceConfirm')} onConfirm={() => make.mutate({ id: p.id, replace: true })}>
              {t('pets.qr.replace')}
            </ConfirmButton>
            <ConfirmButton size="xs" variant="light" color="red" message={t('pets.qr.removeConfirm')} onConfirm={() => remove.mutate(p.id)}>
              {t('pets.qr.remove')}
            </ConfirmButton>
          </Group>
        </>
      ) : (
        <Button loading={make.isPending} onClick={() => make.mutate({ id: p.id, replace: false })} data-testid="pet-qr-make">{t('pets.qr.make')}</Button>
      )}
    </Stack>
  )
}
