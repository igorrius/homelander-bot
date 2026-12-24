import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { consentRequired } from '../../api/consents'
import { useUploadSignature } from '../../api/signatures'
import { useApiErrors } from '../../lib/errors'
import { voteRefusal } from '../../lib/voteRefusal'
import { ConsentDialog } from '../consent/ConsentDialog'

/** Uploads a signature of a document. A person who has not agreed to the data's use yet is asked on the spot (render
 * `dialog`), and the same file is then sent again. */
export function useSendSignature(docId: number): { send(file: File, done: () => void): void; pending: boolean; error: string | null; dialog: ReactNode } {
  const { t } = useTranslation()
  const upload = useUploadSignature(docId)
  const failed = consentRequired(upload.error) ? null : upload.error
  const { message, fields } = useApiErrors(failed)
  const code = failed?.fields.file ?? ''
  const [ask, setAsk] = useState<{ purpose: string; file: File; done: () => void } | null>(null)
  const send = (file: File, done: () => void) => upload.mutate(file, {
    onSuccess: done,
    onError: (err) => {
      const purpose = consentRequired(err)
      if (purpose) setAsk({ purpose, file, done })
    },
  })
  return {
    send,
    pending: upload.isPending,
    error: code.startsWith('vote_') ? voteRefusal(t, code.slice(5)) : (fields.file ?? message),
    dialog: ask && <ConsentDialog purpose={ask.purpose} onClose={() => setAsk(null)} onAgreed={() => send(ask.file, ask.done)} />,
  }
}
