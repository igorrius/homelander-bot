import { Anchor, Badge, Group, Progress, Stack, Text } from '@mantine/core'
import { IconBuildingBank, IconCash, IconCircleCheck, IconCircleDashed, IconCircleX, IconDots, IconLink, IconPlayerPlay } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import type { ContributionState, OtherSource, PayWay, Pending, ProjectStage, ProjectStatus, WorkProgress } from '../api/projects'
import { formatMoney, percentOf } from '../lib/money'
import { progressText } from '../lib/projects'
import { CopyLinkButton } from './CopyLinkButton'
import { ClosingView } from './projects/StageClosing'

const stateColors: Record<ContributionState, string> = { pending: 'orange', confirmed: 'teal', rejected: 'red', cancelled: 'gray', withdrawn: 'gray' }

/** A contribution's state as a badge. */
export function ContributionStateBadge({ state }: { state: ContributionState }) {
  const { t } = useTranslation()
  return <Badge variant="light" color={stateColors[state]} size="sm" style={{ flex: 'none' }}>{t(`projects.money.state.${state}`)}</Badge>
}

const statusColors: Record<ProjectStatus, string> = { idea: 'gray', preparation: 'blue', execution: 'orange', done: 'teal', cancelled: 'red' }

/** A project's or a stage's status as a badge. */
export function ProjectStatusBadge({ status, size }: { status: ProjectStatus; size?: 'sm' | 'md' }) {
  const { t } = useTranslation()
  return (
    <Badge variant="light" color={statusColors[status]} size={size} style={{ flex: 'none' }}>
      {t(`projects.status.${status}`)}
    </Badge>
  )
}

/** How far the work is (§4.3): "Stages: 2 of 5 done" or the team's percentage, with a bar. Never money. */
export function ProjectProgress({ progress, size = 'md' }: { progress: WorkProgress; size?: 'sm' | 'md' }) {
  const { t } = useTranslation()
  const pct = progress.percent
  const text = progressText(t, progress)
  return (
    <Stack gap={6} data-testid="work-progress">
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Text size={size} fw={600} style={{ minWidth: 0 }}>{text}</Text>
        {progress.kind === 'stages' && <Text size={size} c="dimmed" style={{ flex: 'none' }}>{pct}%</Text>}
      </Group>
      <Progress value={pct} size={size === 'sm' ? 'sm' : 'md'} radius="xl" color="blue" aria-label={text} />
    </Stack>
  )
}

/** Collected of target with a bar, or just "collected" without a target. Amounts in minor units. */
export function CollectedBar({ collected, target, currency, size = 'md' }: { collected: number; target: number | null; currency: string; size?: 'sm' | 'md' }) {
  const { t, i18n } = useTranslation()
  const money = (n: number) => formatMoney(n, currency, i18n.language)
  const pct = percentOf(collected, target)
  return (
    <Stack gap={6}>
      <Group justify="space-between" gap="xs" wrap="nowrap">
        <Text size={size} fw={600} style={{ minWidth: 0 }}>
          {target ? t('projects.collectedOf', { collected: money(collected), target: money(target) }) : t('projects.collected', { collected: money(collected) })}
        </Text>
        {target ? <Text size={size} c="dimmed" style={{ flex: 'none' }}>{pct}%</Text> : null}
      </Group>
      {target ? <Progress value={pct} size={size === 'sm' ? 'sm' : 'md'} radius="xl" aria-label={t('projects.collectedPct', { pct })} /> : null}
    </Stack>
  )
}

const stageIcons = { idea: IconCircleDashed, preparation: IconDots, execution: IconPlayerPlay, done: IconCircleCheck, cancelled: IconCircleX }

/** Stages in order with their status and target (read-only). */
export function StageList({ stages, currency }: { stages: ProjectStage[]; currency: string }) {
  const { t, i18n } = useTranslation()
  return (
    <Stack gap="sm">
      {stages.map((s, i) => {
        const Icon = stageIcons[s.status]
        // A stage carries money only while the project collects (§4.3).
        const money = [(s.collected ?? 0) > 0 || s.target ? t('projects.money.stageCollected', { amount: formatMoney(s.collected ?? 0, currency, i18n.language) }) : '',
          s.target ? t('projects.target', { amount: formatMoney(s.target, currency, i18n.language) }) : '',
          s.collectionOpen ? t('projects.collectionOpen') : '',
          s.pending && s.pending.count > 0 ? t('projects.money.pendingShort', { amount: formatMoney(s.pending.amount, currency, i18n.language) }) : '',
          (s.spent ?? 0) > 0 ? t('projects.expenses.stageSpent', { amount: formatMoney(s.spent ?? 0, currency, i18n.language) }) : '',
        ].filter(Boolean).join(' · ')
        return (
          <Group key={s.id} justify="space-between" align="flex-start" gap="sm" wrap="nowrap" data-testid={`stage-${s.id}`}>
            <Group gap="xs" wrap="nowrap" align="flex-start" style={{ minWidth: 0 }}>
              <Icon size={20} stroke={1.6} color={`var(--mantine-color-${statusColors[s.status]}-6)`} style={{ flex: 'none', marginTop: 1 }} aria-hidden />
              <Stack gap={2} style={{ minWidth: 0 }}>
                <Text fw={500}>{i + 1}. {s.title}</Text>
                {money && <Text size="xs" c="dimmed">{money}</Text>}
                {s.status === 'done' && s.closing && <ClosingView closing={s.closing} />}
              </Stack>
            </Group>
            <ProjectStatusBadge status={s.status} size="sm" />
          </Group>
        )
      })}
    </Stack>
  )
}

const payIcons = { jar: IconLink, account: IconBuildingBank, cash: IconCash, other: IconDots }

/** The ways to pay: a jar link, account details with copy buttons, cash and other as text. */
export function PayWays({ ways }: { ways: PayWay[] }) {
  const { t } = useTranslation()
  return (
    <Stack gap="sm">
      {ways.map((w, i) => {
        const Icon = payIcons[w.kind]
        return (
          <Group key={i} gap="sm" align="flex-start" wrap="nowrap" data-testid={`pay-way-${i}`}>
            <Icon size={20} stroke={1.6} style={{ flex: 'none', marginTop: 2 }} aria-hidden />
            <Stack gap={2} style={{ minWidth: 0, flex: 1 }}>
              <Text size="sm" fw={600}>{t(`projects.pay.${w.kind}`)}</Text>
              {w.kind === 'jar' && w.url && (
                <Anchor href={w.url} target="_blank" rel="noopener noreferrer" size="sm" style={{ overflowWrap: 'anywhere' }}>{w.url}</Anchor>
              )}
              {w.kind === 'account' && (
                <>
                  <Text size="sm">{w.recipient}</Text>
                  <Group gap={4} wrap="nowrap">
                    <Text size="sm" ff="monospace" style={{ overflowWrap: 'anywhere' }}>{w.iban}</Text>
                    <CopyLinkButton value={w.iban ?? ''} label={t('projects.copyIban')} />
                  </Group>
                  {w.purpose && (
                    <Group gap={4} wrap="nowrap">
                      <Text size="sm" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{t('projects.purpose', { purpose: w.purpose })}</Text>
                      <CopyLinkButton value={w.purpose} label={t('projects.copyPurpose')} />
                    </Group>
                  )}
                </>
              )}
              {(w.kind === 'cash' || w.kind === 'other') && <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{w.text}</Text>}
            </Stack>
          </Group>
        )
      })}
    </Stack>
  )
}

/**
 * The lines under the progress bar (§5.3): which other sources gave, how many premises contributed, and — for
 * the team only, when `pending` is given — what waits for confirmation.
 */
export function MoneyLines({ others, contributed, counted, pending, currency }: {
  others: OtherSource[]; contributed: number; counted: number; pending?: Pending; currency: string
}) {
  const { t, i18n } = useTranslation()
  const money = (n: number) => formatMoney(n, currency, i18n.language)
  return (
    <Stack gap={2}>
      {others.length > 0 && (
        <Text size="sm" c="dimmed" data-testid="other-sources">
          {t('projects.money.ofWhich', { list: others.map((o) => `${o.name} ${money(o.amount)}`).join(', ') })}
        </Text>
      )}
      {counted > 0 && <Text size="sm" c="dimmed" data-testid="contributed">{t('projects.money.contributed', { contributed, counted })}</Text>}
      {pending && pending.count > 0 && (
        <Text size="sm" c="orange" data-testid="pending">{t('projects.money.pending', { amount: money(pending.amount), n: pending.count })}</Text>
      )}
    </Stack>
  )
}
