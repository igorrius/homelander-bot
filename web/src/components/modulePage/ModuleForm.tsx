import { Alert, Button, Group, Loader, Stack } from '@mantine/core'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import { type FormOpen, type PageReply, type PageSurface, uploadFormFile, useOpenForm, useSubmitForm } from '../../api/modulePages'
import { errorText } from '../../lib/errors'
import { FieldInput } from '../../pages/admin/ModuleSettingsForm'
import { FormFilesContext, type FormFileRef, initial, payload, PeopleContext, type Values } from '../../pages/admin/settingsValues'
import { formErrors } from './pageKit'

export interface ModuleFormBodyProps {
  open: FormOpen
  pending: boolean
  reply: PageReply | null
  /** A refusal of the core (no access, too many tries), already in words. */
  failure?: string | null
  onSubmit(values: Values): void
  onCancel?(): void
  /** Uploads a file for a files field (none: the form can't take files here). */
  upload?(field: string, file: File): Promise<FormFileRef>
}

/** A module's form: its fields drawn like settings, the answer's errors at their fields. */
export function ModuleFormBody({ open, pending, reply, failure, onSubmit, onCancel, upload }: ModuleFormBodyProps) {
  const { t, i18n } = useTranslation()
  const fields = open.form.fields
  const [values, setValues] = useState<Values>(() => initial(fields, open.values ?? {}))
  const errs = formErrors(t, reply?.errors)
  const message = failure ?? (reply && !reply.ok && reply.text ? reply.text : null)
  return (
    <FormFilesContext.Provider value={{ upload, known: open.form.files ?? {} }}>
    <PeopleContext.Provider value={open.form.people ?? {}}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          onSubmit(payload(fields, values))
        }}
      >
        <Stack>
          {message && <Alert color="red" variant="light" data-testid="form-error">{message}</Alert>}
          {fields.map((f) => (
            <FieldInput key={f.key} f={f} value={values[f.key]} error={errs[f.key]} secretSet={false}
              onChange={(v) => setValues((s) => ({ ...s, [f.key]: v }))} />
          ))}
          <Group justify="flex-end">
            {onCancel && <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>}
            <Button type="submit" loading={pending}>{pickText(open.form.submit, i18n.language) || t('modulePage.submit')}</Button>
          </Group>
        </Stack>
      </form>
    </PeopleContext.Provider>
    </FormFilesContext.Provider>
  )
}

export interface ModuleFormProps {
  module: string
  form: string
  /** Values a button or a form block prefilled. */
  values?: Record<string, unknown>
  arg: string
  surface: PageSurface
  /** The record whose card the form is opened on (record surfaces). */
  record?: number
  onDone(reply: PageReply): void
  onCancel?(): void
}

/** Opens a form of a module for the signed-in person and sends it; onDone gets an accepted answer. */
export function ModuleForm({ module, form, values, arg, surface, record, onDone, onCancel }: ModuleFormProps) {
  const { t, i18n } = useTranslation()
  const opener = useOpenForm()
  const submit = useSubmitForm()
  const [reply, setReply] = useState<PageReply | null>(null)
  const { mutate } = opener
  const key = JSON.stringify(values ?? null)
  useEffect(() => {
    mutate({ module, form, values: JSON.parse(key) as Record<string, unknown> | undefined })
  }, [mutate, module, form, key])
  if (opener.error) return <Alert color="red" variant="light">{errorText(t, opener.error)}</Alert>
  if (!opener.data) return <Loader size="sm" />
  const failure = submit.error ? errorText(t, submit.error)
    : reply?.error === 'limited' ? t('errors.page_limited')
      : reply?.error ? t('errors.page_failed') : null
  return (
    <ModuleFormBody key={key} open={opener.data} pending={submit.isPending} reply={reply} failure={failure} onCancel={onCancel}
      upload={(field, file) => uploadFormFile(module, form, field, file)}
      onSubmit={(v) => submit.mutate({ module, form, values: v, arg, surface, record, lang: i18n.language }, {
        onSuccess: (r) => {
          setReply(r)
          if (r.ok && !r.error) onDone(r)
        },
      })} />
  )
}
