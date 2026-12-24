import { ActionIcon, Group, Textarea, Tooltip, type TextareaProps } from '@mantine/core'
import { IconBold, IconList } from '@tabler/icons-react'
import { useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

function Tool({ label, onUse, children }: { label: string; onUse(): void; children: ReactNode }) {
  return (
    <Tooltip label={label}>
      <ActionIcon variant="subtle" color="gray" size="sm" aria-label={label} onMouseDown={(e) => e.preventDefault()}
        onClick={(e) => { e.preventDefault(); onUse() }}>{children}</ActionIcon>
    </Tooltip>
  )
}

/** A text with the two things the sheet can show, bold and lists, each a button away. */
export function MarkdownArea({ value, onChange, label, disabled, ...props }: Omit<TextareaProps, 'value' | 'onChange'> & { value: string; onChange(v: string): void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLTextAreaElement>(null)
  const edit = (f: (selected: string) => string, wholeLines: boolean) => {
    const el = ref.current
    if (!el) return
    let [from, to] = [el.selectionStart, el.selectionEnd]
    if (wholeLines) {
      from = value.lastIndexOf('\n', from - 1) + 1
      const end = value.indexOf('\n', to)
      to = end < 0 ? value.length : end
    }
    const put = f(value.slice(from, to))
    onChange(value.slice(0, from) + put + value.slice(to))
    requestAnimationFrame(() => {
      el.focus()
      el.setSelectionRange(from, from + put.length)
    })
  }
  const bold = () => edit((s) => (/^\*\*[^]*\*\*$/.test(s) ? s.slice(2, -2) : `**${s || t('meetings.question.boldSample')}**`), false)
  const list = () => edit((s) => s.split('\n').map((l) => (l.startsWith('- ') ? l.slice(2) : `- ${l}`)).join('\n'), true)
  return (
    <Textarea {...props} ref={ref} value={value} disabled={disabled} autosize onChange={(e) => onChange(e.currentTarget.value)}
      styles={{ label: { width: '100%' } }} aria-label={typeof label === 'string' ? label : undefined}
      label={
        <Group justify="space-between" wrap="nowrap" component="span">
          <span>{label}</span>
          {!disabled && (
            <Group gap={2} component="span">
              <Tool label={t('meetings.question.bold')} onUse={bold}><IconBold size={16} /></Tool>
              <Tool label={t('meetings.question.list')} onUse={list}><IconList size={16} /></Tool>
            </Group>
          )}
        </Group>
      } />
  )
}
