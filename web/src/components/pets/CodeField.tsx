import { Alert, Button, FileButton, Group, Loader, Modal, Stack, Text, TextInput } from '@mantine/core'
import { IconCamera, IconPhoto } from '@tabler/icons-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { acceptPhotos } from '../../lib/files'
import { readQrPhoto, watchQr } from '../../lib/qrReader'

/** The camera's picture until a code is seen in it. */
function Camera({ onCode }: { onCode(text: string): void }) {
  const { t } = useTranslation()
  const video = useRef<HTMLVideoElement>(null)
  const done = useRef(onCode)
  const [failed, setFailed] = useState(false)
  const [on, setOn] = useState(false)
  useEffect(() => { done.current = onCode })
  useEffect(() => {
    let stream: MediaStream | null = null
    let stop: (() => void) | null = null
    let left = false
    const start = async () => {
      try {
        const s = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' } })
        const v = video.current
        if (left || !v) {
          s.getTracks().forEach((x) => x.stop())
          return
        }
        stream = s
        v.srcObject = s
        await v.play()
        setOn(true)
        stop = watchQr(v, (text) => done.current(text))
      } catch {
        if (!left) setFailed(true)
      }
    }
    void start()
    return () => {
      left = true
      stop?.()
      stream?.getTracks().forEach((x) => x.stop())
    }
  }, [])
  if (failed) return <Alert color="yellow">{t('pets.code.noCamera')}</Alert>
  return (
    <Stack gap="xs">
      {!on && <Loader />}
      <video ref={video} muted playsInline data-testid="pet-camera"
        style={{ width: '100%', maxHeight: '60vh', objectFit: 'cover', borderRadius: 'var(--mantine-radius-md)', display: on ? 'block' : 'none' }} />
      <Text size="sm" c="dimmed">{t('pets.code.aim')}</Text>
    </Stack>
  )
}

/** The code on a pet's tag: scanned with the camera, read from a photo or typed as printed beside the QR. */
export function CodeField({ value, onChange, label, description, error }: {
  value: string
  onChange(v: string): void
  label: string
  description: string
  error?: string
}) {
  const { t } = useTranslation()
  const [camera, setCamera] = useState(false)
  const [busy, setBusy] = useState(false)
  const [unread, setUnread] = useState(false)
  const set = (v: string) => {
    setUnread(false)
    onChange(v)
  }
  const fromPhoto = async (f: File | null) => {
    if (!f) return
    setBusy(true)
    const text = await readQrPhoto(f).catch(() => null)
    setBusy(false)
    if (text) set(text)
    else setUnread(true)
  }
  return (
    <Stack gap="xs">
      <TextInput label={label} description={description} value={value} maxLength={300} error={error ?? (unread && t('pets.code.unread'))}
        autoCapitalize="characters" autoComplete="off" spellCheck={false} onChange={(e) => set(e.currentTarget.value)} data-testid="pet-code" />
      <Group gap="xs" grow>
        <Button variant="light" leftSection={<IconCamera size={16} />} onClick={() => setCamera(true)} data-testid="pet-scan">{t('pets.code.scan')}</Button>
        <FileButton accept={acceptPhotos('image/*')} onChange={(f) => void fromPhoto(f)}>
          {(props) => <Button {...props} variant="light" loading={busy} leftSection={<IconPhoto size={16} />}>{t('pets.code.photo')}</Button>}
        </FileButton>
      </Group>
      <Modal stackId="camera" opened={camera} onClose={() => setCamera(false)} title={t('pets.code.scan')}>
        {camera && <Camera onCode={(text) => { setCamera(false); set(text) }} />}
      </Modal>
    </Stack>
  )
}
