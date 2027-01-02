import { Alert, Button, Group, Stack, Switch, TextInput } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { usePetHousehold, type MyPet, type PetInput, type PetKind, type PetPhoto } from '../../api/pets'
import { useApiErrors } from '../../lib/errors'
import { CodeField } from './CodeField'
import { KindField } from './KindField'
import { PhotoField } from './PhotoField'

/** A pet: its kind, one description, and, if the owner wants, a photo and the tag it already wears. */
export function PetForm({ initial, error, pending, onSubmit }: {
  initial?: MyPet
  error: unknown
  pending: boolean
  onSubmit(v: PetInput): void
}) {
  const { t } = useTranslation()
  const [kind, setKind] = useState<PetKind>(initial?.kind ?? 'dog')
  const [about, setAbout] = useState(initial?.about ?? '')
  const [photo, setPhoto] = useState<PetPhoto | null>(initial?.photoId ? { photoId: initial.photoId, photoUrl: initial.photoUrl } : null)
  const [tag, setTag] = useState(initial?.tag ?? '')
  // A pet someone at home shared: whether it is shared stays with them.
  const mine = !initial?.owner
  const names = usePetHousehold(mine).data?.names ?? []
  // Untouched, a new pet is shared with whoever lives here, so that nobody adds it twice.
  const [chosen, setChosen] = useState<boolean | null>(initial?.household ?? null)
  const household = chosen ?? names.length > 0
  const { message, fields } = useApiErrors(error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    onSubmit({ kind, about: about.trim(), photoId: photo?.photoId ?? 0, tag: tag.trim(), showPhone: initial?.showPhone ?? false, household })
  }
  return (
    <form onSubmit={submit}>
      <Stack>
        <KindField value={kind} onChange={setKind} error={fields.kind} />
        <TextInput label={t('pets.about')} description={t('pets.aboutHint')} value={about} required maxLength={80}
          onChange={(e) => setAbout(e.currentTarget.value)} error={fields.about} data-testid="pet-about" />
        <PhotoField value={photo} onChange={setPhoto} label={t('pets.photo')} description={t('pets.photoHint')} error={fields.photo} />
        <CodeField value={tag} onChange={setTag} label={t('pets.tag')} description={t('pets.tagHint')} error={fields.tag && t('pets.code.invalid')} />
        {mine && <Switch label={t('pets.household')} checked={household} onChange={(e) => setChosen(e.currentTarget.checked)} data-testid="pet-household"
          description={names.length > 0 ? t('pets.householdHint', { names: names.join(', ') }) : t('pets.householdNobody')} />}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={pending} data-testid="pet-save">{t('pets.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}
