import { MantineProvider } from '@mantine/core'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../i18n'
import uk from '../locales/uk.json'
import { DayInput } from './DayInput'

function Probe({ initial = '' }: { initial?: string }) {
  const [v, setV] = useState(initial)
  return (
    <MantineProvider>
      <DayInput label="Дата" value={v} onChange={setV} />
      <output data-testid="value">{v}</output>
    </MantineProvider>
  )
}

describe('DayInput', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('shows and reads dd.mm.yyyy in Ukrainian', async () => {
    const user = userEvent.setup()
    render(<Probe initial="2023-06-15" />)
    const input = screen.getByRole('textbox', { name: 'Дата' })
    expect(input).toHaveValue('15.06.2023')
    expect(input).toHaveAttribute('placeholder', 'дд.мм.рррр')
    await user.clear(input)
    await user.type(input, '01.02.2021')
    expect(screen.getByTestId('value')).toHaveTextContent('2021-02-01')
  })

  it('says when the text is not a date, and the value is empty', async () => {
    const user = userEvent.setup()
    render(<Probe />)
    await user.type(screen.getByRole('textbox', { name: 'Дата' }), '31.02.2021')
    expect(screen.getByText(uk.validation.invalidDate)).toBeInTheDocument()
    expect(screen.getByTestId('value')).toHaveTextContent('')
  })

  it('shows the English order in English', async () => {
    await i18n.changeLanguage('en')
    render(<Probe initial="2023-06-15" />)
    expect(screen.getByRole('textbox', { name: 'Дата' })).toHaveValue('06/15/2023')
  })
})
