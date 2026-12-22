import { Box, Button, Drawer, Group, Modal, NavLink, Notification, Portal, Stack, Text, UnstyledButton } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconDots } from '@tabler/icons-react'
import { type MouseEvent, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation } from 'react-router'
import { pickText } from '../api/installedModules'
import { useRunAction } from '../api/moduleActions'
import { actionOutcome } from './actionOutcome'
import { layoutBar } from './bottomBar'
import { BOTTOM_BAR_HEIGHT, type NavItem, useResidentNav } from './residentNav'
import { type TabLinkProps, useTabs } from '../lib/appHistory'
import { CABINET, useStartPath } from './startPage'

/** The bar's links as tabs, "home" being the page the app opens on (the middle button's). */
function useBarTabLink() {
  return useTabs(useStartPath() ?? CABINET).link
}

/** The raised middle button's size. */
const CENTER_SIZE = 56
/** Room under the labels, the same for every button so they line up. */
const LABEL_BOTTOM = 8

function SideButton({ item, onClick }: { item: NavItem; onClick?: () => void }) {
  const tab = useBarTabLink()
  const IconC = item.icon
  const c = item.active ? 'teal' : 'dimmed'
  const style = { display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'flex-end', gap: 2, minWidth: 0, paddingBottom: LABEL_BOTTOM } as const
  const inner = (
    <>
      <IconC size={24} stroke={item.active ? 2 : 1.6} />
      <Text fz={11} fw={item.active ? 650 : 500} truncate maw="100%">{item.label}</Text>
    </>
  )
  if (item.to !== undefined) {
    return (
      <UnstyledButton component={Link} {...tab(item.to)} aria-current={item.active ? 'page' : undefined} h="100%" c={c} style={style}>
        {inner}
      </UnstyledButton>
    )
  }
  return (
    <UnstyledButton onClick={onClick} aria-haspopup="dialog" h="100%" c={c} style={style}>
      {inner}
    </UnstyledButton>
  )
}

/** An entry of the "More" sheet: a bar link like the others; it also closes the sheet. */
function MoreLink({ item, link, close }: { item: NavItem; link: TabLinkProps; close: () => void }) {
  const { onClick, ...rest } = link
  return (
    <NavLink component={Link} {...rest} label={item.label} leftSection={<item.icon size={20} stroke={1.6} />}
      active={item.active} aria-current={item.active ? 'page' : undefined}
      onClick={(e: MouseEvent) => {
        onClick(e)
        close()
      }} />
  )
}

/** The raised round button in the middle: a page, or a module action run on the spot. */
function CenterButton({ item, onRun, running }: { item: NavItem; onRun: () => void; running: boolean }) {
  const tab = useBarTabLink()
  const IconC = item.icon
  const ring = '0 0 0 5px var(--mantine-color-body)'
  const circle = (
    <Box data-testid="bar-center-circle" w={CENTER_SIZE} h={CENTER_SIZE} bg="teal.6" c="white"
      style={{ flexShrink: 0, borderRadius: '50%', display: 'flex', alignItems: 'center', justifyContent: 'center', boxShadow: `${ring}, 0 6px 14px rgba(12, 166, 120, 0.35)`, transform: 'translateY(-6px)', opacity: running ? 0.7 : 1 }}>
      <IconC size={28} stroke={1.9} />
    </Box>
  )
  const style = { display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'flex-end', gap: 2, minWidth: 0, paddingBottom: LABEL_BOTTOM } as const
  const label = <Text fz={11} fw={700} c="teal" truncate maw="100%" style={{ flexShrink: 0 }}>{item.label}</Text>
  if (item.to !== undefined) {
    return (
      <UnstyledButton component={Link} {...tab(item.to)} aria-current={item.active ? 'page' : undefined} h="100%" style={style} data-testid="bar-center">
        {circle}
        {label}
      </UnstyledButton>
    )
  }
  return (
    <UnstyledButton onClick={onRun} disabled={running} h="100%" style={style} data-testid="bar-center">
      {circle}
      {label}
    </UnstyledButton>
  )
}

/**
 * The phone bottom bar: the community's chosen item on a raised round button in the middle, two
 * buttons on each side, and what does not fit behind "More" (which lights up when the current page
 * is one of them). The cabinet shows it, and so does the site for a signed-in resident.
 */
export function ResidentBottomBar({ label, onSite = false }: { label: string; onSite?: boolean }) {
  const { t, i18n } = useTranslation()
  const { items, centerId } = useResidentNav(onSite)
  const [opened, { open, close }] = useDisclosure(false)
  const { pathname } = useLocation()
  // Close the sheet when a link in it is followed.
  useEffect(close, [pathname, close])
  const run = useRunAction()
  const [asking, setAsking] = useState(false)
  const [result, setResult] = useState<{ color: string; text: string } | null>(null)
  const { center, side, more } = layoutBar(items, { center: centerId, order: [] }, centerId)
  const moreLabel = t('cabinet.nav.more')
  const buttons: NavItem[] = more.length > 0 ? [...side, { id: '__more', icon: IconDots, label: moreLabel, active: more.some((e) => e.active) }] : side
  const half = Math.ceil(buttons.length / 2)
  const left = buttons.slice(0, half)
  const right = buttons.slice(half)
  const cols = center ? 2 * half + 1 : buttons.length
  const action = center?.action
  const call = () => {
    if (!action) return
    setAsking(false)
    setResult(null)
    const name = center.label
    run.mutate({ module: action.module, name: action.name }, {
      onSuccess: (res) => setResult(actionOutcome(t, name, res)),
      onError: (err) => setResult(actionOutcome(t, name, undefined, err)),
    })
  }
  const tab = useBarTabLink()
  const side_ = (e: NavItem) => <SideButton key={e.id} item={e} onClick={e.id === '__more' ? open : undefined} />
  return (
    <Box component="nav" aria-label={label} h="100%">
      <Box h="100%" style={{ display: 'grid', gridTemplateRows: 'minmax(0, 1fr)', gridTemplateColumns: `repeat(${Math.max(cols, 1)}, minmax(0, 1fr))` }}>
        {left.map(side_)}
        {center && <CenterButton item={center} running={run.isPending} onRun={() => (action?.confirm ? setAsking(true) : call())} />}
        {right.map(side_)}
        {center && Array.from({ length: half - right.length }, (_, i) => <span key={`gap${i}`} />)}
      </Box>
      <Drawer opened={opened} onClose={close} position="bottom" title={moreLabel} radius="md" styles={{ content: { height: 'auto', maxHeight: '80dvh' } }}>
        <Stack gap={2} pb="calc(var(--mantine-spacing-sm) + env(safe-area-inset-bottom))">
          {more.map((e) => (
            <MoreLink key={e.id} item={e} link={tab(e.to ?? '/my')} close={close} />
          ))}
        </Stack>
      </Drawer>
      {action && (
        <Modal opened={asking} onClose={() => setAsking(false)} title={center.label} centered>
          <Stack>
            <Text>{pickText(action.description, i18n.language) || t('cabinet.actions.confirm')}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setAsking(false)}>{t('cabinet.actions.cancel')}</Button>
              <Button onClick={call}>{t('cabinet.actions.yes')}</Button>
            </Group>
          </Stack>
        </Modal>
      )}
      {result && (
        <Portal>
          <Box pos="fixed" left={12} right={12} style={{ bottom: `calc(${BOTTOM_BAR_HEIGHT + 16}px + env(safe-area-inset-bottom))`, zIndex: 300 }}>
            <Notification color={result.color} withBorder onClose={() => setResult(null)} data-testid="bar-action-result">
              {result.text}
            </Notification>
          </Box>
        </Portal>
      )}
    </Box>
  )
}

