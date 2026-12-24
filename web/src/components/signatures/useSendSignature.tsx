import { useState, type ReactNode } from 'react'
import { consentRequired } from '../../api/consents'
import { useUploadSignature } from '../../api/signatures'
import type { ApiError } from '../../api/client'
import { ConsentDialog } from '../consent/ConsentDialog'

/** Uploads a signature of a document. A person who has not agreed to the data's use yet is asked on the spot (render
 * `dialog`), and the same file is then sent again. */
export function useSendSignature(docId: number): { send(file: File, done: () => void): void; pending: boolean; error: ApiError | null; dialog: ReactNode } {
  const upload = useUploadSignature(docId)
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
    error: consentRequired(upload.error) ? null : upload.error,
    dialog: ask && <ConsentDialog purpose={ask.purpose} onClose={() => setAsk(null)} onAgreed={() => send(ask.file, ask.done)} />,
  }
}
