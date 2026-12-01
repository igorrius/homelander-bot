import { MantineProvider } from '@mantine/core'
import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import en from '../locales/en.json'
import uk from '../locales/uk.json'
import { DateTimeInput } from './DateTimeInput'

function Probe({ initial = '' }: { initial?: string }) {
  const [v, setV] = useState(initial)
  const [bad, setBad] = useState(false)
  return (
    <MantineProvider>
      <DateTimeInput label="Коли" value={v} onChange={(next, b) => {
        setV(next)
        setBad(b)
      }} />
      <output data-testid="value">{v}</output>
      <output data-testid="bad">{String(bad)}</output>
    </MantineProvider>
  )
}

describe('DateTimeInput', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows and reads dd.mm.yyyy hh:mm in Ukrainian', async () => {
    const user = userEvent.setup()
    render(<Probe initial="2026-12-03T18:00" />)
    const input = screen.getByRole('textbox', { name: 'Коли' })
    expect(input).toHaveValue('03.12.2026 18:00')
    expect(input).toHaveAttribute('placeholder', 'дд.мм.рррр гг:хх')
    await user.clear(input)
    await user.type(input, '10.12.2026 20:30')
    expect(screen.getByTestId('value')).toHaveTextContent('2026-12-10T20:30')
    expect(screen.getByTestId('bad')).toHaveTextContent('false')
  })

  it('says when the text is not a whole date and time, and the value is empty', async () => {
    const user = userEvent.setup()
    render(<Probe initial="2026-12-03T18:00" />)
    const input = screen.getByRole('textbox', { name: 'Коли' })
    await user.clear(input)
    expect(screen.getByTestId('bad')).toHaveTextContent('false')
    await user.type(input, '10.12.2026')
    expect(screen.getByText(uk.validation.invalidDateTime)).toBeInTheDocument()
    expect(screen.getByTestId('value')).toHaveTextContent('')
    expect(screen.getByTestId('bad')).toHaveTextContent('true')
  })

  it('takes a value from the browser picker', () => {
    const { container } = render(<Probe />)
    fireEvent.change(container.querySelector('input[type="datetime-local"]')!, { target: { value: '2026-12-24T09:15' } })
    expect(screen.getByRole('textbox', { name: 'Коли' })).toHaveValue('24.12.2026 09:15')
    expect(screen.getByTestId('value')).toHaveTextContent('2026-12-24T09:15')
  })

  it('shows the English order and AM/PM in English', async () => {
    await i18n.changeLanguage('en')
    render(<Probe initial="2026-12-03T18:00" />)
    const input = screen.getByRole('textbox', { name: 'Коли' })
    expect(input).toHaveValue('12/03/2026 6:00 PM')
    expect(input).toHaveAttribute('placeholder', `mm/dd/yyyy hh:mm ${en.common.timePart.period}`)
  })
})
