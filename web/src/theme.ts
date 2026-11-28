import { Card, createTheme, FileInput, MultiSelect, NavLink, NumberInput, Paper, Select, Textarea, TextInput } from '@mantine/core'

/**
 * Hints go under the field, not between the label and the field: fields side by
 * side then line up whether or not one of them has a hint.
 */
const inputWrapperOrder: ('label' | 'input' | 'description' | 'error')[] = ['label', 'input', 'description', 'error']

/** App theme: a calm primary colour, soft corners and bordered surfaces. */
export const theme = createTheme({
  primaryColor: 'teal',
  primaryShade: { light: 7, dark: 5 },
  defaultRadius: 'md',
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
    NavLink: NavLink.extend({ defaultProps: { variant: 'light' }, styles: { root: { borderRadius: 'var(--mantine-radius-md)' } } }),
  },
})
