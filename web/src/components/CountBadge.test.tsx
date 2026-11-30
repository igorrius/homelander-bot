import { MantineProvider } from '@mantine/core'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CountBadge } from './CountBadge'

function badge(n: number) {
  render(<MantineProvider><CountBadge n={n} size="xs" /></MantineProvider>)
  return screen.getByText(String(n)).closest('.mantine-Badge-root') as HTMLElement
}

describe('CountBadge', () => {
  it('keeps one digit in a circle', () => {
    expect(badge(7)).toHaveAttribute('data-circle')
  })

  it.each([13, 999, 1234])('lets %i grow instead of cutting it', (n) => {
    const el = badge(n)
    expect(el).not.toHaveAttribute('data-circle')
    expect(el.style.maxWidth).toBe('none')
    expect(el).toHaveTextContent(String(n))
  })
})
