import { Alert, Badge, Button, Card, Group, Loader, Modal, Stack, Text, Title } from '@mantine/core'
import { IconPaw, IconPencil, IconPlus, IconQrcode, IconSearch } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { consentRequired } from '../../api/consents'
import { useMyPetCalls, useMyPets, useRemoveMyPet, useSaveMyPet, type MyPet, type PetInput } from '../../api/pets'
import { ConfirmButton } from '../../components/ConfirmButton'
import { ConsentDialog } from '../../components/consent/ConsentDialog'
import { FoundForm } from '../../components/pets/FoundForm'
import { PetCallLists } from '../../components/pets/PetCalls'
import { PetDialog } from '../../components/pets/PetDialog'
import { PetForm } from '../../components/pets/PetForm'
import { PetPicture } from '../../components/pets/PetPicture'
import { PetQr } from '../../components/pets/PetQr'
import { errorText } from '../../lib/errors'

function PetCard({ p, onEdit, onQr }: { p: MyPet; onEdit(): void; onQr(): void }) {
  const { t } = useTranslation()
  const remove = useRemoveMyPet()
  return (
    <Card withBorder data-testid={`pet-${p.id}`}>
      <Group justify="space-between" gap="sm">
        <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
          <PetPicture p={p} size={64} />
          <Stack gap={4} style={{ minWidth: 0 }}>
            <Text fw={600} style={{ overflowWrap: 'anywhere' }}>{p.about}</Text>
            <Group gap={6}>
              <Badge variant="light" color="gray">{t(`pets.kinds.${p.kind}`)}</Badge>
              {(p.owner || p.household) && <Badge variant="light" color="teal" tt="none">{p.owner ? t('pets.sharedBy', { name: p.owner }) : t('pets.shared')}</Badge>}
              {p.tag && <Badge variant="light" tt="none">{t('pets.hasTag', { tag: p.tag })}</Badge>}
            </Group>
            {remove.error && <Text size="sm" c="red">{errorText(t, remove.error)}</Text>}
          </Stack>
        </Group>
        <Group gap="xs">
          {p.qrOn && <Button size="xs" variant="light" leftSection={<IconQrcode size={14} />} onClick={onQr} data-testid={`pet-qr-${p.id}`}>{t('pets.qr.button')}</Button>}
          <Button size="xs" variant="light" leftSection={<IconPencil size={14} />} onClick={onEdit}>{t('pets.edit')}</Button>
          {!p.owner && <ConfirmButton size="xs" color="red" variant="light" message={t('pets.removeConfirm', { pet: p.about })} onConfirm={() => remove.mutate(p.id)}>{t('pets.remove')}</ConfirmButton>}
        </Group>
      </Group>
    </Card>
  )
}

/** The resident's own pets, their codes, and the animals found lately that concern them. */
export function MyPetsPage() {
  const { t } = useTranslation()
  const q = useMyPets()
  const calls = useMyPetCalls()
  const save = useSaveMyPet()
  // The pet being changed, or "new".
  const [form, setForm] = useState<MyPet | 'new' | null>(null)
  const [qrFor, setQrFor] = useState<number | null>(null)
  // The bot's "Scan the tag" opens the form by ?found=1; the mark goes at once, or a reload would open it again.
  const [params, setParams] = useSearchParams()
  const [finding, setFinding] = useState(params.has('found'))
  useEffect(() => { if (params.has('found')) void setParams({}, { replace: true }) }, [params, setParams])
  const [consent, setConsent] = useState({ purpose: '', open: false })

  const open = (p: MyPet | 'new') => {
    save.reset()
    setForm(p)
  }
  const doSave = (v: PetInput & { id?: number }) => save.mutate(v, {
    onSuccess: () => setForm(null),
    onError: (err) => { const p = consentRequired(err); if (p) setConsent({ purpose: p, open: true }) },
  })
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const qrPet = q.data.find((p) => p.id === qrFor)
  const c = calls.data
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconPaw size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" aria-hidden />
          <Title order={1} size="h2">{t('pets.title')}</Title>
        </Group>
        <Group gap="xs">
          <Button variant="light" leftSection={<IconSearch size={16} />} onClick={() => setFinding(true)} data-testid="pet-found">{t('pets.found.button')}</Button>
          <Button leftSection={<IconPlus size={16} />} onClick={() => open('new')} data-testid="pet-add">{t('pets.addButton')}</Button>
        </Group>
      </Group>
      <Text c="dimmed">{t('pets.intro')}</Text>
      {c && c.received.length + c.found.length + c.made.length > 0 && (
        <Stack gap="sm">
          <Title order={2} size="h4">{t('pets.calls.title')}</Title>
          <PetCallLists calls={c} />
        </Stack>
      )}
      {q.data.length === 0 ? <Text>{t('pets.empty')}</Text>
        : <Stack gap="sm">{q.data.map((p) => <PetCard key={p.id} p={p} onEdit={() => open(p)} onQr={() => setQrFor(p.id)} />)}</Stack>}
      <PetDialog opened={finding} onClose={() => setFinding(false)} title={t('pets.found.title')}>
        {finding && <FoundForm onDone={() => setFinding(false)} />}
      </PetDialog>
      <PetDialog opened={form !== null} onClose={() => setForm(null)} title={t(form === 'new' ? 'pets.add' : 'pets.edit')}
        over={consent.purpose && <ConsentDialog purpose={consent.purpose} opened={consent.open} onClose={() => setConsent({ ...consent, open: false })}
          onAgreed={() => save.variables && doSave(save.variables)} />}>
        {form && <PetForm initial={form === 'new' ? undefined : form} error={consentRequired(save.error) ? null : save.error} pending={save.isPending}
          onSubmit={(v) => doSave(form === 'new' ? v : { id: form.id, ...v })} />}
      </PetDialog>
      <Modal opened={qrPet !== undefined} onClose={() => setQrFor(null)} title={t('pets.qr.title', { pet: qrPet?.about })}>
        {qrPet && <PetQr p={qrPet} />}
      </Modal>
    </Stack>
  )
}
