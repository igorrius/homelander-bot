import { screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { i18n } from '../../i18n'
import { formatDateTime } from '../../lib/format'
import uk from '../../locales/uk.json'
import { callsTo, mockApi } from '../../test/api'
import { cabinetPost, feedCabinetModule, residentRoutes } from '../../test/fixtures'
import { currentLocation, renderApp } from '../../test/render'

const off = { status: 404, body: { error: { code: 'module_disabled' } } }
const posts = (from: number, n: number) => Array.from({ length: n }, (_, i) => cabinetPost({ id: from + i, body: `Post ${from + i}` }))
const routes = {
  ...residentRoutes,
  'GET /modules': { body: [feedCabinetModule] },
  'GET /feed/posts': { body: { items: posts(1, 5), nextCursor: null } },
}

describe('Cabinet feed', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('uk')
  })

  it('adds the feed to the navigation only while the module is on', async () => {
    mockApi(routes)
    renderApp('/my/feed/3')
    const nav = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
    const link = await within(nav).findByRole('link', { name: uk.cabinet.nav.feed })
    expect(link).toHaveAttribute('href', '/my/feed')
    expect(link).toHaveAttribute('aria-current', 'page')
    // The cabinet sits in the middle, the feed and the site beside it.
    const names = within(nav).getAllByRole('link').map((a) => a.textContent)
    expect(names).toEqual([uk.cabinet.nav.feed, uk.cabinet.nav.home, uk.cabinet.nav.site])
  })

  it('links a project\'s update to the project', async () => {
    mockApi({ ...routes, 'GET /feed/posts': { body: { items: [cabinetPost({ id: 9, body: 'Poles are in.', project: { id: 5, title: 'Cameras' } })], nextCursor: null } } })
    renderApp('/my/feed')
    const link = await screen.findByTestId('post-project')
    expect(link).toHaveTextContent(uk.cabinet.feed.project.replace('{{title}}', 'Cameras'))
    expect(link).toHaveAttribute('href', '/my/projects/5')
  })

  it('has no feed in the navigation while the module is off', async () => {
    mockApi({ ...residentRoutes, 'GET /feed/posts': off })
    renderApp('/my')
    const nav = await screen.findByRole('navigation', { name: uk.cabinet.nav.label })
    await screen.findByRole('heading', { name: uk.cabinet.myHome.title })
    expect(within(nav).queryByRole('link', { name: uk.cabinet.nav.feed })).not.toBeInTheDocument()
  })

  it('shows the latest three posts on top of the home with a link to all posts', async () => {
    mockApi(routes)
    const { user } = renderApp('/my')
    const card = await screen.findByTestId('cabinet-feed')
    expect(within(card).getAllByRole('article')).toHaveLength(3)
    expect(within(card).getByText('Post 1')).toBeInTheDocument()
    expect(within(card).queryByText('Post 4')).not.toBeInTheDocument()
    // It is the first card, above "My home".
    const home = screen.getByRole('heading', { name: uk.cabinet.myHome.title })
    expect(card.compareDocumentPosition(home) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    await user.click(within(card).getByRole('link', { name: uk.cabinet.feed.allPosts }))
    await waitFor(() => expect(currentLocation()).toBe('/my/feed'))
  })

  it('leaves the feed out of the home when the module is off or there are no posts', async () => {
    mockApi({ ...routes, 'GET /feed/posts': off })
    const { unmount } = renderApp('/my')
    await screen.findByRole('heading', { name: uk.cabinet.myHome.title })
    await waitFor(() => expect(screen.queryByText(uk.cabinet.feed.latest)).not.toBeInTheDocument())
    unmount()
    const { calls } = mockApi({ ...routes, 'GET /feed/posts': { body: { items: [], nextCursor: null } } })
    renderApp('/my')
    // The latest posts and the pinned ones.
    await waitFor(() => expect(callsTo(calls, 'GET /feed/posts')).toHaveLength(2))
    await screen.findByRole('heading', { name: uk.cabinet.myHome.title })
    expect(screen.queryByTestId('cabinet-feed')).not.toBeInTheDocument()
  })

  it('lists posts with author, date, text and image, and loads more by cursor', async () => {
    const first = [cabinetPost({ id: 30, body: 'Line one\nsee https://example.com/news', imageUrl: '/api/v1/feed/posts/30/image', authorName: 'Adam' }), ...posts(10, 19)]
    const { calls } = mockApi({
      ...routes,
      'GET /feed/posts': (req) =>
        req.query.get('cursor') === 'c1'
          ? { body: { items: [cabinetPost({ id: 5, body: 'Older post' })], nextCursor: null } }
          : { body: { items: first, nextCursor: 'c1' } },
    })
    const { user } = renderApp('/my/feed')
    expect(await screen.findByRole('heading', { name: uk.cabinet.feed.title })).toBeInTheDocument()
    const top = await screen.findByTestId('feed-post-30')
    expect(within(top).getByText('Adam')).toBeInTheDocument()
    expect(within(top).getByRole('link', { name: 'https://example.com/news' })).toHaveAttribute('target', '_blank')
    const img = within(top).getByRole('img', { name: uk.cabinet.feed.image })
    expect(img).toHaveAttribute('src', '/api/v1/feed/posts/30/image')
    expect(img).toHaveAttribute('loading', 'lazy')
    expect(within(top).getByRole('link', { name: new RegExp(uk.cabinet.feed.open) })).toHaveAttribute('href', '/my/feed/30')
    expect(screen.getAllByRole('article')).toHaveLength(20)
    await user.click(screen.getByRole('button', { name: uk.cabinet.feed.showMore }))
    expect(await screen.findByText('Older post')).toBeInTheDocument()
    expect(callsTo(calls, 'GET /feed/posts')[1]?.query.get('cursor')).toBe('c1')
    expect(screen.queryByRole('button', { name: uk.cabinet.feed.showMore })).not.toBeInTheDocument()
  })

  it('explains an empty feed', async () => {
    mockApi({ ...routes, 'GET /feed/posts': { body: { items: [], nextCursor: null } } })
    renderApp('/my/feed')
    expect(await screen.findByText(uk.cabinet.feed.empty)).toBeInTheDocument()
  })

  it('opens one post with a link back to the feed', async () => {
    mockApi({ ...routes, 'GET /feed/posts/7': { body: cabinetPost({ id: 7, body: 'Lift repair on Monday' }) } })
    const { user } = renderApp('/my/feed/7')
    expect(await screen.findByText('Lift repair on Monday')).toBeInTheDocument()
    expect(screen.getAllByRole('article')).toHaveLength(1)
    await user.click(screen.getByRole('link', { name: uk.cabinet.feed.back }))
    await waitFor(() => expect(currentLocation()).toBe('/my/feed'))
  })

  it('shows not found for a missing post and for the feed while the module is off', async () => {
    mockApi({ ...routes, 'GET /feed/posts/9': { status: 404, body: { error: { code: 'not_found' } } } })
    const { unmount } = renderApp('/my/feed/9')
    expect(await screen.findByText(uk.notFound.title)).toBeInTheDocument()
    unmount()
    mockApi({ ...residentRoutes, 'GET /feed/posts': off, 'GET /feed/posts/7': off })
    const second = renderApp('/my/feed')
    expect(await screen.findByText(uk.notFound.title)).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: uk.cabinet.nav.label })).toBeInTheDocument()
    second.unmount()
    renderApp('/my/feed/7')
    expect(await screen.findByText(uk.notFound.title)).toBeInTheDocument()
  })

  describe('important posts', () => {
    const until = '2026-12-03T16:00:00Z'
    const pinnedA = cabinetPost({ id: 50, body: 'Water is off', important: true, pinned: true, relevantUntil: until, publishedAt: '2026-11-20T10:00:00Z' })
    const feedWith = (pinned: ReturnType<typeof cabinetPost>[], latest: ReturnType<typeof cabinetPost>[]) => ({
      ...routes,
      'GET /feed/posts': (req: { query: URLSearchParams }) => ({ body: { items: req.query.get('pinned') === '1' ? pinned : latest, nextCursor: null } }),
    })
    const bodies = (card: HTMLElement) => within(card).getAllByRole('article').map((a) => a.textContent)

    it('puts pinned posts first on the home card, each once', async () => {
      mockApi(feedWith([pinnedA], [cabinetPost({ id: 1, body: 'Post 1' }), pinnedA, cabinetPost({ id: 2, body: 'Post 2' }), cabinetPost({ id: 3, body: 'Post 3' })]))
      renderApp('/my')
      const card = await screen.findByTestId('cabinet-feed')
      await screen.findByText('Water is off')
      const got = bodies(card)
      expect(got.map((x) => /Water is off|Post \d/.exec(x ?? '')?.[0])).toEqual(['Water is off', 'Post 1', 'Post 2'])
    })

    it('marks important posts and highlights only pinned ones', async () => {
      const old = cabinetPost({ id: 60, body: 'Power was off', important: true })
      mockApi(feedWith([pinnedA], [pinnedA, old]))
      renderApp('/my/feed')
      const pinned = (await screen.findByText('Water is off')).closest('article')!
      expect(within(pinned).getByLabelText(uk.cabinet.feed.important)).toBeInTheDocument()
      expect(pinned).toHaveAttribute('data-pinned', 'true')
      expect(within(pinned).getByText(i18n.t('cabinet.feed.until', { date: formatDateTime(until, 'uk') }))).toBeInTheDocument()
      const past = screen.getByText('Power was off').closest('article')!
      expect(within(past).getByLabelText(uk.cabinet.feed.important)).toBeInTheDocument()
      expect(past).not.toHaveAttribute('data-pinned')
    })

    it('shows the home card when only a pinned post exists', async () => {
      mockApi(feedWith([pinnedA], []))
      renderApp('/my')
      const card = await screen.findByTestId('cabinet-feed')
      await waitFor(() => expect(within(card).getAllByRole('article')).toHaveLength(1))
    })
  })
})
