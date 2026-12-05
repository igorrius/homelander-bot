import { Anchor, Badge, Group, Stack, Text } from '@mantine/core'
import { IconExternalLink } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import type { PenaltyRule as Rule } from '../../api/penalties'

/** The rules item a penalty cites, with its text and a link to that edition. */
export function PenaltyRule({ rule }: { rule: Rule }) {
  const { t } = useTranslation()
  return (
    <Stack gap={4}>
      <Group gap="xs" wrap="wrap">
        <Anchor href={rule.url} target="_blank" rel="noopener" size="sm" fw={600} inline>
          <Group gap={4} wrap="nowrap" component="span">
            {t('admin.penalties.rule.number', { n: rule.anchor })}
            <IconExternalLink size={14} />
          </Group>
        </Anchor>
        {!rule.isCurrent && !rule.pageGone && <Badge size="sm" variant="light" color="yellow">{t('admin.penalties.rule.oldEdition')}</Badge>}
        {rule.pageGone && <Badge size="sm" variant="light" color="gray">{t('admin.penalties.rule.pageGone')}</Badge>}
      </Group>
      {(rule.items?.length ?? 0) > 1 ? (
        <Stack gap={2}>
          {rule.items!.map((it) => (
            <Text key={it.anchor} size="sm">
              <Anchor href={it.url} target="_blank" rel="noopener" inherit fw={600}>{it.anchor}</Anchor>{' '}
              {it.text.startsWith(`${it.anchor}.`) ? it.text.slice(it.anchor.length + 1).trim() : it.text}
            </Text>
          ))}
        </Stack>
      ) : (
        <Text size="sm">{rule.text}</Text>
      )}
      <Text size="xs" c="dimmed">{t('admin.penalties.rule.edition', { title: rule.title, edition: rule.edition })}</Text>
    </Stack>
  )
}
