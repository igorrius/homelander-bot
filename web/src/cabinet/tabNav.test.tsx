import { fireEvent, render, screen } from '@testing-library/react'
import { Link, MemoryRouter, useLocation, useNavigate } from 'react-router'
import { describe, expect, it } from 'vitest'
import { useTabLink } from './tabNav'

/** A bar with three sections, a page inside one, the address and the phone's back button. */
function Bar() {
  const tab = useTabLink()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  return (
    <>
      <Link {...tab('/my')}>home</Link>
      <Link {...tab('/my/feed')}>feed</Link>
      <Link {...tab('/my/polls')}>polls</Link>
      <Link to="/my/feed/7">post</Link>
      <button onClick={() => void navigate(-1)}>back</button>
      <output>{pathname}</output>
    </>
  )
}

function start() {
  // /before: where the app was opened from; back past the home page reaches it ("leaves the app").
  render(
    <MemoryRouter initialEntries={['/before', '/my']} initialIndex={1}>
      <Bar />
    </MemoryRouter>,
  )
  const at = () => screen.getByRole('status').textContent
  const click = (name: string) => fireEvent.click(screen.getByText(name))
  return { at, click }
}

describe('the bottom bar as tabs', () => {
  it('goes back from any section straight to home, then out', () => {
    const { at, click } = start()
    click('feed')
    click('polls')
    click('feed')
    expect(at()).toBe('/my/feed')
    click('back')
    expect(at()).toBe('/my')
    click('back')
    expect(at()).toBe('/before')
  })

  it('home from a section is a step back, leaving no second home behind', () => {
    const { at, click } = start()
    click('feed')
    click('polls')
    click('home')
    expect(at()).toBe('/my')
    click('back')
    expect(at()).toBe('/before')
  })

  it('a page inside a section is still a step of its own', () => {
    const { at, click } = start()
    click('feed')
    click('post')
    expect(at()).toBe('/my/feed/7')
    click('back')
    expect(at()).toBe('/my/feed')
    click('back')
    expect(at()).toBe('/my')
  })
})
