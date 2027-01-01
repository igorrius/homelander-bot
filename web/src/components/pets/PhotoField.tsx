import { Button, FileButton, Group, Image, Input, Stack } from '@mantine/core'
import { IconPhoto, IconTrash } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useUploadPetPhoto, type PetPhoto } from '../../api/pets'
import { useApiErrors } from '../../lib/errors'
import { acceptFor } from '../../lib/files'

/** One photo of an animal, uploaded as soon as it is chosen. */
export function PhotoField({ value, onChange, label, description, error, required }: {
  value: PetPhoto | null
  onChange(v: PetPhoto | null): void
  label: string
  description?: string
  error?: string
  required?: boolean
}) {
  const { t } = useTranslation()
  const upload = useUploadPetPhoto()
  const failed = useApiErrors(upload.error)
  return (
    <Input.Wrapper label={label} description={description} required={required} error={failed.message ?? failed.fields.file ?? error}>
      <Stack gap="xs" mt={6}>
        {value && <Image src={value.photoUrl} alt={t('pets.photo')} radius="md" mah={260} fit="contain" data-testid="pet-photo" />}
        <Group gap="xs">
          <FileButton accept={acceptFor(['image'])} onChange={(f) => { if (f) upload.mutate(f, { onSuccess: onChange }) }}>
            {(props) => <Button {...props} variant="light" loading={upload.isPending} leftSection={<IconPhoto size={16} />}>
              {t(value ? 'pets.photoReplace' : 'pets.photoAdd')}</Button>}
          </FileButton>
          {value && <Button variant="subtle" color="red" leftSection={<IconTrash size={16} />} onClick={() => onChange(null)}>{t('pets.photoRemove')}</Button>}
        </Group>
      </Stack>
    </Input.Wrapper>
  )
}
