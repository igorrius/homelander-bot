import { Accordion, Badge, Box, Card, Group, Select, Stack, Switch, Text, ThemeIcon } from '@mantine/core'
import { IconBolt, IconClock, IconDatabase, IconRobot, IconRoute, IconWebhook, type Icon } from '@tabler/icons-react'
import { BackLink } from '../../components/BackLink'
import { PageHeader } from '../../components/PageHeader'

type Step = { depth: number; module: string; got: string; did: string[]; ms: string; state: 'ok' | 'failed' | 'skipped'; error?: string }
type Trace = { id: string; at: string; icon: Icon; title: string; sum: string; state: 'ok' | 'failed' | 'retried'; steps: Step[] }

const traces: Trace[] = [
  { id: '1', at: '19:42:10', icon: IconWebhook, title: 'Сигнал ззовні: батарея', sum: '4 модулі, 1 помилка', state: 'failed', steps: [
    { depth: 0, module: 'Батарея', got: 'Отримано сигнал ззовні', did: ['Змінено дані: рівень заряду', 'Надіслано подію «заряд низький»'], ms: '12 мс', state: 'ok' },
    { depth: 1, module: 'Шлагбаум', got: 'Отримано подію «заряд низький»', did: ['Надіслано запит контролеру', 'Надіслано подію «відкрито»'], ms: '0,8 с', state: 'ok' },
    { depth: 2, module: 'Камера', got: 'Отримано подію «відкрито»', did: [], ms: '0,5 с', state: 'failed', error: 'Камера не відповіла. Було 4 спроби, остання о 19:44:45.' },
    { depth: 2, module: 'Журнал', got: 'Отримано подію «відкрито»', did: ['Додано рядок у таблицю «Відкриття»'], ms: '9 мс', state: 'ok' },
  ] },
  { id: '2', at: '19:30:00', icon: IconClock, title: 'За розкладом: графік відключень', sum: '1 модуль, 0,6 с', state: 'ok', steps: [] },
  { id: '3', at: '19:12:37', icon: IconDatabase, title: 'Змінилися дані: стан живлення', sum: '2 модулі, 40 мс', state: 'ok', steps: [] },
  { id: '4', at: '18:55:02', icon: IconBolt, title: 'Подія системи: звернення прострочене', sum: '1 модуль, 2 спроби', state: 'retried', steps: [] },
]
const badge = { ok: ['teal', 'Успішно'], failed: ['red', 'Помилка'], retried: ['yellow', 'Повтор'], skipped: ['gray', 'Пропущено'] } as const

function StepRow({ s }: { s: Step }) {
  return (
    <Box pl={{ base: s.depth * 14, sm: s.depth * 32 }}>
      <Card withBorder padding="sm">
        <Group justify="space-between" align="flex-start" wrap="nowrap" gap="sm">
          <Group gap="sm" align="flex-start" wrap="nowrap" style={{ minWidth: 0 }}>
            <ThemeIcon variant="light" size={32} color={s.state === 'failed' ? 'red' : 'teal'} aria-hidden><IconRobot size={18} stroke={1.6} /></ThemeIcon>
            <Stack gap={2} style={{ minWidth: 0 }}>
              <Text fw={600} size="sm">{s.module}</Text>
              <Text size="sm" c="dimmed">{s.got}</Text>
              {s.did.map((d) => <Text key={d} size="sm">{d}</Text>)}
              {s.error && <Text size="sm" c="red">{s.error}</Text>}
            </Stack>
          </Group>
          <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }} mt={3}>{s.ms}</Text>
        </Group>
      </Card>
    </Box>
  )
}

export function ModuleTracePage() {
  return (
    <Stack maw={960}>
      <BackLink to="/admin/modules">Модулі</BackLink>
      <PageHeader icon={IconRoute} title="Слід подій" description="Що запустило модулі, хто кому передав подію і де сталася помилка. Зберігається 7 днів." />
      <Group align="center" justify="space-between" gap="sm">
        <Select aria-label="Модуль" data={['Усі модулі', 'Батарея', 'Шлагбаум', 'Камера', 'Журнал']} defaultValue="Усі модулі" w={{ base: '100%', xs: 260 }} />
        <Switch label="Лише з помилками" />
      </Group>
      <Accordion variant="separated" defaultValue="1" styles={{ item: { background: "var(--mantine-color-body)", border: "1px solid var(--mantine-color-default-border)" } }}>
        {traces.map((tr) => (
          <Accordion.Item key={tr.id} value={tr.id}>
            <Accordion.Control>
              <Group gap="sm" wrap="nowrap" align="center" pr="sm">
                <ThemeIcon variant="light" size={36} color={badge[tr.state][0]} aria-hidden><tr.icon size={20} stroke={1.6} /></ThemeIcon>
                <Stack gap={0} flex={1} style={{ minWidth: 0 }}>
                  <Text fw={600} size="sm">{tr.title}</Text>
                  <Text size="xs" c="dimmed">{tr.at}, {tr.sum}</Text>
                </Stack>
                <Badge variant="light" color={badge[tr.state][0]} tt="none" style={{ flexShrink: 0 }}>{badge[tr.state][1]}</Badge>
              </Group>
            </Accordion.Control>
            <Accordion.Panel>
              <Stack gap="xs">{tr.steps.map((s, i) => <StepRow key={i} s={s} />)}</Stack>
            </Accordion.Panel>
          </Accordion.Item>
        ))}
      </Accordion>
    </Stack>
  )
}
