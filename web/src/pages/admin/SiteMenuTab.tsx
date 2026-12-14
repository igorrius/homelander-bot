import { ActionIcon, Alert, Badge, Button, Card, Group, Select, Stack, Text, Title } from '@mantine/core'
import { IconArrowDown, IconArrowUp, IconCheck } from '@tabler/icons-react'
import { useQueries } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSaveSiteMenu } from '../../api/admin'
import { api } from '../../api/client'
import { type InstalledModuleView, pickText, qki, useInstalledModules } from '../../api/installedModules'
import type { Site } from '../../api/types'
import { defaultMenu, orderItems, parseActionItem, SIDE_SLOTS } from '../../cabinet/bottomBar'
import { useCabinetSections } from '../../cabinet/sections'
import { errorText } from '../../lib/errors'

interface Item {
  id: string
  label: string
}

/** The module actions the installed modules offer, as middle-button items. */
function useActionItems(): Item[] {
  const { i18n } = useTranslation()
  const installed = useInstalledModules()
  const codes = (installed.data?.items ?? []).filter((m) => m.enabled).map((m) => m.code)
  const views = useQueries({
    queries: codes.map((code) => ({ queryKey: qki.one(code), queryFn: () => api<InstalledModuleView>(`/admin/installed-modules/${code}`) })),
  })
  return views.flatMap((v) => {
    const m = v.data
    if (!m) return []
    const name = pickText(m.manifest.name, i18n.language) || m.module.code
    return (m.manifest.actions ?? []).map((a) => ({ id: `action:${m.module.code}:${a.name}`, label: `${name}: ${pickText(a.label, i18n.language) || a.name}` }))
  })
}

/**
 * The residents' bottom bar on phones: which item sits on the raised middle button (a page, or a
 * module's action) and the order of the rest; what does not fit goes behind "More".
 */
export function SiteMenuTab({ site }: { site: Site }) {
  const { t } = useTranslation()
  const save = useSaveSiteMenu()
  const saved = site.mobileMenu ?? defaultMenu
  const [center, setCenter] = useState(saved.center)
  const [order, setOrder] = useState<string[]>(saved.order)
  const [done, setDone] = useState(false)
  const pages: Item[] = [
    ...useCabinetSections().map((s) => ({ id: s.key, label: s.label ?? t(s.labelKey) })),
    { id: 'site', label: t('cabinet.nav.site') },
  ]
  const actions = useActionItems()
  const action = parseActionItem(center)
  // A saved action the list does not offer (yet, or any more) still shows as chosen.
  const actionItems = action && !actions.some((a) => a.id === center) ? [...actions, { id: center, label: `${action.module}: ${action.name}` }] : actions
  const rest = orderItems(pages.filter((p) => p.id !== center), order)
  const move = (i: number, by: number) => {
    const ids = rest.map((r) => r.id)
    ;[ids[i], ids[i + by]] = [ids[i + by], ids[i]]
    setOrder(ids)
    setDone(false)
  }
  // Beside the middle button: SIDE_SLOTS, or one less and "More" when they don't fit.
  const inMore = new Set(rest.length > SIDE_SLOTS ? rest.slice(SIDE_SLOTS - 1).map((m) => m.id) : [])
  const submit = () => {
    setDone(false)
    save.mutate({ center, order: rest.map((r) => r.id) }, { onSuccess: () => setDone(true) })
  }
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack>
        <div>
          <Title order={3} size="h4">{t('admin.site.menu.title')}</Title>
          <Text size="sm" c="dimmed">{t('admin.site.menu.hint')}</Text>
        </div>
        <Select label={t('admin.site.menu.center')} description={t('admin.site.menu.centerHint')} value={center} allowDeselect={false}
          onChange={(v) => { setCenter(v ?? 'cabinet'); setDone(false) }}
          data={[
            { group: t('admin.site.menu.pages'), items: pages.map((p) => ({ value: p.id, label: p.label })) },
            ...(actionItems.length > 0 ? [{ group: t('admin.site.menu.actions'), items: actionItems.map((a) => ({ value: a.id, label: a.label })) }] : []),
          ]} />
        {action && <Text size="xs" c="dimmed">{t('admin.site.menu.actionHint')}</Text>}
        <div>
          <Text fw={500} size="sm">{t('admin.site.menu.order')}</Text>
          <Text size="xs" c="dimmed" mb="xs">{t('admin.site.menu.orderHint')}</Text>
          <Stack gap={4} data-testid="menu-order">
            {rest.map((r, i) => (
              <Group key={r.id} gap="xs" wrap="nowrap" px="sm" py={6} style={{ border: '1px solid var(--mantine-color-default-border)', borderRadius: 8 }}>
                <Text size="sm" style={{ flex: 1 }}>{r.label}</Text>
                {inMore.has(r.id) && <Badge variant="light" color="gray" size="sm">{t('admin.site.menu.inMore')}</Badge>}
                <ActionIcon variant="subtle" color="gray" disabled={i === 0} onClick={() => move(i, -1)} aria-label={t('admin.site.menu.up', { item: r.label })}>
                  <IconArrowUp size={16} />
                </ActionIcon>
                <ActionIcon variant="subtle" color="gray" disabled={i === rest.length - 1} onClick={() => move(i, 1)} aria-label={t('admin.site.menu.down', { item: r.label })}>
                  <IconArrowDown size={16} />
                </ActionIcon>
              </Group>
            ))}
          </Stack>
        </div>
        {save.error && <Alert color="red">{errorText(t, save.error)}</Alert>}
        <Group>
          <Button onClick={submit} loading={save.isPending}>{t('admin.site.menu.save')}</Button>
          {done && <Group gap={4} c="teal"><IconCheck size={16} /><Text size="sm">{t('admin.site.menu.saved')}</Text></Group>}
        </Group>
      </Stack>
    </Card>
  )
}
