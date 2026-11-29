import { Typography } from '@mantine/core'
import { useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import classes from './RenderedPage.module.css'

const idPrefix = 'r-'
const highlightMs = 2500

/**
 * HTML of a simple page as the server rendered it (safe: no raw HTML from
 * authors), in our typography. With linkBase every numbered item and
 * heading gets a button that copies linkBase#<anchor>; hash ("#3.2")
 * scrolls to that anchor and highlights it.
 */
export function RenderedPage({ html, linkBase, hash }: { html: string; linkBase?: string; hash?: string }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLDivElement>(null)
  const copyLabel = t('simplePage.copyLink')

  useEffect(() => {
    const root = ref.current
    if (!root || !linkBase) return
    const buttons: HTMLButtonElement[] = []
    for (const el of root.querySelectorAll<HTMLElement>(`[id^="${idPrefix}"]`)) {
      const anchor = el.id.slice(idPrefix.length)
      const b = document.createElement('button')
      b.type = 'button'
      b.className = 'pm-copy'
      b.textContent = '#'
      b.setAttribute('aria-label', copyLabel)
      b.title = copyLabel
      b.addEventListener('click', () => {
        void navigator.clipboard?.writeText(`${linkBase}#${anchor}`)
        b.dataset.copied = ''
        window.setTimeout(() => delete b.dataset.copied, 1500)
      })
      // At the end of an item's own text (before a nested list), or of a heading.
      const block = el.querySelector(':scope > p') ?? el
      const nested = block === el ? el.querySelector(':scope > ol, :scope > ul') : null
      block.insertBefore(b, nested)
      buttons.push(b)
    }
    return () => buttons.forEach((b) => b.remove())
  }, [html, linkBase, copyLabel])

  useEffect(() => {
    if (!hash || hash.length < 2) return
    let anchor = hash.slice(1)
    try {
      anchor = decodeURIComponent(anchor)
    } catch {
      // keep it as it is
    }
    // getElementById, not querySelector: "3.2" would read as a class there.
    const el = document.getElementById(idPrefix + anchor)
    if (!el || !ref.current?.contains(el)) return
    el.scrollIntoView({ block: 'start' })
    el.classList.add('pm-hl')
    const timer = window.setTimeout(() => el.classList.remove('pm-hl'), highlightMs)
    return () => window.clearTimeout(timer)
  }, [html, hash])

  return (
    <Typography className={classes.root}>
      <div ref={ref} dangerouslySetInnerHTML={{ __html: html }} />
    </Typography>
  )
}
