import { Input, SegmentedControl } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { petKinds, type PetKind } from '../../api/pets'

export function KindField({ value, onChange, error }: { value: PetKind; onChange(v: PetKind): void; error?: string }) {
  const { t } = useTranslation()
  return (
    <Input.Wrapper label={t('pets.kind')} error={error}>
      <SegmentedControl fullWidth mt={4} value={value} onChange={(v) => onChange(v as PetKind)} aria-label={t('pets.kind')}
        data={petKinds.map((k) => ({ value: k, label: t(`pets.kinds.${k}`) }))} />
    </Input.Wrapper>
  )
}
