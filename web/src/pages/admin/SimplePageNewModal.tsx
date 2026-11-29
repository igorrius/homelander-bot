import { Alert, Button, Group, Input, Modal, SegmentedControl, Stack, TextInput } from '@mantine/core'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useSite } from '../../api/public'
import { useCreateSimplePage } from '../../api/simplePages'
import { visibilities, type Visibility } from '../../api/types'
import { useApiErrors } from '../../lib/errors'
import { suggestSlug } from '../../lib/slug'

/** Who can read a simple page: everyone, residents or admins. */
export function PageVisibilityControl({ value, onChange }: { value: Visibility; onChange(v: Visibility): void }) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <Input.Wrapper label={t('admin.simplePages.visibility.label')} description={t('admin.simplePages.visibility.hint')} labelProps={{ id }}>
      <SegmentedControl mt={4} aria-labelledby={id} value={value} onChange={(v) => onChange(v as Visibility)}
        data={visibilities.map((v) => ({ value: v, label: t(`admin.data.visibility.${v}`) }))} />
    </Input.Wrapper>
  )
}

/** Creates a page with its title in the default language, then opens its first draft. */
export function SimplePageNewModal({ opened, onClose }: { opened: boolean; onClose(): void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const locale = useSite().data?.defaultLocale ?? 'uk'
  const create = useCreateSimplePage()
  const [title, setTitle] = useState('')
  const [slug, setSlug] = useState<string | null>(null) // null: follow the title
  const [visibility, setVisibility] = useState<Visibility>('residents')
  const { message, fields } = useApiErrors(create.error)
  const shownSlug = slug ?? suggestSlug(title)
  const close = () => {
    create.reset()
    setTitle('')
    setSlug(null)
    setVisibility('residents')
    onClose()
  }
  return (
    <Modal opened={opened} onClose={close} title={t('admin.simplePages.new.title')} centered>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate({ slug: shownSlug, visibility, title: { [locale]: title.trim() } }, {
            onSuccess: (r) => navigate(`/admin/modules/pages/${r.page.id}/versions/${r.draftId}`),
          })
        }}
      >
        <Stack>
          <TextInput label={t('admin.simplePages.new.pageTitle')} value={title} required data-autofocus maxLength={120}
            onChange={(e) => setTitle(e.currentTarget.value)} error={fields[`title.${locale}`]} />
          <TextInput label={t('admin.simplePages.new.slug')} description={t('admin.simplePages.new.slugHint')} value={shownSlug} required
            leftSection="/p/" leftSectionWidth={36} maxLength={63} onChange={(e) => setSlug(e.currentTarget.value.toLowerCase())} error={fields.slug} />
          <PageVisibilityControl value={visibility} onChange={setVisibility} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={close}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" loading={create.isPending} disabled={!title.trim() || !shownSlug}>
              {t('admin.simplePages.new.create')}
            </Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}
