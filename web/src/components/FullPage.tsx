import { Box } from '@mantine/core'
import type { ReactNode } from 'react'

/**
 * The whole window for a page in the full layout: no header, the page scrolls inside its frame.
 * bottom: room kept at the bottom (the resident bottom bar), as a CSS length.
 */
export function FullPage({ children, bottom }: { children: ReactNode; bottom?: string }) {
  return (
    <Box data-testid="full-page" pos="fixed" top={0} left={0} right={0} style={bottom ? { bottom } : { bottom: 0, height: '100dvh' }}>
      {children}
    </Box>
  )
}
