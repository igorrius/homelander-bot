import { Box } from '@mantine/core'
import type { ReactNode } from 'react'

/** The whole window for a page in the full layout: no header, the page scrolls inside its frame. */
export function FullPage({ children }: { children: ReactNode }) {
  return (
    <Box data-testid="full-page" pos="fixed" top={0} left={0} right={0} bottom={0} style={{ height: '100dvh' }}>
      {children}
    </Box>
  )
}
