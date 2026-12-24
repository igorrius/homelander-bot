import { ActionIcon, Alert, Anchor, Button, Card, Code, Group, List, Loader, Stack, Table, Text, Title, Tooltip } from '@mantine/core'
import { IconDownload, IconFileTypePdf, IconRubberStamp, IconSignature, IconTrash, IconUserCheck, IconUserX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useParams } from 'react-router'
import {
  signBundleURL, signCopyURL, signFileURL, useCancelSignDoc, useForgetIdentity, useReviewSignature, useSetSigners, useSignDoc,
  type Signature, type SignDocView, type Signer,
} from '../../api/signatures'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { LabelMultiSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { SignatureBadge, SignatureFacts, SignDocStateBadge } from '../../components/signatures/parts'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime, formatSize } from '../../lib/format'
import { useCan } from '../../lib/permissions'
import { ModuleGate } from './ModuleOff'
import { PeopleMultiSelect } from './SignaturesAdminPage'

/** A signature waiting for an admin: the certificate's name next to the person's names, and the two answers. */
function ConfirmCard({ doc, s, signer }: { doc: SignDocView; s: Signature; signer: Signer }) {
  const { t } = useTranslation()
  const review = useReviewSignature(doc.id)
  return (
    <Alert color="orange" icon={<IconUserCheck />} title={t('signatures.review.title', { name: signer.name })} data-testid={`confirm-${s.id}`}>
      <Stack gap="xs">
        <Text size="sm">{t('signatures.review.intro')}</Text>
        <List size="sm" spacing={2}>
          <List.Item>{t('signatures.review.cert')}: <b>{s.certName}</b> ({s.certIssuer})</List.Item>
          <List.Item>{t('signatures.review.person')}: <b>{signer.personName ?? signer.name}</b></List.Item>
          {signer.ownerNames && signer.ownerNames.length > 0 && (
            <List.Item>{t('signatures.review.owners')}: {signer.ownerNames.join('; ')}</List.Item>
          )}
        </List>
        <Text size="xs" c="dimmed">{t('signatures.review.once')}</Text>
        {review.isError && <Text c="red" size="sm">{errorText(t, review.error)}</Text>}
        <Group gap="xs">
          <Button size="xs" color="green" leftSection={<IconUserCheck size={14} />} loading={review.isPending}
            onClick={() => review.mutate({ signature: s.id, confirm: true })} data-testid="confirm-yes">{t('signatures.review.confirm')}</Button>
          <ConfirmButton size="xs" color="red" variant="light" leftSection={<IconUserX size={14} />} message={t('signatures.review.refuseConfirm')}
            onConfirm={() => review.mutate({ signature: s.id, confirm: false })}>{t('signatures.review.refuse')}</ConfirmButton>
        </Group>
      </Stack>
    </Alert>
  )
}

/** Adding and removing signers, while nobody has signed. */
function SignersEditor({ doc }: { doc: SignDocView }) {
  const { t } = useTranslation()
  const set = useSetSigners(doc.id)
  const { message, fields } = useApiErrors(set.error)
  const [people, setPeople] = useState<{ id: number; name: string }[]>([])
  const [labels, setLabels] = useState<number[]>([])
  return (
    <Card withBorder>
      <Stack gap="xs">
        <Text fw={500}>{t('signatures.signers.add')}</Text>
        <PeopleMultiSelect label={t('signatures.create.people')} value={people} onChange={setPeople} error={fields.userIds} />
        <LabelMultiSelect label={t('signatures.create.labels')} value={labels} onChange={setLabels} error={fields.labelIds} />
        {(message || fields.signers) && <Text c="red" size="sm">{message ?? fields.signers}</Text>}
        <Group>
          <Button size="xs" disabled={people.length === 0 && labels.length === 0} loading={set.isPending}
            onClick={() => set.mutate({ add: people.map((p) => p.id), addLabels: labels }, { onSuccess: () => { setPeople([]); setLabels([]) } })}>
            {t('signatures.signers.addButton')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

function SignersTable({ doc, files }: { doc: SignDocView; files: boolean }) {
  const { t, i18n } = useTranslation()
  const set = useSetSigners(doc.id)
  const forget = useForgetIdentity(doc.id)
  const editable = !doc.source && doc.state === 'open' && !doc.signatures.some((s) => s.status !== 'rejected')
  return (
    <Card withBorder p={0}>
      <Table.ScrollContainer minWidth={640}>
        <Table verticalSpacing="sm">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('signatures.signers.person')}</Table.Th>
              <Table.Th>{t('signatures.signers.signature')}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {doc.signerList.map((sg) => {
              const sigs = doc.signatures.filter((s) => s.signerId === sg.id)
              const last = sigs[sigs.length - 1]
              return (
                <Table.Tr key={sg.id} data-testid={`signer-${sg.id}`}>
                  <Table.Td style={{ verticalAlign: 'top' }}>
                    <Text size="sm" fw={500}>{sg.userId ? <PageLink to={`/admin/users/${sg.userId}`} size="sm">{sg.name}</PageLink> : sg.name}</Text>
                    {sg.identity && (
                      <Group gap={4}>
                        <Text size="xs" c="dimmed">{t('signatures.signers.identity', { name: sg.identity })}</Text>
                        {sg.userId && (
                          <ConfirmButton size="compact-xs" variant="subtle" color="gray" message={t('signatures.signers.forgetConfirm')}
                            onConfirm={() => forget.mutate(sg.userId!)}>{t('signatures.signers.forget')}</ConfirmButton>
                        )}
                      </Group>
                    )}
                  </Table.Td>
                  <Table.Td style={{ verticalAlign: 'top' }}>
                    {!last && <Text size="sm" c="dimmed">{t('signatures.signers.waiting')}</Text>}
                    {last && (
                      <Stack gap={4}>
                        <Group gap="xs">
                          <SignatureBadge s={last} />
                          <Text size="xs" c="dimmed">{formatDateTime(last.uploadedAt, i18n.language)}</Text>
                          {files && <Tooltip label={t('signatures.signers.download')}>
                            <ActionIcon variant="subtle" size="sm" component="a" href={signFileURL(doc.id, last.fileId, true)} aria-label={t('signatures.signers.download')}>
                              <IconDownload size={14} />
                            </ActionIcon>
                          </Tooltip>}
                        </Group>
                        <SignatureFacts s={last} />
                        {sigs.length > 1 && <Text size="xs" c="dimmed">{t('signatures.signers.attempts', { count: sigs.length })}</Text>}
                      </Stack>
                    )}
                  </Table.Td>
                  <Table.Td style={{ verticalAlign: 'top', width: 40 }}>
                    {editable && sg.userId && doc.signerList.length > 1 && (
                      <Tooltip label={t('signatures.signers.remove')}>
                        <ActionIcon variant="subtle" color="red" onClick={() => set.mutate({ remove: [sg.userId!] })} aria-label={t('signatures.signers.remove')}>
                          <IconTrash size={16} />
                        </ActionIcon>
                      </Tooltip>
                    )}
                  </Table.Td>
                </Table.Tr>
              )
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Card>
  )
}

/** One document for signature: its PDF, who signed, what waits for an admin, and the bundle to keep. */
export function SignaturePage() {
  const { t, i18n } = useTranslation()
  const id = Number(useParams().id)
  const doc = useSignDoc(id)
  const cancel = useCancelSignDoc(id)
  const seesVotes = useCan('meetings.votes')
  const d = doc.data
  // A voting sheet says how its signer voted.
  const voting = d?.source === 'meeting'
  const files = !voting || seesVotes
  return (
    <Stack>
      <BackLink to="/admin/signatures">{t('signatures.admin.title')}</BackLink>
      <ModuleGate code="signatures">
        {doc.isPending && <Loader />}
        {doc.isError && <Alert color="red">{errorText(t, doc.error)}</Alert>}
        {d && (
          <Stack>
            <PageHeader icon={IconSignature} title={d.title} description={<Group gap="xs"><SignDocStateBadge state={d.state} />
              <Text size="sm" c="dimmed">{t('signatures.admin.signedOf', { signed: d.signed, total: d.signers })}</Text></Group>}
              actions={<Group gap="xs">
                {d.signed > 0 && files && <Tooltip label={t('signatures.doc.copyHint')} multiline w={300}>
                  <Button variant="default" leftSection={<IconRubberStamp size={16} />} component="a" target="_blank" rel="noopener"
                    href={signCopyURL(d.id, i18n.language)} data-testid="sign-copy">{t('signatures.doc.copy')}</Button>
                </Tooltip>}
                {d.signed > 0 && files && <Button variant="default" leftSection={<IconDownload size={16} />} component="a" href={signBundleURL(d.id)}
                  data-testid="sign-bundle">{t('signatures.doc.bundle')}</Button>}
                {d.state === 'open' && !voting && <ConfirmButton color="red" variant="light" message={t('signatures.doc.cancelConfirm')}
                  onConfirm={() => cancel.mutate()} loading={cancel.isPending}>{t('signatures.doc.cancel')}</ConfirmButton>}
              </Group>} />
            {voting && <Alert color="gray" variant="light">{t('signatures.doc.voting')}</Alert>}
            {d.note && <Text style={{ whiteSpace: 'pre-wrap' }}>{d.note}</Text>}
            <Card withBorder>
              <Group justify="space-between" wrap="nowrap">
                <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
                  <IconFileTypePdf size={28} />
                  <Stack gap={0} style={{ minWidth: 0 }}>
                    {files ? <Anchor href={signFileURL(d.id, d.file.id)} target="_blank" rel="noopener" fw={500} truncate>{d.file.fileName}</Anchor>
                      : <Text fw={500} truncate>{d.file.fileName}</Text>}
                    <Text size="xs" c="dimmed">{formatSize(d.file.size)} · {formatDateTime(d.createdAt, i18n.language)}</Text>
                  </Stack>
                </Group>
                <Tooltip label={t('signatures.doc.hashHint')}><Code style={{ fontSize: 11 }}>SHA-256 {d.sha256.slice(0, 16)}…</Code></Tooltip>
              </Group>
            </Card>
            {d.signatures.filter((s) => s.status === 'confirm').map((s) => {
              const sg = d.signerList.find((x) => x.id === s.signerId)
              return sg ? <ConfirmCard key={s.id} doc={d} s={s} signer={sg} /> : null
            })}
            <Title order={4}>{t('signatures.signers.title')}</Title>
            <SignersTable doc={d} files={files} />
            {d.state === 'open' && !voting && !d.signatures.some((s) => s.status !== 'rejected') && <SignersEditor doc={d} />}
            {d.state === 'signed' && d.completedAt && <Alert color="green">{t('signatures.doc.completed', { at: formatDateTime(d.completedAt, i18n.language) })}</Alert>}
            {d.state === 'cancelled' && d.cancelledAt && <Alert color="gray">{t('signatures.doc.cancelled', { at: formatDateTime(d.cancelledAt, i18n.language) })}</Alert>}
          </Stack>
        )}
      </ModuleGate>
    </Stack>
  )
}
