import { fireEvent, render, screen } from '@testing-library/react'
import { Link, MemoryRouter, useLocation, useNavigate } from 'react-router'
import { describe, expect, it } from 'vitest'
import { planTab, useTabs } from './appHistory'

describe('planTab', () => {
  const plan = (paths: string[], to: string, home: string) => planTab(paths, paths.length - 1, to, home)

  it('opens a section from the main page as a step', () => {
    expect(plan(['/'], '/my', '/')).toEqual({ kind: 'push' })
    expect(plan(['/', '/my', '/admin'], '/admin/users', '/admin')).toEqual({ kind: 'push' })
  })

  it('puts a section in the place of the one that was open, however deep it went', () => {
    expect(plan(['/', '/my/feed'], '/my/polls', '/')).toEqual({ kind: 'replace', at: 1 })
    expect(plan(['/', '/my/feed', '/my/feed/7'], '/my/polls', '/')).toEqual({ kind: 'replace', at: 1 })
    expect(plan(['/', '/admin', '/admin/users', '/admin/users/5'], '/admin/chats', '/admin')).toEqual({ kind: 'replace', at: 2 })
  })

  it('goes back to the main page or a section already open underneath', () => {
    expect(plan(['/', '/novyny', '/osbb'], '/', '/')).toEqual({ kind: 'back', at: 0 })
    expect(plan(['/', '/my', '/admin', '/admin/users'], '/my', '/')).toEqual({ kind: 'back', at: 1 })
    expect(plan(['/', '/my', '/admin', '/admin/users'], '/', '/')).toEqual({ kind: 'back', at: 0 })
    expect(plan(['/', '/admin', '/admin/users', '/admin/users/5'], '/admin/users', '/admin')).toEqual({ kind: 'back', at: 2 })
  })

  it('does not add the page that is already open', () => {
    expect(plan(['/'], '/', '/')).toEqual({ kind: 'replace', at: 0 })
    expect(plan(['/', '/my'], '/my', '/')).toEqual({ kind: 'replace', at: 1 })
  })

  it('looks for the panel’s main page only in the current visit to the panel', () => {
    expect(plan(['/admin', '/my', '/admin/users'], '/admin/chats', '/admin')).toEqual({ kind: 'replace', at: 2 })
  })

  it('opened on a deep link, takes the place of the visit to that area', () => {
    expect(plan(['/my/feed', '/my/feed/7'], '/my/polls', '/')).toEqual({ kind: 'replace', at: 0 })
    expect(plan(['/', '/admin/users', '/admin/users/5'], '/admin', '/admin')).toEqual({ kind: 'replace', at: 1 })
  })
})

// jsdom has no Navigation API, so this is also an older browser: the rule from the last step only.
// The whole rule on a real browser history is checked by scripts/back-check.mjs.
describe('tabs without the Navigation API', () => {
  function Bar() {
    const { link } = useTabs('/my')
    const navigate = useNavigate()
    return (
      <>
        <Link {...link('/my/feed')}>feed</Link>
        <Link {...link('/my/polls')}>polls</Link>
        <button onClick={() => void navigate(-1)}>back</button>
        <output>{useLocation().pathname}</output>
      </>
    )
  }

  it('goes back from any section to the main page, then out', () => {
    render(
      <MemoryRouter initialEntries={['/before', '/my']} initialIndex={1}>
        <Bar />
      </MemoryRouter>,
    )
    const click = (name: string) => fireEvent.click(screen.getByText(name))
    click('feed')
    click('polls')
    click('polls')
    expect(screen.getByRole('status')).toHaveTextContent('/my/polls')
    click('back')
    expect(screen.getByRole('status').textContent).toBe('/my')
    click('back')
    expect(screen.getByRole('status').textContent).toBe('/before')
  })
})
