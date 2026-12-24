import { useTranslation } from 'react-i18next'
import { mySignPDFURL, type MySignDoc } from '../../api/signatures'
import { KeyBox } from './KeyBox'
import { useSendSignature } from './useSendSignature'

/** The document's bytes, checked to be the ones the server keeps. */
async function documentBytes(d: MySignDoc): Promise<Uint8Array> {
  const res = await fetch(mySignPDFURL(d.id), { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`document: HTTP ${res.status}`)
  const bytes = new Uint8Array(await res.arrayBuffer())
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))
  if (Array.from(hash, (b) => b.toString(16).padStart(2, '0')).join('') !== d.file.sha256) throw new Error('document: other bytes')
  return bytes
}

/** Signing a document with a key file in the browser: the server gets the finished signature and checks it like any other. */
export function KeySign({ doc }: { doc: MySignDoc }) {
  const { t } = useTranslation()
  const upload = useSendSignature(doc.id)
  return (
    <>
      <KeyBox label={t('signatures.key.sign')} pending={upload.pending} error={upload.error} onSign={async (key) => {
        const p7s = await key.sign(await documentBytes(doc))
        upload.send(new File([p7s as Uint8Array<ArrayBuffer>], `${doc.file.fileName}.p7s`, { type: 'application/pkcs7-signature' }), key.close)
      }} />
      {upload.dialog}
    </>
  )
}
