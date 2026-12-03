import { Alert, Badge, Button, Card, Group, Modal, NumberInput, Select, SimpleGrid, Stack, Text, Textarea } from '@mantine/core'
import { IconCoin } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { consentRequired } from '../../../api/consents'
import { payWayKinds, useContribute, useWithdraw, type PayWayKind, type Project } from '../../../api/projects'
import type { PremiseHit } from '../../../api/types'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { ConsentDialog, ConsentSwitch } from '../../../components/consent/ConsentDialog'
import { DayInput } from '../../../components/DayInput'
import { CollectedBar, ContributionStateBadge, MoneyLines } from '../../../components/ProjectParts'
import { ExpenseLines, SpentLine } from '../../../components/projects/ExpensesBlock'
import { errorText, useApiErrors } from '../../../lib/errors'
import { currencySign, formatMoney, toMinor } from '../../../lib/money'
import { premiseLabel, premisePlace } from '../../../lib/premises'
import { today, useDays } from '../../../lib/projects'

/** The ways a resident may choose: the project's own first, then the rest. */
function wayOptions(p: Project, t: (k: string) => string) {
  const own = p.payWays.map((w) => w.kind)
  const kinds = [...new Set<PayWayKind>([...own, ...payWayKinds])]
  return kinds.map((k) => ({ value: k, label: t(`projects.pay.${k}`) }))
}

/** "I contributed": the premise (only with several), the amount, the way, the day and a note (§5.2). */
function ContributeModal({ p, onClose }: { p: Project; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const contribute = useContribute(p.id)
  const homes = p.mine.filter((h) => h.counted)
  const [premise, setPremise] = useState<string | null>(homes.length === 1 ? String(homes[0].premise.id) : null)
  const [amount, setAmount] = useState<number | ''>('')
  const [way, setWay] = useState<PayWayKind>(p.payWays[0]?.kind ?? 'jar')
  const [day, setDay] = useState(today())
  const [note, setNote] = useState('')
  const [consentFor, setConsentFor] = useState<string | null>(null)
  const { message, fields } = useApiErrors(consentRequired(contribute.error) ? null : contribute.error)
  // A first contribution may need the person's consent to keep money records: ask, then send again.
  const send = () => contribute.mutate({ premiseId: premise ? Number(premise) : null, amount: amount === '' ? 0 : toMinor(amount), way, day, note },
    { onSuccess: onClose, onError: (err) => setConsentFor(consentRequired(err)) })
  return (
    <Modal opened onClose={onClose} title={t('cabinet.contribute.title')} centered>
      <Stack gap="sm" data-testid="contribute-modal">
        <Text size="sm" c="dimmed">{t('cabinet.contribute.hint')}</Text>
        {homes.length > 1 && (
          <Select label={t('cabinet.contribute.premise')} data={homes.map((h) => ({ value: String(h.premise.id), label: premisePlace(t, h.premise) }))}
            value={premise} onChange={setPremise} allowDeselect={false} error={fields.premiseId} required />
        )}
        <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="sm">
          <NumberInput label={t('cabinet.contribute.amount', { currency: currencySign(p.currency, i18n.language) })} value={amount} min={0} decimalScale={2} thousandSeparator=" "
            onChange={(v) => setAmount(typeof v === 'number' ? v : '')} error={fields.amount} required data-autofocus />
          <Select label={t('cabinet.contribute.way')} data={wayOptions(p, t)} value={way} allowDeselect={false}
            onChange={(v) => setWay((v ?? 'jar') as PayWayKind)} error={fields.way} />
        </SimpleGrid>
        <DayInput label={t('cabinet.contribute.day')} value={day} onChange={setDay} error={fields.day} />
        <Textarea label={t('cabinet.contribute.note')} value={note} onChange={(e) => setNote(e.currentTarget.value)} autosize minRows={2} maxLength={300}
          error={fields.note} />
        {(message || fields.collection || fields.contribution) && (
          <Alert color="red">{message ?? fields.collection ?? fields.contribution}</Alert>
        )}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={send} loading={contribute.isPending} disabled={amount === '' || amount <= 0 || (homes.length > 1 && !premise)}
            data-testid="contribute-send">
            {t('cabinet.contribute.send')}
          </Button>
        </Group>
      </Stack>
      {consentFor && <ConsentDialog purpose={consentFor} onClose={() => setConsentFor(null)} onAgreed={send} />}
    </Modal>
  )
}

/** The viewer's homes: the suggestion and what each gave (§5.4: a hint, never a debt). */
function Homes({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const money = (n: number) => formatMoney(n, p.currency, i18n.language)
  const lines = p.mine.filter((h) => h.suggested !== null || h.contributed > 0)
  if (lines.length === 0) return null
  return (
    <Stack gap={2} data-testid="my-homes">
      {lines.map((h) => {
        const premise = premiseLabel(t, h.premise)
        const parts = [h.suggested !== null ? t('projects.money.suggested', { premise, amount: money(h.suggested) }) : '',
          h.contributed > 0 ? t(h.suggested !== null ? 'projects.money.youContributed' : 'projects.money.homeContributed',
            { premise, amount: money(h.contributed) }) : ''].filter(Boolean)
        return <Text key={h.premise.id} size="sm">{parts.join(' · ')}</Text>
      })}
    </Stack>
  )
}

/** The viewer's own "I contributed" with their states; pending ones can be withdrawn. */
function MySubmissions({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const { day } = useDays()
  const withdraw = useWithdraw(p.id)
  if (p.mySubmissions.length === 0) return null
  return (
    <Stack gap="xs" data-testid="my-submissions">
      <Text size="sm" fw={600}>{t('projects.money.mine')}</Text>
      {p.mySubmissions.map((s) => (
        <Group key={s.id} justify="space-between" gap="xs" wrap="nowrap" align="flex-start" data-testid={`submission-${s.id}`}>
          <Stack gap={0} style={{ minWidth: 0 }}>
            <Text size="sm">
              {formatMoney(s.amount, p.currency, i18n.language)} · {t(`projects.pay.${s.way}`)} · {day(s.day)}
              {s.premise && p.mine.filter((h) => h.counted).length > 1 ? ` · ${premiseLabel(t, s.premise)}` : ''}
            </Text>
            {s.reason && <Text size="xs" c="dimmed">{t('projects.money.reason', { reason: s.reason })}</Text>}
          </Stack>
          <Group gap={6} wrap="nowrap">
            <ContributionStateBadge state={s.state} />
            {s.state === 'pending' && (
              <ConfirmButton size="compact-xs" variant="subtle" color="gray" message={t('projects.money.withdrawConfirm')}
                onConfirm={() => withdraw.mutate(s.id)} loading={withdraw.isPending}>
                {t('projects.money.withdraw')}
              </ConfirmButton>
            )}
          </Group>
        </Group>
      ))}
      {withdraw.error && <Text size="sm" c="red">{errorText(t, withdraw.error)}</Text>}
    </Stack>
  )
}

/**
 * The project's money as the viewer may see it, with "I contributed" while a collection is open. Nothing while the
 * project does not collect (§4.3).
 */
export function CollectionCard({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const [open, setOpen] = useState(false)
  const oc = p.openCollection
  const totals = p.totals
  if (!totals) return null
  return (
    <Card withBorder data-testid="collection-card">
      <Stack gap="sm">
        <Text fw={600}>{t('projects.money.title')}</Text>
        <CollectedBar collected={totals.collected} target={totals.target} currency={p.currency} />
        <MoneyLines others={totals.others} contributed={totals.contributed} counted={p.counted ?? 0} pending={totals.pending} currency={p.currency} />
        <SpentLine p={p} />
        {oc && (
          <Text size="sm" fw={500} data-testid="open-collection">
            {oc.title ? t('projects.money.collectingFor', { stage: oc.title }) : t('projects.money.collecting')}
            {oc.title && oc.target ? ` · ${t('projects.target', { amount: formatMoney(oc.target, p.currency, i18n.language) })}` : ''}
          </Text>
        )}
        {p.teamSuggest?.perPremise ? (
          <Text size="sm" c="dimmed">{t('projects.money.perPremise', { amount: formatMoney(p.teamSuggest.perPremise, p.currency, i18n.language) })}</Text>
        ) : null}
        <Homes p={p} />
        {p.can.contribute && (
          <Group>
            <Button leftSection={<IconCoin size={16} />} onClick={() => setOpen(true)} data-testid="i-contributed">{t('projects.money.iContributed')}</Button>
          </Group>
        )}
        <MySubmissions p={p} />
      </Stack>
      {open && <ContributeModal p={p} onClose={() => setOpen(false)} />}
    </Card>
  )
}

/** Which premises contributed, by house, without amounts or names (§6: Open collection, cabinet only). */
export function Contributors({ premises, canBeListed }: { premises: PremiseHit[]; canBeListed?: boolean }) {
  const { t } = useTranslation()
  const listMe = canBeListed ? (
    <ConsentSwitch purpose="projects.open_collection_listing" label={t('projects.money.listMe')} description={t('projects.money.listMeHint')} />
  ) : null
  const byHouse = new Map<string, PremiseHit[]>()
  for (const x of premises) {
    const house = x.houseName || t('premise.common')
    byHouse.set(house, [...(byHouse.get(house) ?? []), x])
  }
  if (premises.length === 0) {
    return (
      <Stack gap="xs">
        <Text size="sm" c="dimmed">{t('projects.money.noContributors')}</Text>
        {listMe}
      </Stack>
    )
  }
  return (
    <Stack gap="xs" data-testid="contributors">
      {[...byHouse.entries()].map(([house, list]) => (
        <Stack key={house} gap={4}>
          <Text size="sm" fw={500}>{house}</Text>
          <Group gap={6}>
            {list.map((x) => <Badge key={x.id} variant="light" color="teal" tt="none">{premiseLabel(t, x)}</Badge>)}
          </Group>
        </Stack>
      ))}
      {listMe}
    </Stack>
  )
}

/**
 * Expenses as residents see them (§6): the spent total (in the money card while the project collects), and the lines
 * with receipts only with Show expense lines on.
 */
export function ExpensesCard({ p }: { p: Project }) {
  const { t } = useTranslation()
  if (!p.expensesOn || (p.collectionOn && !p.can.seeExpenses)) return null
  return (
    <Card withBorder data-testid="expenses-card">
      <Stack gap="sm">
        <Text fw={600}>{t('projects.expenses.title')}</Text>
        {!p.collectionOn && <SpentLine p={p} />}
        <ExpenseLines p={p} />
      </Stack>
    </Card>
  )
}
