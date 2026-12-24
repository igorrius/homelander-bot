import { Loader, Modal, Stack, Text, Title } from '@mantine/core'
import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'
import { api } from '../api/client'
import { useSite } from '../api/public'
import type { Site } from '../api/types'
import { forgetInput, hasUnsavedInput, useDownSince } from '../lib/outage'

/** An update longer than this is no usual one, and the text stops promising a minute. */
const LONG_MS = 2 * 60_000

const buildKey = (b: Site['build']) => `${b.version} ${b.commit}`

/**
 * The update screen: covers the page while the service is away (see lib/outage) and leaves by itself.
 * Then the page loads again if a new version came, or, when something was typed on it, stays as it is and
 * only fetches its data again.
 */
export function ServiceOutage({ reload = () => window.location.reload() }: { reload?: () => void }) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const { pathname } = useLocation()
  const downSince = useDownSince()
  const [long, setLong] = useState(false)

  // The version this page's own code came with: the first one it hears of.
  const build = useSite().data?.build
  const loaded = useRef<string | null>(null)
  useEffect(() => {
    if (build) loaded.current ??= buildKey(build)
  }, [build])

  useEffect(() => forgetInput(), [pathname])

  const act = useRef({ reload })
  useEffect(() => {
    act.current = { reload }
  })
  useEffect(() => {
    if (downSince === null) return
    const timer = setTimeout(() => setLong(true), LONG_MS)
    return () => {
      // The service is back; the dialogs are counted while the screen is still up.
      clearTimeout(timer)
      setLong(false)
      const keep = hasUnsavedInput()
      void api<Site>('/site')
        .catch(() => null)
        .then((site) => {
          if (site && loaded.current && buildKey(site.build) !== loaded.current && !keep) act.current.reload()
          else void qc.invalidateQueries()
        })
    }
  }, [downSince, qc])

  return (
    <Modal opened={downSince !== null} onClose={() => {}} withCloseButton={false} closeOnEscape={false} closeOnClickOutside={false}
      centered size="sm" zIndex={10_000} padding="xl" overlayProps={{ backgroundOpacity: 0.55, blur: 4 }}
      aria-label={t(long ? 'outage.longTitle' : 'outage.title')} data-testid="service-outage">
      <Stack align="center" gap="md" ta="center" role="status" data-autofocus tabIndex={-1} style={{ outline: 'none' }}>
        <Loader size="lg" />
        <Title order={3}>{t(long ? 'outage.longTitle' : 'outage.title')}</Title>
        <Text c="dimmed">{t(long ? 'outage.longText' : 'outage.text')}</Text>
      </Stack>
    </Modal>
  )
}
