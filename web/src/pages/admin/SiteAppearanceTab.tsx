import { Alert, Button, Card, FileButton, Group, Image, Stack, Text, Title } from '@mantine/core'
import { IconPhotoUp, IconRestore } from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { acceptPhotos, pictureTypes } from '../../lib/files'
import { useResetSiteIcon, useUploadSiteIcon } from '../../api/admin'
import { ApiError } from '../../api/client'
import type { Site } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { errorText } from '../../lib/errors'


/** Why an icon was refused, from the server's reason on the "file" field. */
function uploadError(t: TFunction, err: unknown): string {
  const reason = err instanceof ApiError ? err.fields.file : undefined
  if (reason === 'type' || reason === 'size' || reason === 'too_small') return t(`admin.site.appearance.errors.${reason}`)
  return errorText(t, err)
}

/** The site's look: for now, the community's own icon. */
export function SiteAppearanceTab({ site }: { site: Site }) {
  const { t } = useTranslation()
  const upload = useUploadSiteIcon()
  const reset = useResetSiteIcon()
  const custom = site.iconUrl !== ''
  const src = custom ? site.iconUrl : '/favicon.svg'
  const error = upload.error ?? reset.error
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack>
        <div>
          <Title order={3} size="h4">{t('admin.site.appearance.iconTitle')}</Title>
          <Text size="sm" c="dimmed">{t('admin.site.appearance.iconHint')}</Text>
        </div>
        <Group gap="lg" align="flex-end" data-testid="site-icon-preview">
          <Image src={src} alt={t('admin.site.appearance.iconAlt')} w={96} h={96} fit="contain" radius="md" />
          <Image src={src} alt="" w={48} h={48} fit="contain" />
          <Image src={src} alt="" w={16} h={16} fit="contain" />
        </Group>
        <Text size="sm">{custom ? t('admin.site.appearance.custom') : t('admin.site.appearance.default')}</Text>
        {error && <Alert color="red">{uploadError(t, error)}</Alert>}
        <Group>
          <FileButton accept={acceptPhotos(pictureTypes)} onChange={(f) => { reset.reset(); if (f) upload.mutate(f) }}>
            {(props) => (
              <Button {...props} leftSection={<IconPhotoUp size={16} />} loading={upload.isPending}>
                {t('admin.site.appearance.upload')}
              </Button>
            )}
          </FileButton>
          {custom && (
            <ConfirmButton variant="default" leftSection={<IconRestore size={16} />} loading={reset.isPending}
              message={t('admin.site.appearance.resetConfirm')} onConfirm={() => { upload.reset(); reset.mutate() }}>
              {t('admin.site.appearance.reset')}
            </ConfirmButton>
          )}
        </Group>
        <Text size="xs" c="dimmed">{t('admin.site.appearance.requirements')}</Text>
      </Stack>
    </Card>
  )
}
