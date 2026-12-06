import { Box, Image } from '@mantine/core'
import { useSite } from '../api/public'

/** The community's icon (its own, else the default one) as the logo in a header. */
export function SiteLogo({ size = 28 }: { size?: number }) {
  const site = useSite()
  // Nothing until the site is known, so the default icon does not flash before the community's own.
  if (site.isPending) return <Box w={size} h={size} style={{ flex: 'none' }} />
  return <Image src={site.data?.iconUrl || '/favicon.svg'} alt="" w={size} h={size} fit="contain" style={{ flex: 'none' }} />
}
