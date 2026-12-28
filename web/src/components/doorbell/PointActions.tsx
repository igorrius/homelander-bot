import { Card, Checkbox, Stack, Switch, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { PointAction } from '../../api/doorbell'
import { pickText } from '../../api/installedModules'
import type { MyAction } from '../../api/moduleActions'

const same = (a: { module: string; action: string }) => (b: { module: string; action: string }) => a.module === b.module && a.action === b.action

/** Which of the modules' actions a place's code offers, and which of them lets a visitor in. */
export function PointActions({ offered, value, onChange }: { offered: readonly MyAction[]; value: readonly PointAction[]; onChange(v: PointAction[]): void }) {
  const { t, i18n } = useTranslation()
  const all = [
    ...offered.map((o) => ({ module: o.module, action: o.name, moduleName: o.moduleName, label: o.label, available: true })),
    // Chosen before, and not offered now: its module is off, or the person may not use it.
    ...value.filter((v) => !offered.some((o) => o.module === v.module && o.name === v.action)).map((v) => ({ ...v, available: false })),
  ]
  return (
    <Stack gap="xs">
      {all.map((a) => {
        const on = value.find(same(a))
        const id = `${a.module}-${a.action}`
        return (
          <Card key={id} withBorder padding="sm">
            <Stack gap="xs">
              <Checkbox checked={!!on} data-testid={`action-${id}`} label={pickText(a.label ?? {}, i18n.language) || a.action}
                description={(pickText(a.moduleName ?? {}, i18n.language) || a.module) + (a.available ? '' : `. ${t('doorbell.actions.unavailable')}`)}
                onChange={(e) => onChange(e.currentTarget.checked ? [...value, { module: a.module, action: a.action, opens: true }] : value.filter((v) => !same(a)(v)))} />
              {on && (
                <Switch size="sm" ml={32} checked={on.opens} label={t('doorbell.actions.opens')} data-testid={`opens-${id}`}
                  onChange={(e) => { const opens = e.currentTarget.checked; onChange(value.map((v) => (same(a)(v) ? { ...v, opens } : v))) }} />
              )}
            </Stack>
          </Card>
        )
      })}
      {all.some((a) => value.some(same(a))) && <Text size="xs" c="dimmed">{t('doorbell.actions.opensHint')}</Text>}
    </Stack>
  )
}
