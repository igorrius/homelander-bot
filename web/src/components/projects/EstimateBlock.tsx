import { ActionIcon, Button, Card, Group, Modal, NumberInput, Progress, Select, SimpleGrid, Stack, Switch, Table, Text, TextInput, Title, Tooltip } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconDownload, IconHistory, IconPaperclip, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Project } from '../../api/projects'
import { currencySign, formatMoney } from '../../lib/money'

// PROTOTYPE (#460): made-up lines for the demo's project 4, texts in place. No API yet.
export interface EstimateLine { id: number; stageId: number; what: string; qty: number; unit: string; price: number; fact: number }
export const mockLines: EstimateLine[] = [
  { id: 1, stageId: 5, what: 'Акумулятор LiFePO4 100 А·год', qty: 1, unit: 'шт', price: 890000, fact: 900000 },
  { id: 2, stageId: 5, what: 'Інвертор 3 кВт', qty: 1, unit: 'шт', price: 280000, fact: 280000 },
  { id: 3, stageId: 5, what: 'Доставка', qty: 1, unit: 'послуга', price: 30000, fact: 0 },
  { id: 4, stageId: 6, what: 'Кабель і автомати', qty: 120, unit: 'м', price: 3500, fact: 45000 },
  { id: 5, stageId: 6, what: 'Світильники з датчиком руху', qty: 24, unit: 'шт', price: 15000, fact: 0 },
  { id: 6, stageId: 6, what: 'Роботи електрика', qty: 1, unit: 'послуга', price: 520000, fact: 0 },
]
const sum = (l: EstimateLine) => Math.round(l.qty * l.price)
const total = (ls: EstimateLine[]) => ls.reduce((n, l) => n + sum(l), 0)

function useMoney(p: Project) {
  const { i18n } = useTranslation()
  return (n: number) => formatMoney(n, p.currency, i18n.language)
}

/** Spent beside planned, as a bar: red only when over. */
function PlanFact({ p, plan, fact }: { p: Project; plan: number; fact: number }) {
  const money = useMoney(p)
  return (
    <Stack gap={6} data-testid="plan-fact">
      <Group justify="space-between" gap="xs">
        <Text fw={600}>Витрачено {money(fact)} із запланованих {money(plan)}</Text>
        <Text size="sm" c={fact > plan ? 'red' : 'dimmed'}>{fact > plan ? `перевищено на ${money(fact - plan)}` : `залишилось ${money(plan - fact)}`}</Text>
      </Group>
      <Progress value={plan ? Math.min(100, (fact * 100) / plan) : 0} color={fact > plan ? 'red' : 'blue'} radius="xl" aria-label="Витрачено із запланованого" />
    </Stack>
  )
}

function LineModal({ p, line, onClose }: { p: Project; line?: EstimateLine; onClose(): void }) {
  const { i18n } = useTranslation()
  const money = useMoney(p)
  const [qty, setQty] = useState<number | string>(line?.qty ?? 1)
  const [price, setPrice] = useState<number | string>(line ? line.price / 100 : '')
  return (
    <Modal opened onClose={onClose} title={line ? 'Змінити рядок кошторису' : 'Новий рядок кошторису'} centered size="lg">
      <Stack gap="sm">
        <TextInput label="Що" defaultValue={line?.what} required data-autofocus />
        <Select label="Етап" allowDeselect={false} defaultValue={String(line?.stageId ?? p.stages[0]?.id)}
          data={p.stages.map((s, i) => ({ value: String(s.id), label: `${i + 1}. ${s.title}` }))} />
        <SimpleGrid cols={{ base: 1, xs: 3 }} spacing="sm">
          <NumberInput label="Кількість" value={qty} onChange={setQty} min={0} decimalScale={3} />
          <Select label="Одиниця" defaultValue={line?.unit ?? 'шт'} data={['шт', 'м', 'м²', 'год', 'послуга']} searchable />
          <NumberInput label={`Ціна за одиницю, ${currencySign(p.currency, i18n.language)}`} value={price} onChange={setPrice} min={0} decimalScale={2} thousandSeparator=" " />
        </SimpleGrid>
        <Group justify="space-between"><Text size="sm" c="dimmed">Сума рахується сама</Text><Text fw={700}>{money(Math.round(Number(qty) * Number(price) * 100))}</Text></Group>
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>Скасувати</Button>
          <Button onClick={onClose}>Зберегти</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

function Lines({ p, lines, onEdit }: { p: Project; lines: EstimateLine[]; onEdit?(l: EstimateLine): void }) {
  const { i18n } = useTranslation()
  const money = useMoney(p)
  const phone = useMediaQuery('(max-width: 48em)')
  const num = (n: number) => new Intl.NumberFormat(i18n.language).format(n)
  const how = (l: EstimateLine) => (l.qty === 1 && l.unit === 'послуга' ? 'послуга' : `${num(l.qty)} ${l.unit} × ${money(l.price)}`)
  const fact = (l: EstimateLine) => <Text span inherit c={l.fact > sum(l) ? 'red' : l.fact ? undefined : 'dimmed'}>{l.fact ? money(l.fact) : '—'}</Text>
  const actions = (l: EstimateLine) => onEdit && (
    <Group gap={2} wrap="nowrap" justify="flex-end">
      <Tooltip label="Змінити"><ActionIcon variant="subtle" color="gray" onClick={() => onEdit(l)} aria-label={`Змінити: ${l.what}`}><IconPencil size={16} /></ActionIcon></Tooltip>
      <Tooltip label="Видалити"><ActionIcon variant="subtle" color="red" aria-label={`Видалити: ${l.what}`}><IconTrash size={16} /></ActionIcon></Tooltip>
    </Group>
  )
  if (phone) {
    return (
      <Stack gap={0}>
        {lines.map((l, i) => (
          <Stack key={l.id} gap={2} py="xs" style={i ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
            <Group justify="space-between" wrap="nowrap" align="flex-start" gap="xs">
              <Text size="sm" fw={500}>{l.what}</Text>{actions(l)}
            </Group>
            <Text size="xs" c="dimmed">{how(l)}</Text>
            <Group justify="space-between"><Text size="sm">План {money(sum(l))}</Text><Text size="sm">Факт {fact(l)}</Text></Group>
          </Stack>
        ))}
      </Stack>
    )
  }
  return (
    <Table layout="fixed" verticalSpacing="xs" horizontalSpacing="xs">
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Що</Table.Th><Table.Th w="26%">Кількість і ціна</Table.Th><Table.Th w="16%" ta="right">План</Table.Th><Table.Th w="16%" ta="right">Факт</Table.Th>
          {onEdit && <Table.Th w={76} />}
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {lines.map((l) => (
          <Table.Tr key={l.id}>
            <Table.Td>{l.what}</Table.Td>
            <Table.Td c="dimmed" style={{ whiteSpace: 'nowrap' }}>{how(l)}</Table.Td>
            <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{money(sum(l))}</Table.Td>
            <Table.Td ta="right" style={{ whiteSpace: 'nowrap' }}>{fact(l)}</Table.Td>
            {onEdit && <Table.Td>{actions(l)}</Table.Td>}
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  )
}

function StageEstimates({ p, onEdit }: { p: Project; onEdit?(l: EstimateLine): void }) {
  const money = useMoney(p)
  return (
    <>
      {p.stages.map((s, i) => {
        const lines = mockLines.filter((l) => l.stageId === s.id)
        const outside = (s.spent ?? 0) - lines.reduce((n, l) => n + l.fact, 0)
        return (
          <Card key={s.id} withBorder padding="sm">
            <Stack gap="xs">
              <Group justify="space-between" gap="xs">
                <Text fw={600}>{i + 1}. {s.title}</Text>
                <Text size="sm">План {money(total(lines))} · Факт {money(s.spent ?? 0)}</Text>
              </Group>
              <Lines p={p} lines={lines} onEdit={onEdit} />
              {outside > 0 && <Text size="sm" c="dimmed">Поза кошторисом: {money(outside)}</Text>}
            </Stack>
          </Card>
        )
      })}
    </>
  )
}

/** The estimate in the management view. */
export function EstimateBlock({ p }: { p: Project }) {
  const [editing, setEditing] = useState<EstimateLine | 'new' | null>(null)
  return (
    <Card withBorder data-testid="manage-estimate">
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={2} size="h4">Кошторис</Title>
          <Text size="sm" c="dimmed">Що заплановано зробити й купити та скільки це коштуватиме. Факт рахується з витрат проєкту.</Text>
        </Stack>
        <Switch label="Вести кошторис" defaultChecked />
        <Switch label="Показувати кошторис мешканцям" description="Мешканці бачать у кабінеті рядки, план і факт. Вимкнено: кошторис бачать лише команда й адміністратори." defaultChecked />
        <PlanFact p={p} plan={total(mockLines)} fact={p.spent ?? 0} />
        <Group gap="xs">
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} data-testid="add-line">Додати рядок</Button>
          <Button variant="subtle" color="gray" leftSection={<IconPaperclip size={16} />}>Файл від підрядника</Button>
          <Button variant="subtle" color="gray" leftSection={<IconHistory size={16} />}>Історія змін</Button>
          <Button variant="subtle" color="gray" leftSection={<IconDownload size={16} />}>Excel</Button>
        </Group>
        <StageEstimates p={p} onEdit={setEditing} />
      </Stack>
      {editing && <LineModal p={p} line={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
    </Card>
  )
}

/** The estimate as residents see it. */
export function EstimateCard({ p }: { p: Project }) {
  if (p.id !== 4) return null
  return (
    <Card withBorder data-testid="estimate-card">
      <Stack gap="sm">
        <Text fw={600}>Кошторис</Text>
        <PlanFact p={p} plan={total(mockLines)} fact={p.spent ?? 0} />
        <StageEstimates p={p} />
      </Stack>
    </Card>
  )
}
