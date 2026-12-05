import { Button, Card, Group, Stack, TagsInput, Text, Title } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocalNetwork, useSaveLocalNetwork } from '../../api/installedModules'
import { errorText } from '../../lib/errors'

/**
 * The addresses in the building's network (Home Assistant, a controller)
 * modules may call. A module reaches one only when its manifest lists it too;
 * the server itself and link-local addresses stay closed. Hidden when the
 * server runs no modules.
 */
export function LocalNetworkCard() {
  const { t } = useTranslation()
  const q = useLocalNetwork()
  const save = useSaveLocalNetwork()
  // What the admin typed, until saved; null: the saved list.
  const [draft, setDraft] = useState<string[] | null>(null)
  if (!q.data) return null
  const hosts = draft ?? q.data.hosts
  const changed = hosts.join('\n') !== q.data.hosts.join('\n')
  return (
    <Card withBorder padding="lg" maw={720} mt="lg" data-testid="local-network">
      <Stack gap="sm">
        <Title order={2} size="h4">{t('admin.localNetwork.title')}</Title>
        <Text size="sm" c="dimmed">{t('admin.localNetwork.description')}</Text>
        <TagsInput label={t('admin.localNetwork.hosts')} description={t('admin.localNetwork.hint')}
          placeholder="192.168.1.20:8123" value={hosts} onChange={setDraft} clearable splitChars={[',', ' ']} />
        {save.error && <Text size="sm" c="red">{errorText(t, save.error)}</Text>}
        <Group>
          <Button size="sm" disabled={!changed} loading={save.isPending} onClick={() => save.mutate({ hosts }, { onSuccess: () => setDraft(null) })}>
            {t('admin.localNetwork.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}
