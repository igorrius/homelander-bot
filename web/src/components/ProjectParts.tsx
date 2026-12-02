import { Anchor, Badge, Group, Progress, Stack, Text } from '@mantine/core'
import { IconBuildingBank, IconCash, IconCircleCheck, IconCircleDashed, IconCircleX, IconDots, IconLink, IconPlayerPlay } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import type { PayWay, ProjectStage, ProjectStatus } from '../api/projects'
import { formatMoney, percentOf } from '../lib/money'
import { CopyLinkButton } from './CopyLinkButton'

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

/** Collected of target with a bar, or just "collected" without a target. Amounts in minor units. */
export function ProjectProgress({ collected, target, currency, size = 'md' }: { collected: number; target: number | null; currency: string; size?: 'sm' | 'md' }) {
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
      {target ? <Progress value={pct} size={size === 'sm' ? 'sm' : 'md'} radius="xl" aria-label={t('projects.progress', { pct })} /> : null}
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
        return (
          <Group key={s.id} justify="space-between" align="flex-start" gap="sm" wrap="nowrap" data-testid={`stage-${s.id}`}>
            <Group gap="xs" wrap="nowrap" align="flex-start" style={{ minWidth: 0 }}>
              <Icon size={20} stroke={1.6} color={`var(--mantine-color-${statusColors[s.status]}-6)`} style={{ flex: 'none', marginTop: 1 }} aria-hidden />
              <Stack gap={2} style={{ minWidth: 0 }}>
                <Text fw={500}>{i + 1}. {s.title}</Text>
                <Text size="xs" c="dimmed">
                  {[s.target ? t('projects.target', { amount: formatMoney(s.target, currency, i18n.language) }) : '',
                    s.collectionOpen ? t('projects.collectionOpen') : ''].filter(Boolean).join(' · ')}
                </Text>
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
