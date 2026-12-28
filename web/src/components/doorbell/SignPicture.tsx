import { AspectRatio, Center, Loader, Text } from '@mantine/core'
import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import type { Sign, SignKind } from '../../api/doorbell'
import { drawSign, signSrc } from '../../lib/signTemplate'

/** The sizes of the shipped designs, to keep a picture's place while it is drawn. */
const ratio: Record<SignKind, number> = { entrance: 240 / 170, flat: 120 / 170 }

/** A design with a sign's words and code in it, as it will be printed. */
export function SignPicture({ svg, sign, kind, alt }: { svg: string; sign: Pick<Sign, 'values' | 'modules'>; kind: SignKind; alt: string }) {
  const { t } = useTranslation()
  const q = useQuery({ queryKey: ['sign-picture', svg, sign.values, sign.modules], staleTime: Infinity, retry: false,
    queryFn: async () => { const s = await drawSign(svg, sign); return { src: signSrc(s), ratio: s.w / s.h } } })
  return (
    <AspectRatio ratio={q.data?.ratio ?? ratio[kind]}>
      {q.data ? <img src={q.data.src} alt={alt} style={{ objectFit: 'contain' }} />
        : <Center>{q.isError ? <Text size="sm" c="red" ta="center">{t('doorbell.sign.failed')}</Text> : <Loader size="sm" />}</Center>}
    </AspectRatio>
  )
}
