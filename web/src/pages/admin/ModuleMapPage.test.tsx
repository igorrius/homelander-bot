import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'
import type { ModuleMap } from '../../api/installedModules'
import { graphOf, layout } from '../../components/moduleMap/graph'
import { i18n } from '../../i18n'
import uk from '../../locales/uk.json'
import { mockApi } from '../../test/api'
import { adminRoutes } from '../../test/fixtures'
import { renderApp } from '../../test/render'

const mod = (code: string, name: string, over = {}) => ({ code, name: { uk: name }, version: '1.0.0', state: 'on' as const, http: [], webhooks: [], ...over })
const map: ModuleMap = {
  modules: [mod('meter', 'Лічильник', { webhooks: ['level'] }), mod('gate', 'Ворота'), mod('camera', 'Камера', { state: 'paused' }), mod('log', 'Журнал'), mod('alone', 'Сам')],
  rules: [{ id: 'rule:1', name: 'Мало води' }],
  links: [
    { kind: 'event', from: 'meter', to: 'gate', on: 'meter.low' },
    { kind: 'event', from: 'meter', to: 'rule:1', on: 'meter.low' },
    { kind: 'call', from: 'gate', to: 'camera', on: 'photo', problem: 'off' },
    { kind: 'event', from: 'gate', to: 'log', on: 'gate.opened' },
    { kind: 'event', from: 'gate', to: 'log', on: 'gate.closed', problem: 'missing' },
  ],
}

describe('ModuleMapPage', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('says what a module needs, who needs it and what is broken', async () => {
    mockApi({ ...adminRoutes, 'GET /admin/module-map': { body: map } })
    renderApp('/admin/modules/map?module=gate')
    const box = await screen.findByTestId('map-details')
    expect(within(box).getByText('Подія: meter.low')).toBeInTheDocument()
    expect(within(box).getByText('Виклик: photo')).toBeInTheDocument()
    // Turning it off stops the journal, not the camera it calls.
    expect(within(screen.getByTestId('if-off')).getByText('«Журнал» не отримуватиме подію gate.opened.')).toBeInTheDocument()
    expect(screen.getByTestId('if-off').textContent).not.toContain('Камера')
    const broken = screen.getByTestId('map-broken')
    expect(within(broken).getByText('«Ворота» викликає camera.photo модуля «Камера», а він не працює.')).toBeInTheDocument()
    expect(within(broken).getByText('«Журнал» чекає на подію gate.closed, але жоден модуль її не надсилає.')).toBeInTheDocument()
    expect(within(box).getByRole('link', { name: uk.admin.trace.title })).toHaveAttribute('href', '/admin/modules/trace?module=gate')
  })

  it('is a list on a narrow screen', async () => {
    const real = window.matchMedia
    window.matchMedia = (q: string) => ({ ...real(q), matches: q.includes('max-width: 75em') })
    try {
      mockApi({ ...adminRoutes, 'GET /admin/module-map': { body: map } })
      renderApp('/admin/modules/map')
      const cards = await screen.findAllByTestId('map-module')
      expect(cards).toHaveLength(5)
      expect(screen.queryByTestId('module-map-canvas')).not.toBeInTheDocument()
      await userEvent.click(within(cards[0]).getByRole('button'))
      expect(within(cards[0]).getByText('Правило «Мало води» не відкриватиме звернень.')).toBeInTheDocument()
    } finally {
      window.matchMedia = real
    }
  })
})

describe('the built-in parts on the map', () => {
  it('are named, and stand as off when the module is turned off', async () => {
    await i18n.changeLanguage('uk')
    const links: ModuleMap['links'] = [
      { kind: 'event', from: 'core:requests', to: 'gate', on: 'request.closed' },
      { kind: 'event', from: 'core:people', to: 'gate', on: 'user.deactivated' },
      { kind: 'call', from: 'gate', to: 'core:vehicles', on: 'vehicles.call', problem: 'off' },
    ]
    mockApi({ ...adminRoutes, 'GET /admin/module-map': { body: { ...map, rules: [], links } } })
    renderApp('/admin/modules/map?module=gate')
    const box = await screen.findByTestId('map-details')
    expect(within(box).getByText(uk.modules.requests.name)).toBeInTheDocument()
    expect(within(box).getByText(uk.admin.map.part.people)).toBeInTheDocument()
    expect(within(screen.getByTestId('map-broken')).getByText('«Ворота» викликає vehicles.call модуля «Автомобілі», а він не працює.')).toBeInTheDocument()
    const { nodes } = graphOf({ ...map, links }, i18n.t, 'uk')
    expect(nodes.filter((n) => n.kind === 'core').map((n) => [n.label, n.running]))
      .toEqual([[uk.modules.requests.name, true], [uk.admin.map.part.people, true], [uk.modules.vehicles.name, false]])
  })
})

describe('the map layout', () => {
  it('leads arrows to the right and survives a circle', () => {
    const { nodes, arrows } = graphOf({ ...map, links: [...map.links, { kind: 'data', from: 'log', to: 'gate', on: 'log.last' }] }, i18n.t, 'uk')
    const at = layout(nodes, arrows)
    const x = (id: string) => at.get(id)!.x
    expect(at.size).toBe(nodes.length)
    expect(x('in:meter')).toBe(x('module:meter'))
    expect(at.get('in:meter')!.y).toBeLessThan(at.get('module:meter')!.y)
    expect(x('module:meter')).toBeLessThan(x('module:gate'))
    expect(x('module:gate')).toBeLessThan(x('module:log'))
    expect(new Set([...at.values()].map((p) => `${p.x} ${p.y}`)).size).toBe(nodes.length)
  })
})
