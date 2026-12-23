import { Card, createTheme, FileInput, Menu, MultiSelect, NavLink, NumberInput, Paper, Popover, Select, Textarea, TextInput } from '@mantine/core'

/**
 * Hints go under the field, not between the label and the field: fields side by
 * side then line up whether or not one of them has a hint.
 */
const inputWrapperOrder: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error']

/**
 * Dropdowns on a phone. A touch that only scrolls the page must not close an open
 * dropdown (Mantine closes on "touchstart" by default), so only a real tap or click
 * counts as outside: a tap gives a "mousedown", a scroll does not. And a dropdown
 * may change sides while open, so one that opened downwards flips up when the page
 * is scrolled or the keyboard comes up, instead of staying off-screen.
 */
export const popoverDefaults = { clickOutsideEvents: ['mousedown'], preventPositionChangeWhenVisible: false }

/** App theme: a calm primary colour, soft corners and bordered surfaces. */
export const theme = createTheme({
  primaryColor: 'teal',
  primaryShade: { light: 7, dark: 5 },
  defaultRadius: 'md',
  // Everything that takes a click shows the hand, like a link does. Mantine's own default is the arrow.
  // Rows and cards that open something are not controls: they carry data-clickable (see app.css).
  cursorType: 'pointer',
  fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif',
  headings: { fontWeight: '650' },
  components: {
    Card: Card.extend({ defaultProps: { withBorder: true, radius: 'md', padding: 'lg' } }),
    Paper: Paper.extend({ defaultProps: { radius: 'md' } }),
    TextInput: TextInput.extend({ defaultProps: { inputWrapperOrder } }),
    Textarea: Textarea.extend({ defaultProps: { inputWrapperOrder } }),
    Select: Select.extend({ defaultProps: { inputWrapperOrder } }),
    MultiSelect: MultiSelect.extend({ defaultProps: { inputWrapperOrder } }),
    NumberInput: NumberInput.extend({ defaultProps: { inputWrapperOrder } }),
    FileInput: FileInput.extend({ defaultProps: { inputWrapperOrder } }),
    Popover: Popover.extend({ defaultProps: popoverDefaults }),
    Menu: Menu.extend({ defaultProps: { clickOutsideEvents: ['mousedown', 'keydown'] } }),
    NavLink: NavLink.extend({ defaultProps: { variant: 'light' }, styles: { root: { borderRadius: 'var(--mantine-radius-md)' } } }),
  },
})
