import { Alert, Anchor, Button, Group, Loader, Modal, ScrollArea, Stack, Switch, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useGiveConsent, useMyConsent, useWithdrawConsent } from '../../api/consents'
import { errorText } from '../../lib/errors'
import { ConfirmButton } from '../ConfirmButton'
import { RenderedPage } from '../RenderedPage'

/**
 * The consent text of a purpose with "I agree"; onAgreed runs once consent is recorded. In a stack of dialogs close it by
 * `opened`, not by taking it away: the stack would go on counting it as the one on top.
 */
export function ConsentDialog({ purpose, opened = true, onClose, onAgreed }: { purpose: string; opened?: boolean; onClose(): void; onAgreed?(): void }) {
  const { t, i18n } = useTranslation()
  const q = useMyConsent(purpose, i18n.language)
  const give = useGiveConsent()
  const c = q.data
  return (
    <Modal stackId="consent" opened={opened} onClose={onClose} title={c?.title ?? t('consent.title')} centered size="lg">
      <Stack gap="sm" data-testid="consent-dialog">
        {q.isPending && <Loader size="sm" />}
        {q.isError && <Alert color="red">{errorText(t, q.error)}</Alert>}
        {c && (
          <>
            <Text size="sm">{t(c.renewal ? 'consent.renewal' : 'consent.intro')}</Text>
            <ScrollArea.Autosize mah={360} type="auto">
              <RenderedPage html={c.html} />
            </ScrollArea.Autosize>
            <Anchor href="/p/privacy" target="_blank" size="sm">{t('consent.policy')}</Anchor>
          </>
        )}
        {give.error && <Alert color="red">{errorText(t, give.error)}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button disabled={!c} loading={give.isPending}
            onClick={() => c && give.mutate({ purpose, documentId: c.documentId }, { onSuccess: () => {
              onClose()
              onAgreed?.()
            } })}>
            {t('consent.agree')}
          </Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/**
 * A switch for an optional consent (e.g. being listed in an open collection). Hidden when the rules ask no
 * consent for the purpose.
 */
export function ConsentSwitch({ purpose, label, description }: { purpose: string; label: string; description?: string }) {
  const { t, i18n } = useTranslation()
  const q = useMyConsent(purpose, i18n.language)
  const withdraw = useWithdrawConsent()
  const [asking, setAsking] = useState(false)
  if (!q.data) return null
  const c = q.data
  return (
    <Stack gap={4}>
      <Group gap="sm" wrap="nowrap" justify="space-between">
        <Switch label={label} description={description} checked={c.given} onChange={() => (c.given ? undefined : setAsking(true))}
          disabled={c.given} />
        {c.given && (
          <ConfirmButton size="compact-xs" variant="subtle" color="gray" message={t('consent.withdrawConfirm', { purpose: c.title })}
            loading={withdraw.isPending} onConfirm={() => withdraw.mutate(purpose)}>
            {t('consent.withdraw')}
          </ConfirmButton>
        )}
      </Group>
      {withdraw.error && <Text size="sm" c="red">{errorText(t, withdraw.error)}</Text>}
      {asking && <ConsentDialog purpose={purpose} onClose={() => setAsking(false)} />}
    </Stack>
  )
}
