import { Badge, Group, Progress, Stack, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { PollOption, PollResult } from '../api/polls'
import { percent } from '../lib/percent'


/** A poll's options with bars, counts and percents of the votes cast, and the decision. */
export function PollResults({ options, result, testId }: { options: PollOption[]; result: PollResult; testId?: string }) {
  const { t } = useTranslation()
  return (
    <Stack gap="sm" data-testid={testId}>
      {options.map((o) => {
        const n = result.counts[o.index] ?? 0
        return (
          <Stack key={o.index} gap={4}>
            <Group justify="space-between" wrap="nowrap" gap="xs">
              <Text size="sm" fw={500} style={{ minWidth: 0 }}>{o.text}</Text>
              <Text size="sm" c="dimmed" style={{ flex: 'none' }}>
                {n} · <span>{`${percent(n, result.cast)}%`}</span>
              </Text>
            </Group>
            <Progress value={percent(n, result.cast)} aria-label={o.text} />
          </Stack>
        )
      })}
      {result.passed !== null && (
        <Badge variant="light" color={result.passed ? 'teal' : 'red'} size="lg">
          {t(result.passed ? 'polls.passed' : 'polls.failed')}
        </Badge>
      )}
    </Stack>
  )
}

