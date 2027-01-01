import { Anchor, Button, Card, Group, Stack, Text, Title } from '@mantine/core'
import { IconArrowRight, IconPaw } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyPetCalls } from '../../api/pets'
import { FoundForm } from '../../components/pets/FoundForm'
import { PetCallLists } from '../../components/pets/PetCalls'
import { PetDialog } from '../../components/pets/PetDialog'

/** "I found an animal" on the cabinet home, with the calls that still need an answer. */
export function PetCallsCard() {
  const { t } = useTranslation()
  const q = useMyPetCalls()
  const [finding, setFinding] = useState(false)
  const calls = {
    received: (q.data?.received ?? []).filter((c) => c.answers.length > 0),
    found: (q.data?.found ?? []).filter((c) => c.answers.length > 0),
    made: (q.data?.made ?? []).filter((c) => c.live && (c.state === 'open' || c.state === 'answered')),
  }
  const none = calls.received.length + calls.found.length + calls.made.length === 0
  return (
    <Card data-testid="cabinet-pet-calls">
      <Stack gap="sm">
        <Group justify="space-between" align="center" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <IconPaw size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
            <Title order={2} size="h4">{t('pets.found.title')}</Title>
          </Group>
          <Anchor component={Link} to="/my/pets" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
            {t('pets.title')}
            <IconArrowRight size={15} stroke={1.8} aria-hidden />
          </Anchor>
        </Group>
        {none ? <Text size="sm" c="dimmed">{t('pets.found.intro')}</Text> : <PetCallLists calls={calls} />}
        <Group>
          <Button variant="light" onClick={() => setFinding(true)} data-testid="pet-found">{t('pets.found.button')}</Button>
        </Group>
      </Stack>
      <PetDialog opened={finding} onClose={() => setFinding(false)} title={t('pets.found.title')}>
        {finding && <FoundForm onDone={() => setFinding(false)} />}
      </PetDialog>
    </Card>
  )
}
