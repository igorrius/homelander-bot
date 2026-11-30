// The Homelander presentation: scales each 1920×1080 slide to its frame, and runs the
// full-screen "present" mode (arrows, space, click or swipe to move; Esc to leave).
(() => {
  const root = document.documentElement
  const body = document.body
  const frames = [...document.querySelectorAll('.frame')]
  const hint = document.querySelector('.hint')
  const wide = () => innerWidth >= 900
  let current = 0

  function fit() {
    if (body.classList.contains('present')) {
      const s = Math.min(innerWidth / 1920, innerHeight / 1080)
      root.style.setProperty('--scale', s)
      root.style.setProperty('--ox', `${(innerWidth - 1920 * s) / 2}px`)
      root.style.setProperty('--oy', `${(innerHeight - 1080 * s) / 2}px`)
    } else {
      root.style.setProperty('--scale', wide() ? frames[0].clientWidth / 1920 : 1)
      root.style.setProperty('--ox', '0px')
      root.style.setProperty('--oy', '0px')
    }
  }

  function show(i) {
    current = Math.max(0, Math.min(frames.length - 1, i))
    frames.forEach((f, k) => f.classList.toggle('active', k === current))
    if (hint) hint.textContent = `${current + 1} / ${frames.length}`
    history.replaceState(null, '', `#${current + 1}`)
  }

  function present(on) {
    if (on) {
      // Start from the slide nearest the top of the window.
      const top = frames.findIndex((f) => f.getBoundingClientRect().bottom > 80)
      body.classList.add('present')
      show(top < 0 ? 0 : top)
      root.requestFullscreen?.().catch(() => {})
    } else {
      body.classList.remove('present')
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {})
      fit()
      frames[current].scrollIntoView({ block: 'center' })
      return
    }
    fit()
  }

  document.querySelector('[data-present]')?.addEventListener('click', (e) => {
    e.stopPropagation()
    present(true)
  })

  document.addEventListener('keydown', (e) => {
    if (!body.classList.contains('present')) return
    if (['ArrowRight', 'ArrowDown', 'PageDown', ' ', 'Enter'].includes(e.key)) show(current + 1)
    else if (['ArrowLeft', 'ArrowUp', 'PageUp', 'Backspace'].includes(e.key)) show(current - 1)
    else if (e.key === 'Home') show(0)
    else if (e.key === 'End') show(frames.length - 1)
    else if (e.key === 'Escape') present(false)
    else return
    e.preventDefault()
  })

  document.addEventListener('click', (e) => {
    if (!body.classList.contains('present') || e.target.closest('a')) return
    show(current + (e.clientX > innerWidth / 3 ? 1 : -1))
  })

  let touchX = null
  document.addEventListener('touchstart', (e) => { touchX = e.touches[0].clientX }, { passive: true })
  document.addEventListener('touchend', (e) => {
    if (!body.classList.contains('present') || touchX === null) return
    const dx = e.changedTouches[0].clientX - touchX
    if (Math.abs(dx) > 40) show(current + (dx < 0 ? 1 : -1))
    touchX = null
  })

  document.addEventListener('fullscreenchange', () => {
    if (!document.fullscreenElement && body.classList.contains('present')) present(false)
    else fit()
  })

  addEventListener('resize', fit)
  fit()

  // A link to #5 opens on that slide.
  const n = parseInt(location.hash.slice(1), 10)
  if (n > 1 && n <= frames.length) frames[n - 1].scrollIntoView()
})()
