import { Alert, Badge, Button, Card, Grid, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { IconBell, IconBellOff, IconEye, IconHandGrab, IconLock, IconPhone } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useComment, useFollow, usePublishEntry, useRequest, useTake, type RequestView } from '../../api/requests'
import { errorText } from '../../lib/errors'
import { DispatcherTools, EdgeButtons } from './actions'
import { CommentBox, RequestFacts, Timeline } from './parts'
import { personName } from '../../lib/requests'

function Who({ v }: { v: RequestView }) {
  const { t } = useTranslation()
  const lines: string[] = []
  if (v.authorModule) lines.push(t('requests.filedByModule', { code: v.authorModule }))
  else if (v.authorUserId) lines.push(t('requests.filedBy', { name: personName(v, v.authorUserId, t) }))
  if (v.onBehalfUserId) lines.push(t('requests.filedFor', { name: [personName(v, v.onBehalfUserId, t), v.onBehalfPhone].filter(Boolean).join(' · ') }))
  return (
    <Stack gap={2}>
      {lines.map((l) => <Text key={l} size="sm">{l}</Text>)}
      {(v.callerName || v.callerPhone) && (
        <Group gap={6}><IconPhone size={14} /><Text size="sm">{[v.callerName, v.callerPhone].filter(Boolean).join(' · ')}</Text></Group>
      )}
    </Stack>
  )
}

/**
 * A request's page. The team sees both parts side by side (what the resident reads, and the closed part); a resident
 * or a neighbour sees the public part only.
 */
export function RequestDetail({ id }: { id: number }) {
  const { t } = useTranslation()
  const q = useRequest(id)
  const comment = useComment(id)
  const follow = useFollow(id)
  const take = useTake(id)
  const publish = usePublishEntry(id)
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const v = q.data
  const team = v.team
  const send = (c: { text: string; public: boolean; fileIds: number[] }, done: () => void) => comment.mutate(c, { onSuccess: done })
  const head = (
    <Card withBorder>
      <Stack gap="sm">
        <Title order={2} size="h3">{v.title}</Title>
        <RequestFacts v={v} isPublicView={!team} />
        {team && <Who v={v} />}
        <Group gap="xs" justify="space-between">
          <Group gap="xs">
            {v.canTake && (
              <Button size="sm" leftSection={<IconHandGrab size={16} />} loading={take.isPending} onClick={() => take.mutate()} data-testid="take">
                {t('requests.take')}</Button>
            )}
            <EdgeButtons v={v} isPublicView={!team} />
          </Group>
          <Group gap="xs">
            {team && <DispatcherTools v={v} />}
            {v.canFollow && (
              <Button size="sm" variant="light" leftSection={v.following ? <IconBellOff size={16} /> : <IconBell size={16} />} loading={follow.isPending}
                onClick={() => follow.mutate(!v.following)}>{v.following ? t('requests.unfollow') : t('requests.follow')}</Button>
            )}
            {v.followers > 0 && team && <Badge variant="default">{t('requests.followers', { count: v.followers })}</Badge>}
          </Group>
        </Group>
        {follow.error && <Alert color="red">{errorText(t, follow.error)}</Alert>}
        {take.error && <Alert color="orange">{take.error.status === 409 ? t('requests.takenAlready') : errorText(t, take.error)}</Alert>}
      </Stack>
    </Card>
  )
  if (!team) {
    return (
      <Stack>
        {head}
        <Title order={3} size="h5">{t('requests.history')}</Title>
        <Timeline v={v} isPublicView />
        {v.canComment && <CommentBox team={false} pending={comment.isPending} error={comment.error} onSend={send} />}
      </Stack>
    )
  }
  return (
    <Stack>
      {head}
      <Grid gap="md">
        <Grid.Col span={{ base: 12, md: 6 }}>
          <Stack gap="xs">
            <Group gap={6}><IconEye size={16} /><Title order={3} size="h5">{t('requests.publicPart')}</Title></Group>
            <Text size="xs" c="dimmed">{t('requests.publicPartHint')}</Text>
            <Timeline v={v} isPublicView={false} filter={(e) => e.public} />
          </Stack>
        </Grid.Col>
        <Grid.Col span={{ base: 12, md: 6 }}>
          <Stack gap="xs">
            <Group gap={6}><IconLock size={16} /><Title order={3} size="h5">{t('requests.teamPart')}</Title></Group>
            <Text size="xs" c="dimmed">{t('requests.teamPartHint')}</Text>
            <Timeline v={v} isPublicView={false} filter={(e) => !e.public} empty={t('requests.teamEmpty')}
              onPublish={(entry) => publish.mutate(entry)} />
            {publish.error && <Alert color="red">{errorText(t, publish.error)}</Alert>}
          </Stack>
        </Grid.Col>
      </Grid>
      {v.canComment && <CommentBox team pending={comment.isPending} error={comment.error} onSend={send} />}
    </Stack>
  )
}
