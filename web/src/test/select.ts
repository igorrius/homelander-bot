import { screen } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'

/** Opens the Mantine Select labelled label and picks the option named option. */
export async function choose(user: UserEvent, label: string | RegExp, option: string | RegExp) {
  await user.click(await screen.findByRole('combobox', { name: label }))
  await user.click(await screen.findByRole('option', { name: option }))
}

/** Types into the premise picker labelled label and picks the option named option. */
export async function pickPremise(user: UserEvent, label: string | RegExp, typed: string, option: string | RegExp) {
  await user.type(await screen.findByRole('combobox', { name: label }), typed)
  await user.click(await screen.findByRole('option', { name: option }, { timeout: 2000 }))
}
