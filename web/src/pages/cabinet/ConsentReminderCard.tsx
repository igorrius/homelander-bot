import { Alert, Anchor, Button, Group, Text } from '@mantine/core'
import { IconShieldLock } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyConsent } from '../../api/consents'
import { ConsentDialog } from '../../components/consent/ConsentDialog'

/**
 * Asks a member who has no valid consent to membership (they joined before consent was recorded, or the
 * text changed) to agree. Nothing is blocked meanwhile.
 */
export function ConsentReminderCard() {
  const { t, i18n } = useTranslation()
  const q = useMyConsent('users.account', i18n.language)
  const [asking, setAsking] = useState(false)
  const c = q.data
  if (!c || c.given) return null
  return (
    <Alert color="yellow" icon={<IconShieldLock size={20} />} title={t(c.renewal ? 'myPrivacy.reminder.renewalTitle' : 'myPrivacy.reminder.title')}
      data-testid="consent-reminder">
      <Text size="sm">{t('myPrivacy.reminder.text')}</Text>
      <Group gap="sm" mt="xs">
        <Button size="xs" onClick={() => setAsking(true)}>{t('myPrivacy.reminder.read')}</Button>
        <Anchor component={Link} to="/my/privacy" size="sm">{t('myPrivacy.title')}</Anchor>
      </Group>
      {asking && <ConsentDialog purpose="users.account" onClose={() => setAsking(false)} />}
    </Alert>
  )
}
