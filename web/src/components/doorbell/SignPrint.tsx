import { Alert, Button, Loader, SimpleGrid, Stack, Text, UnstyledButton } from '@mantine/core'
import { useMutation } from '@tanstack/react-query'
import { IconDownload } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSign, type SignKind, type SignOwner } from '../../api/doorbell'
import { saveBlob } from '../../lib/csvLines'
import { errorText } from '../../lib/errors'
import { bareSign, drawSign, signPdf, signPng, svgBlob } from '../../lib/signTemplate'
import { SignPicture } from './SignPicture'

const formats = ['pdf', 'png', 'svg'] as const
type Format = (typeof formats)[number]

/** Choose a design of a sign and save it to print, or save the bare code. */
export function SignPrint({ of, kind }: { of: SignOwner; kind: SignKind }) {
  const { t, i18n } = useTranslation()
  const q = useSign(of, i18n.language)
  const [picked, setPicked] = useState('')
  const save = useMutation({
    mutationFn: async ({ bare, format }: { bare: boolean; format: Format }) => {
      if (!q.data) return
      const x = q.data.templates.find((y) => y.key === picked) ?? q.data.templates[0]
      const s = await drawSign(bare ? bareSign : x.svg, q.data)
      const blob = format === 'svg' ? svgBlob(s) : format === 'png' ? await signPng(s) : await signPdf(s)
      saveBlob(blob, `${['qr', q.data.values.number, bare ? '' : x.key].filter(Boolean).join('-')}.${format}`)
    },
  })
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const chosen = q.data.templates.find((x) => x.key === picked) ?? q.data.templates[0]
  const button = (bare: boolean, format: Format) => (
    <Button key={format} variant={bare || format !== 'pdf' ? 'light' : 'filled'} leftSection={<IconDownload size={16} />} px="xs"
      loading={save.isPending && save.variables.bare === bare && save.variables.format === format}
      onClick={() => save.mutate({ bare, format })} data-testid={`${bare ? 'bare' : 'sign'}-${format}`}>{format.toUpperCase()}</Button>
  )
  return (
    <Stack>
      {save.error && <Alert color="red" p="xs">{t('doorbell.sign.failed')}</Alert>}
      <Text size="sm" fw={600}>{t('doorbell.sign.choose')}</Text>
      <SimpleGrid cols={2} spacing="sm" role="radiogroup" aria-label={t('doorbell.sign.choose')}>
        {q.data.templates.map((x) => {
          const on = x.key === chosen.key
          return (
            <UnstyledButton key={x.key} role="radio" aria-checked={on} onClick={() => setPicked(x.key)} p="xs" data-testid={`design-${x.key}`}
              style={{ borderRadius: 'var(--mantine-radius-md)', outline: on ? '2px solid var(--mantine-primary-color-filled)' : '1px solid var(--mantine-color-default-border)' }}>
              <SignPicture svg={x.svg} sign={q.data} kind={kind} alt="" />
              <Text size="sm" ta="center" mt={6} fw={on ? 600 : undefined}>{x.name}</Text>
            </UnstyledButton>
          )
        })}
      </SimpleGrid>
      <SimpleGrid cols={3} spacing="xs">{formats.map((f) => button(false, f))}</SimpleGrid>
      <Text size="xs" c="dimmed">{t('doorbell.sign.formats')}</Text>
      <Text size="sm" fw={600}>{t('doorbell.sign.bare')}</Text>
      <SimpleGrid cols={2} spacing="xs">{button(true, 'png')}{button(true, 'svg')}</SimpleGrid>
      <Text size="xs" c="dimmed">{t('doorbell.sign.bareHint')}</Text>
    </Stack>
  )
}
