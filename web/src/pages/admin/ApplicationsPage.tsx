import { Alert, Badge, Button, Card, Checkbox, Group, Loader, Modal, NumberInput, Pagination, Stack, Tabs } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconListCheck, IconChecks, IconInbox, IconQrcode, IconSettings } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import { useUsers } from '../../api/admin'
import { useSite } from '../../api/public'
import { useJoinRequests } from '../../api/chats'
import { useApplicationSettings, useApproveApplications, useSaveApplicationSettings } from '../../api/residentList'
import { EmptyState } from '../../components/EmptyState'
import { InviteLink } from '../../components/InviteLink'
import { PageHeader } from '../../components/PageHeader'
import { errorText, useApiErrors } from '../../lib/errors'
import { ApplicationList } from './ApplicationList'
import { JoinRequestList } from './JoinRequestList'
import { useCan } from '../../lib/permissions'

/**
 * The cap on waiting applications (past it the form closes for a while), the hours to send the form from a join request
 * and the days a rejected applicant's data is kept.
 */
function SettingsModal({ opened, onClose }: { opened: boolean; onClose(): void }) {
  const { t } = useTranslation()
  const settings = useApplicationSettings()
  const save = useSaveApplicationSettings()
  const [cap, setCap] = useState<number | string>('')
  const [hours, setHours] = useState<number | string>('')
  const [days, setDays] = useState<number | string>('')
  const { message, fields } = useApiErrors(save.error)
  const value = cap === '' ? settings.data?.pendingCap ?? '' : cap
  const hoursValue = hours === '' ? settings.data?.joinFormHours ?? '' : hours
  const daysValue = days === '' ? settings.data?.rejectedEraseDays ?? '' : days
  const close = () => {
    setCap('')
    setHours('')
    setDays('')
    save.reset()
    onClose()
  }
  return (
    <Modal opened={opened} onClose={close} title={t('admin.applications.settings.title')} centered>
      {settings.isPending ? (
        <Loader size="sm" />
      ) : settings.isError ? (
        <Alert color="red">{errorText(t, settings.error)}</Alert>
      ) : (
        <Stack gap="sm">
          <NumberInput label={t('admin.applications.settings.pendingCap')} description={t('admin.applications.settings.pendingCapHint')}
            min={settings.data.minPendingCap} max={settings.data.maxPendingCap} allowDecimal={false} value={value} onChange={setCap}
            error={fields.pendingCap} />
          <NumberInput label={t('admin.applications.settings.joinFormHours')} description={t('admin.applications.settings.joinFormHoursHint')}
            min={0} max={settings.data.maxJoinFormHours} allowDecimal={false} value={hoursValue} onChange={setHours}
            error={fields.joinFormHours} />
          <NumberInput label={t('admin.applications.settings.rejectedEraseDays')} description={t('admin.applications.settings.rejectedEraseDaysHint')}
            min={0} max={settings.data.maxRejectedEraseDays} allowDecimal={false} value={daysValue} onChange={setDays}
            error={fields.rejectedEraseDays} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>{t('common.cancel')}</Button>
            <Button loading={save.isPending} disabled={value === '' || hoursValue === '' || daysValue === ''}
              onClick={() => save.mutate({ pendingCap: Number(value), joinFormHours: Number(hoursValue), rejectedEraseDays: Number(daysValue) },
                { onSuccess: close })}>
              {t('common.save')}
            </Button>
          </Group>
        </Stack>
      )}
    </Modal>
  )
}

/** How many applications one page shows. */
const pageSize = 50

export function ApplicationsPage() {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const users = useUsers({ status: 'pending_approval', page, pageSize })
  // Approving the last page's applications empties it: step back to the page that still has some.
  const last = users.data ? Math.max(1, Math.ceil(users.data.total / pageSize)) : page
  if (page > last) setPage(last)
  const site = useSite()
  const [inviting, { open, close }] = useDisclosure(false)
  const [setting, settingsModal] = useDisclosure(false)
  const [selected, setSelected] = useState<Set<number>>(new Set())
  const approve = useApproveApplications()
  const [approved, setApproved] = useState<number | null>(null)
  const items = users.data?.items ?? []
  // Only applications still on the page count: an approved one leaves the list.
  const picked = items.filter((u) => selected.has(u.id)).map((u) => u.id)
  const select = (id: number, on: boolean) =>
    setSelected((prev) => {
      const next = new Set(prev)
      if (on) next.add(id)
      else next.delete(id)
      return next
    })
  const allOn = items.length > 0 && picked.length === items.length
  const mayReview = useCan('applications.review') // the resident list and the applications settings
  // Registrations (the community's own applications) and requests to join its Telegram groups (#391).
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'groups' ? 'groups' : 'registrations'
  const joins = useJoinRequests()
  return (
    <Stack>
      <PageHeader icon={IconInbox} title={t('admin.applications.title')} description={t('admin.applications.hint')}
        actions={
          <Group gap="xs">
            {mayReview && (
              <Button variant="default" leftSection={<IconListCheck size={16} />} component={Link} to="/admin/applications/auto-approve">
                {t('admin.residentList.open')}
              </Button>
            )}
            {mayReview && (
              <Button variant="default" leftSection={<IconSettings size={16} />} onClick={settingsModal.open}>
                {t('admin.applications.settings.open')}
              </Button>
            )}
            <Button variant="light" leftSection={<IconQrcode size={16} />} onClick={open}>
              {t('admin.invite.open')}
            </Button>
          </Group>
        } />
      <Tabs value={tab} onChange={(v) => setParams(v === 'groups' ? { tab: 'groups' } : {}, { replace: true })} keepMounted={false}>
        <Tabs.List mb="md">
          <Tabs.Tab value="registrations" rightSection={users.data && users.data.total > 0 ? <Badge size="sm" variant="light">{users.data.total}</Badge> : undefined}>
            {t('admin.joinRequests.tabRegistrations')}
          </Tabs.Tab>
          <Tabs.Tab value="groups" rightSection={joins.data && joins.data.length > 0 ? <Badge size="sm" variant="light" color="orange">{joins.data.length}</Badge> : undefined}>
            {t('admin.joinRequests.tab')}
          </Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="registrations">
          <Stack>
          {approved !== null && (
            <Alert color="green" withCloseButton onClose={() => setApproved(null)}>
              {t('admin.applications.approvedMany', { count: approved })}
            </Alert>
          )}
          {approve.error && <Alert color="red">{errorText(t, approve.error)}</Alert>}
          {users.isPending ? (
            <Loader />
          ) : users.isError ? (
            <Alert color="red">{errorText(t, users.error)}</Alert>
          ) : items.length === 0 ? (
            <Card>
              <EmptyState icon={IconInbox} title={t('admin.applications.empty')} hint={t('admin.applications.emptyHint')}
                action={<Button variant="light" leftSection={<IconQrcode size={16} />} onClick={open}>{t('admin.invite.open')}</Button>} />
            </Card>
          ) : (
            <>
              <Group justify="space-between" gap="sm">
                <Checkbox label={t('admin.applications.selectAll')} checked={allOn} indeterminate={picked.length > 0 && !allOn}
                  onChange={(e) => setSelected(e.currentTarget.checked ? new Set(items.map((u) => u.id)) : new Set())} />
                <Button color="green" leftSection={<IconChecks size={16} />} disabled={picked.length === 0} loading={approve.isPending}
                  onClick={() =>
                    approve.mutate(picked, {
                      onSuccess: (res) => {
                        setApproved(res.approved)
                        setSelected(new Set())
                      },
                    })
                  }>
                  {t('admin.applications.approveSelected', { count: picked.length })}
                </Button>
              </Group>
              <ApplicationList users={items} selected={selected} onSelect={select} />
              {users.data.total > pageSize && (
                <Pagination size="sm" total={Math.ceil(users.data.total / pageSize)} value={page} onChange={setPage} data-testid="applications-pages" />
              )}
            </>
          )}
          </Stack>
        </Tabs.Panel>
        <Tabs.Panel value="groups">
          <JoinRequestList />
        </Tabs.Panel>
      </Tabs>
      <Modal opened={inviting} onClose={close} title={t('admin.invite.title')} size="lg" centered>
        {site.data ? <InviteLink url={site.data.registerUrl} sendToChats /> : site.isError ? <Alert color="red">{errorText(t, site.error)}</Alert> : <Loader size="sm" />}
      </Modal>
      <SettingsModal opened={setting} onClose={settingsModal.close} />
    </Stack>
  )
}
