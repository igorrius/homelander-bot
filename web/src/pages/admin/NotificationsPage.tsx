import { Alert, Button, Card, Divider, Group, Input, Loader, SegmentedControl, Stack, Text } from '@mantine/core'
import { IconBell } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useChats, useLabels, useNotifications, useSaveNotifications } from '../../api/chats'
import { ApiError } from '../../api/client'
import { noticeKinds, type NoticeKind, type NoticeRoute, type NotificationSettings } from '../../api/types'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { keptLabel, reachesSomeone } from '../../lib/chats'
import { errorText } from '../../lib/errors'

const same = (a: NoticeRoute, b: NoticeRoute) => a.to === b.to && (a.to !== 'labels' || a.labelIds.join() === b.labelIds.join())

/** One kind of notice: who gets it. */
function RouteField({ kind, value, onChange, error }: { kind: NoticeKind; value: NoticeRoute; onChange(r: NoticeRoute): void; error?: string }) {
  const { t } = useTranslation()
  const labels = useLabels()
  const chats = useChats()
  const chosen = (labels.data ?? []).filter((l) => value.labelIds.includes(l.id))
  const nowhere = value.to === 'labels' && chosen.length > 0 && chats.data !== undefined && !chosen.some((l) => reachesSomeone(l, chats.data))
  const kept = value.to === 'labels' && chosen.some(keptLabel)
  const labelError = error === 'required' ? t('admin.notifications.labelsRequired')
    : error === 'kept_label' ? t('validation.kept_label') : error ? t('admin.notifications.labelsInvalid') : undefined
  return (
    <Stack gap="xs">
      <Input.Wrapper label={t(`admin.notifications.kinds.${kind}.title`)} description={t(`admin.notifications.kinds.${kind}.hint`)}
        inputWrapperOrder={['label', 'input', 'description']}>
        <div>
          <SegmentedControl mt={4} mb={4} value={value.to} aria-label={t(`admin.notifications.kinds.${kind}.title`)}
            onChange={(v) => onChange({ ...value, to: v as NoticeRoute['to'] })}
            data={(['off', 'admins', 'labels'] as const).map((v) => ({ value: v, label: t(`admin.notifications.to.${v}`) }))} />
        </div>
      </Input.Wrapper>
      {value.to === 'labels' && (
        <LabelMultiSelect label={t('admin.notifications.labels')} value={value.labelIds} onChange={(ids) => onChange({ ...value, labelIds: ids })}
          error={labelError} data-testid={`notice-labels-${kind}`} ordinary />
      )}
      {kept && <Alert color="orange" p="xs" data-testid={`notice-kept-${kind}`}>{t('admin.notifications.kept')}</Alert>}
      {nowhere && <Alert color="orange" p="xs">{t('admin.notifications.noChat')}</Alert>}
    </Stack>
  )
}

function Form({ saved }: { saved: NotificationSettings }) {
  const { t } = useTranslation()
  const save = useSaveNotifications()
  // The admin's unsaved choices by kind; a kind not here shows the saved route.
  const [draft, setDraft] = useState<Partial<Record<NoticeKind, NoticeRoute>>>({})
  const route = (k: NoticeKind) => draft[k] ?? saved.routes[k]
  const changed = noticeKinds.filter((k) => draft[k] && !same(draft[k], saved.routes[k]))
  // Field errors come as raw reasons ("required", "invalid") so each kind can say it in its own words.
  const fields = save.error instanceof ApiError ? save.error.fields : {}
  const message = save.error && Object.keys(fields).length === 0 ? errorText(t, save.error) : null
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack gap="lg">
        {noticeKinds.map((k, i) => (
          <Fragment key={k}>
            {i > 0 && <Divider />}
            <RouteField kind={k} value={route(k)} onChange={(r) => setDraft((d) => ({ ...d, [k]: r }))} error={fields[`routes.${k}`]} />
          </Fragment>
        ))}
        <Text size="xs" c="dimmed">{t('admin.notifications.accessNote')}</Text>
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && changed.length === 0 && <Text size="sm" c="teal">{t('common.saved')}</Text>}
          <Button loading={save.isPending} disabled={changed.length === 0}
            onClick={() => save.mutate({ routes: Object.fromEntries(changed.map((k) => [k, route(k)])) }, { onSuccess: () => setDraft({}) })}>
            {t('common.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** Who gets the system's own notices, kind by kind. */
export function NotificationsPage() {
  const { t } = useTranslation()
  const settings = useNotifications()
  const labels = useLabels()
  return (
    <Stack>
      <PageHeader icon={IconBell} title={t('admin.notifications.title')} description={t('admin.notifications.description')} />
      {settings.isPending || labels.isPending ? (
        <Loader />
      ) : settings.isError ? (
        <Alert color="red">{errorText(t, settings.error)}</Alert>
      ) : (
        <Form saved={settings.data} />
      )}
    </Stack>
  )
}
