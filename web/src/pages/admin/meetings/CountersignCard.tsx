import { Alert, Button, Card, Group, Modal, Progress, Stack, Text } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconSignature } from '@tabler/icons-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { consentRequired } from '../../../api/consents'
import { countersignPDF, sendCountersign, useCountersigns, useVotesChanged, type Countersigns, type Meeting } from '../../../api/meetings'
import { ApiError } from '../../../api/client'
import { ConsentDialog } from '../../../components/consent/ConsentDialog'
import { PageLink } from '../../../components/PageLink'
import { KeyBox, type OpenKey } from '../../../components/signatures/KeyBox'
import { errorText, fieldErrors } from '../../../lib/errors'
import { useModuleOn } from '../../../lib/modules'

/** A name's words, to tell whether two spellings of it can be one person. */
const words = (name: string) => name.toLocaleLowerCase().replace(/[’ʼ`]/g, "'").split(/[^\p{L}'-]+/u).filter((w) => w.length > 1)
const otherName = (a: string, b: string) => a !== '' && !words(a).some((w) => words(b)[0] === w)

/** Signs every sheet that waits, one after another, with a key opened once. */
function SignAll({ m, cs, onRunning }: { m: Meeting; cs: Countersigns; onRunning(v: boolean): void }) {
  const { t } = useTranslation()
  const changed = useVotesChanged(m.id)
  const [run, setRun] = useState<{ n: number; of: number } | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [stopped, setStopped] = useState(false)
  const [ask, setAsk] = useState<{ purpose: string; key: OpenKey } | null>(null)
  const stop = useRef(false)

  const signAll = async (key: OpenKey) => {
    const left = cs.left
    stop.current = false
    setError(null)
    setStopped(false)
    onRunning(true)
    try {
      for (const [i, { ballotId }] of left.entries()) {
        if (stop.current) {
          setStopped(true)
          break
        }
        setRun({ n: i + 1, of: left.length })
        const g = await sendCountersign(m.id, ballotId, await key.sign(await countersignPDF(m.id, ballotId)))
        if (g.status === 'rejected') {
          setError(t('meetings.countersign.rejected', { reason: t(`signatures.reason.${g.reason}`, { defaultValue: g.reason }) }))
          break
        }
        if (g.status === 'confirm') break
      }
    } catch (e) {
      const purpose = consentRequired(e)
      if (purpose) setAsk({ purpose, key })
      else if (e instanceof ApiError) setError(fieldErrors(t, e).file ?? errorText(t, e))
      else throw e
    } finally {
      setRun(null)
      onRunning(false)
      await changed()
    }
  }
  return (
    <Stack gap="sm">
      {run && (
        <Stack gap={6} data-testid="countersign-run">
          <Text size="sm">{t('meetings.countersign.running', run)}</Text>
          <Progress value={(run.n - 1) / run.of * 100} aria-label={t('meetings.countersign.title')} />
        </Stack>
      )}
      <KeyBox label={t('meetings.countersign.button', { count: cs.left.length })} pending={!!run} error={error} onSign={signAll} note={(cert) => (
        <>
          {otherName(cs.surveyor, cert.name) && <Alert color="orange" variant="light">{t('meetings.countersign.otherName', { surveyor: cs.surveyor, name: cert.name })}</Alert>}
          {!cs.certName && <Alert color="blue" variant="light">{t('meetings.countersign.first')}</Alert>}
          {cs.certName && otherName(cs.certName, cert.name) && <Alert color="orange" variant="light">{t('meetings.countersign.otherKey', { name: cs.certName })}</Alert>}
        </>
      )} />
      {run && <Group><Button variant="default" onClick={() => { stop.current = true }}>{t('meetings.countersign.stop')}</Button></Group>}
      {stopped && <Alert color="gray" variant="light">{t('meetings.countersign.stopped')}</Alert>}
      {ask && <ConsentDialog purpose={ask.purpose} onClose={() => setAsk(null)} onAgreed={() => { setAsk(null); void signAll(ask.key).catch(() => setError(t('signatures.key.error.load'))) }} />}
    </Stack>
  )
}

/** How many electronic sheets carry the surveyor's signature, and the way to sign the rest in one go. */
export function CountersignCard({ m }: { m: Meeting }) {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const on = useModuleOn('signatures')
  const q = useCountersigns(m.id, on && (m.state === 'open' || m.state === 'closed'))
  const [opened, setOpened] = useState(false)
  const [running, setRunning] = useState(false)
  const cs = q.data
  if (!cs || cs.sheets === 0) return null
  const left = cs.left.length
  const refused = cs.left.filter((c) => c.reason).length
  const confirm = cs.confirmDoc > 0 && (
    <Alert color="orange" variant="light" data-testid="countersign-confirm">
      {t('meetings.countersign.confirm')} <PageLink to={`/admin/signatures/${cs.confirmDoc}`} size="sm">{t('meetings.countersign.confirmLink')}</PageLink>
    </Alert>
  )
  return (
    <Card withBorder data-testid="countersign">
      <Stack gap="sm">
        <Group justify="space-between" gap="sm">
          <div>
            <Text fw={600}>{t('meetings.countersign.title')}</Text>
            <Text size="sm" c="dimmed">{t('meetings.countersign.progress', { signed: cs.signed, count: cs.sheets })}
              {cs.waiting > 0 && `. ${t('meetings.countersign.waiting', { count: cs.waiting })}`}</Text>
          </div>
          {left > 0 && !cs.confirmDoc && (
            <Button leftSection={<IconSignature size={16} />} fullWidth={phone} onClick={() => setOpened(true)} data-testid="countersign-open">
              {t('meetings.countersign.button', { count: left })}
            </Button>
          )}
        </Group>
        <Progress value={cs.signed / cs.sheets * 100} color="teal" aria-label={t('meetings.countersign.title')} />
        {left > 0 && !cs.confirmDoc && <Text size="sm">{t('meetings.countersign.hint')}</Text>}
        {refused > 0 && <Text size="sm" c="red">{t('meetings.countersign.lastRejected', { count: refused })}</Text>}
        {confirm}
      </Stack>
      <Modal opened={opened} onClose={() => { if (!running) setOpened(false) }} title={t('meetings.countersign.title')} size="lg" fullScreen={phone}
        closeOnClickOutside={false} withCloseButton={!running}>
        {!running && confirm}
        {!running && left === 0 && !cs.confirmDoc && <Alert color="green" variant="light">{t('meetings.countersign.done')}</Alert>}
        {(running || (left > 0 && !cs.confirmDoc)) && <SignAll m={m} cs={cs} onRunning={setRunning} />}
      </Modal>
    </Card>
  )
}
