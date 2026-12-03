import { Anchor, Avatar, Card, Group, Image, Stack, Text } from '@mantine/core'
import { IconAlertTriangle, IconHammer } from '@tabler/icons-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { CabinetPost } from '../../api/types'
import { LinkifiedText } from '../../components/LinkifiedText'
import { formatDateTime } from '../../lib/format'

export type PostView = Pick<CabinetPost, 'body' | 'imageUrl' | 'publishedAt' | 'authorName'> &
  Partial<Pick<CabinetPost, 'important' | 'pinned' | 'relevantUntil' | 'project'>>

/**
 * One feed post as residents read it: author and date, the image, then the
 * text with its line breaks and links. With to, the date links to the post's page.
 * An important post has ⚠️; while it is pinned the card is highlighted and
 * says until when. A project's update links to the project (not on the project's own page: noProject).
 */
export function PostCard({ post, to, testId, compact, noProject }: {
  post: PostView; to?: string; testId?: string; /** A shorter card for the home page. */ compact?: boolean; noProject?: boolean
}) {
  const { t, i18n } = useTranslation()
  const date = formatDateTime(post.publishedAt, i18n.language)
  const time: ReactNode = (
    <time dateTime={post.publishedAt}>{date}</time>
  )
  const pinned = !!post.pinned
  return (
    <Card component="article" data-testid={testId} data-pinned={pinned || undefined} withBorder={pinned}
      style={pinned ? { borderColor: 'var(--mantine-color-orange-filled)', background: 'var(--mantine-color-orange-light)' } : undefined}>
      <Stack gap="sm">
        <Group gap="sm" wrap="nowrap">
          <Avatar size={36} radius="xl" color="teal" aria-hidden>
            {post.authorName.trim().charAt(0).toUpperCase() || '·'}
          </Avatar>
          <Stack gap={0} style={{ minWidth: 0 }}>
            {post.authorName && (
              <Text size="sm" fw={600} truncate>
                {post.authorName}
              </Text>
            )}
            <Text size="xs" c="dimmed">
              {to ? (
                <Anchor component={Link} to={to} c="dimmed" inherit aria-label={`${t('cabinet.feed.open')}: ${date}`}>
                  {time}
                </Anchor>
              ) : (
                time
              )}
            </Text>
          </Stack>
          {post.important && (
            <IconAlertTriangle size={22} stroke={1.8} color="var(--mantine-color-orange-filled)" role="img" aria-label={t('cabinet.feed.important')}
              style={{ flex: 'none', marginInlineStart: 'auto' }} />
          )}
        </Group>
        {pinned && post.relevantUntil && (
          <Text size="sm" fw={500} c="orange">
            {t('cabinet.feed.until', { date: formatDateTime(post.relevantUntil, i18n.language) })}
          </Text>
        )}
        {post.project && !noProject && (
          <Anchor component={Link} to={`/my/projects/${post.project.id}`} size="sm" data-testid="post-project">
            <Group gap={4} wrap="nowrap" component="span">
              <IconHammer size={16} aria-hidden style={{ flex: 'none' }} />
              <span>{t('cabinet.feed.project', { title: post.project.title })}</span>
            </Group>
          </Anchor>
        )}
        {post.imageUrl && (
          <Image src={post.imageUrl} alt={t('cabinet.feed.image')} radius="md" w="100%" h="auto" mah={compact ? 240 : 520} fit="cover" loading="lazy" decoding="async" />
        )}
        {post.body && <LinkifiedText text={post.body} lineClamp={compact ? 6 : undefined} />}
      </Stack>
    </Card>
  )
}
