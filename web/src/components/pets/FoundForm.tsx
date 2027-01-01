import { Alert, Button, Group, SegmentedControl, Stack, Text, Textarea } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useFoundPet, useMyPetCalls, type PetKind, type PetPhoto } from '../../api/pets'
import { useApiErrors } from '../../lib/errors'
import { CodeField } from './CodeField'
import { KindField } from './KindField'
import { PhotoField } from './PhotoField'

/** "I found an animal": by the code on its tag, or by a photo when it has none; onDone after the owners were told. */
export function FoundForm({ onDone }: { onDone(): void }) {
  const { t } = useTranslation()
  const found = useFoundPet()
  const announces = useMyPetCalls().data?.announces ?? false
  const [by, setBy] = useState<'code' | 'photo'>('code')
  const [code, setCode] = useState('')
  const [kind, setKind] = useState<PetKind>('dog')
  const [photo, setPhoto] = useState<PetPhoto | null>(null)
  const [note, setNote] = useState('')
  const { message, fields } = useApiErrors(found.error)
  const refused = found.error?.fields.code
  const codeError = refused === 'not_registered' || refused === 'own_pet' || refused === 'invalid' ? t(`pets.code.${refused}`) : fields.code
  const turn = (v: string) => {
    found.reset()
    setBy(v as typeof by)
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const where = { note: note.trim() }
    found.mutate(by === 'code' ? { code: code.trim(), ...where } : { kind, photoId: photo?.photoId ?? 0, ...where }, { onSuccess: onDone })
  }
  return (
    <form onSubmit={submit}>
      <Stack>
        <SegmentedControl fullWidth value={by} onChange={turn} aria-label={t('pets.found.by')} data-testid="found-by"
          data={[{ value: 'code', label: t('pets.found.withTag') }, { value: 'photo', label: t('pets.found.noTag') }]} />
        {by === 'code' ? (
          <CodeField value={code} onChange={(v) => { found.reset(); setCode(v) }} label={t('pets.found.code')} description={t('pets.found.codeHint')} error={codeError} />
        ) : (
          <>
            <Text size="sm">{t(announces ? 'pets.found.photoIntroChat' : 'pets.found.photoIntro')}</Text>
            <KindField value={kind} onChange={setKind} error={fields.kind} />
            <PhotoField value={photo} onChange={setPhoto} label={t('pets.photo')} error={fields.photo} required />
          </>
        )}
        <Textarea label={t('pets.found.note')} description={t('pets.found.noteHint')} value={note} maxLength={200} autosize minRows={2}
          onChange={(e) => setNote(e.currentTarget.value)} error={fields.note} data-testid="found-note" />
        <Alert color="gray" p="xs">{t(by === 'code' ? 'pets.found.notAnonymous' : 'pets.found.notAnonymousPhoto')}</Alert>
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={found.isPending} disabled={by === 'code' ? !code.trim() : !photo} data-testid="found-send">{t('pets.found.send')}</Button>
        </Group>
      </Stack>
    </form>
  )
}
