import { Accordion, Alert, Badge, Button, Card, Grid, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { IconBell, IconBellOff, IconCopy, IconEye, IconHandGrab, IconLink, IconLock, IconPhone } from '@tabler/icons-react'
import { PageLink } from '../PageLink'
import { useTranslation } from 'react-i18next'
import { useComment, useFollow, usePublishEntry, useRequest, useTake, type RequestView } from '../../api/requests'
import { errorText } from '../../lib/errors'
import { DispatcherTools, EdgeButtons, Votes } from './actions'
import { CommentBox, RequestFacts, Timeline } from './parts'
import { ProjectNote } from './ProjectLink'
import { personName } from '../../lib/requests'

function Who({ v }: { v: RequestView }) {
  const { t } = useTranslation()
  const lines: string[] = []
  if (v.authorModule?.startsWith('rule:')) lines.push(t('requests.filedByRule'))
  else if (v.authorModule) lines.push(t('requests.filedByModule', { code: v.authorModule }))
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

/** On a duplicate: the main request it was merged into (a link when the viewer may open it). */
function MainNote({ v, base }: { v: RequestView; base: string }) {
  const { t } = useTranslation()
  if (!v.main) return null
  return (
    <Alert color="blue" variant="light" icon={<IconLink size={18} />} title={t('requests.merge.mainOf', { number: v.main.number })} data-testid="main-note">
      <Stack gap={4}>
        <Text size="sm">{t('requests.merge.mainOfHint')}</Text>
        {v.main.id ? <PageLink to={`${base}/${v.main.id}`} size="sm">{v.main.title ?? t('requests.merge.open')}</PageLink> : null}
      </Stack>
    </Alert>
  )
}

/** On a main request, for the team: the duplicates merged into it, folded. */
function Duplicates({ v }: { v: RequestView }) {
  const { t } = useTranslation()
  if (v.duplicateList.length === 0) return null
  return (
    <Accordion variant="contained" data-testid="duplicates">
      <Accordion.Item value="d">
        <Accordion.Control icon={<IconCopy size={16} />}>{t('requests.duplicates', { count: v.duplicateList.length })}</Accordion.Control>
        <Accordion.Panel>
          <Text size="xs" c="dimmed" mb="xs">{t('requests.duplicatesHint')}</Text>
          <Stack gap={6}>
            {v.duplicateList.map((d) => (
              <Group key={d.number} gap="xs" wrap="nowrap">
                <Text size="sm" c="dimmed">№{d.number}</Text>
                <PageLink to={`/admin/requests/${d.id}`} size="sm">{d.title}</PageLink>
              </Group>
            ))}
          </Stack>
        </Accordion.Panel>
      </Accordion.Item>
    </Accordion>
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
        {team && <Votes v={v} />}
        <MainNote v={v} base={team ? '/admin/requests' : '/my/requests'} />
        <ProjectNote v={v} team={team} />
        {team && <Duplicates v={v} />}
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
