import { Alert, Button, FileInput, Group, PasswordInput, Radio, Stack, Text } from '@mantine/core'
import { IconCertificate, IconKey, IconSignature } from '@tabler/icons-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { mySignPDFURL, type MySignDoc } from '../../api/signatures'
import { errorText } from '../../lib/errors'
import { formatDate } from '../../lib/format'
import { openKeyFile, type KeySession } from '../../lib/kep/client'
import { KeyError } from '../../lib/kep/keyfile'
import { SignatureKind } from './parts'
import { useSendSignature } from './useSendSignature'

/** No key container or certificate is larger; a bigger file is a mistake. */
const maxKeyFile = 1 << 20

/** The document's bytes, checked to be the ones the server keeps. */
async function documentBytes(d: MySignDoc): Promise<Uint8Array> {
  const res = await fetch(mySignPDFURL(d.id), { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`document: HTTP ${res.status}`)
  const bytes = new Uint8Array(await res.arrayBuffer())
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))
  if (Array.from(hash, (b) => b.toString(16).padStart(2, '0')).join('') !== d.file.sha256) throw new Error('document: other bytes')
  return bytes
}

/** Signing with a key file in the browser: the key and its password go only to a worker on this device; the server
 * gets the finished signature and checks it like any other. */
export function KeySign({ doc }: { doc: MySignDoc }) {
  const { t, i18n } = useTranslation()
  const upload = useSendSignature(doc.id)
  const [key, setKey] = useState<File | null>(null)
  const [password, setPassword] = useState('')
  const [certFile, setCertFile] = useState<File | null>(null)
  const [needCert, setNeedCert] = useState(false)
  const [session, setSession] = useState<KeySession | null>(null)
  const [chosen, setChosen] = useState('')
  const [openedAt, setOpenedAt] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const live = useRef<KeySession | null>(null)
  const gone = useRef(false)

  const close = () => {
    live.current?.close()
    live.current = null
    setSession(null)
  }
  useEffect(() => {
    gone.current = false
    return () => {
      gone.current = true
      live.current?.close()
      live.current = null
    }
  }, [])

  const open = async () => {
    if (!key) return
    if (key.size > maxKeyFile || (certFile && certFile.size > maxKeyFile)) {
      setError(t('signatures.key.error.cannot_open'))
      return
    }
    setBusy(true)
    setError('')
    try {
      const s = await openKeyFile(key, password, certFile ?? undefined)
      if (gone.current) {
        s.close()
        return
      }
      live.current = s
      setSession(s)
      setPassword('')
      const now = Date.now()
      setOpenedAt(now)
      setChosen((s.certs.find((c) => Date.parse(c.validTo) > now) ?? s.certs[0]).keyId)
    } catch (e) {
      const problem = e instanceof KeyError ? e.problem : 'load'
      if (problem === 'no_certificate') setNeedCert(true)
      setError(t(`signatures.key.error.${problem}`))
    } finally {
      setBusy(false)
    }
  }

  const sign = async () => {
    if (!session) return
    setBusy(true)
    setError('')
    try {
      const bytes = await documentBytes(doc)
      const p7s = await session.sign(chosen, bytes)
      upload.send(new File([p7s as Uint8Array<ArrayBuffer>], `${doc.file.fileName}.p7s`, { type: 'application/pkcs7-signature' }),
        close)
    } catch (e) {
      setError(t(`signatures.key.error.${e instanceof KeyError ? 'failed' : 'load'}`))
    } finally {
      setBusy(false)
    }
  }

  const cert = session?.certs.find((c) => c.keyId === chosen)
  const expired = !!cert && Date.parse(cert.validTo) <= openedAt
  const early = !!cert && Date.parse(cert.validFrom) > openedAt
  return (
    <Stack gap="sm">
      <Text size="sm">{t('signatures.key.intro')}</Text>
      {!session && (
        <form onSubmit={(e) => { e.preventDefault(); void open() }}>
          <Stack gap="sm">
            <FileInput label={t('signatures.key.file')} description={t('signatures.key.fileHint')} value={key} clearable
              onChange={(f) => { setKey(f); setError(''); setNeedCert(false); setCertFile(null) }}
              leftSection={<IconKey size={16} />} data-testid="key-file" />
            <PasswordInput label={t('signatures.key.password')} value={password} onChange={(e) => setPassword(e.currentTarget.value)}
              autoComplete="off" data-testid="key-password" />
            {needCert && (
              <FileInput label={t('signatures.key.cert')} description={t('signatures.key.certHint')} value={certFile} onChange={setCertFile}
                clearable leftSection={<IconCertificate size={16} />} accept=".cer,.crt,.der,.pem,.p7b,.p7c" data-testid="key-cert" />
            )}
            {error && <Text c="red" size="sm" role="alert">{error}</Text>}
            <Group>
              <Button type="submit" variant="light" disabled={!key || !password || (needCert && !certFile)} loading={busy}
                data-testid="key-open">{t('signatures.key.open')}</Button>
            </Group>
          </Stack>
        </form>
      )}
      {session && (
        <>
          {session.certs.length === 1 && cert ? (
            <Stack gap={2} data-testid="key-cert-facts">
              <Group gap="xs"><Text fw={600}>{cert.name}</Text><SignatureKind s={cert} /></Group>
              {cert.organisation && cert.organisation !== cert.name && <Text size="sm">{cert.organisation}</Text>}
              <Text size="sm" c="dimmed">{t('signatures.key.issuer', { issuer: cert.issuer })}</Text>
              <Text size="sm" c="dimmed">{t('signatures.key.validTo', { date: formatDate(cert.validTo, i18n.language) })}</Text>
            </Stack>
          ) : (
            <Radio.Group label={t('signatures.key.choose')} value={chosen} onChange={setChosen}>
              <Stack gap="xs" mt="xs">
                {session.certs.map((c) => (
                  <Radio key={c.keyId} value={c.keyId} 
                    label={<Group gap="xs">{[c.name, c.organisation !== c.name && c.organisation].filter(Boolean).join(', ')}<SignatureKind s={c} /></Group>}
                    description={`${t('signatures.key.issuer', { issuer: c.issuer })} · ${t('signatures.key.validTo', { date: formatDate(c.validTo, i18n.language) })}`} />
                ))}
              </Stack>
            </Radio.Group>
          )}
          {(expired || early) && <Alert color="red">{t(expired ? 'signatures.key.expired' : 'signatures.key.early')}</Alert>}
          {cert && !cert.qualified && <Alert color="orange">{t('signatures.key.notQualified')}</Alert>}
          {(error || upload.error) && <Text c="red" size="sm" role="alert">{error || errorText(t, upload.error)}</Text>}
          <Group>
            <Button leftSection={<IconSignature size={16} />} disabled={expired || early} loading={busy || upload.pending}
              onClick={() => void sign()} data-testid="key-sign">{t('signatures.key.sign')}</Button>
            <Button variant="default" disabled={busy || upload.pending} onClick={() => { close(); setError('') }}>{t('signatures.key.other')}</Button>
          </Group>
        </>
      )}
      {upload.dialog}
    </Stack>
  )
}
