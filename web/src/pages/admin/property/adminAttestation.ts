import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ApiError } from '../../../api/client'
import { useAttestation } from '../../../api/consents'

const purpose = 'property.verification'

/**
 * Whether papers attached to a record are someone else's for the admin `me`, so that the admin must attest
 * they may hand them over. The server decides the same way; `person` is the record's person with an account
 * (an ownership's owner, a power of attorney's representative), `uploader` who gave the papers (the admin
 * for a new upload).
 */
export function othersPapers(kind: 'ownership' | 'poa', person: number | null | undefined, uploader: number | null | undefined,
  me: number | null | undefined): boolean {
  const known = (x: number | null | undefined): x is number => x !== null && x !== undefined
  if (kind === 'ownership') return !(known(person) && (person === me || person === uploader))
  // A power of attorney carries the grantor's data: only papers its representative sent themselves are theirs.
  return !(known(person) && person === uploader && person !== me)
}

export interface AdminAttestationState {
  /** The checkbox is shown: the papers are someone else's and the rules have a text to confirm. */
  shown: boolean
  checked: boolean
  setChecked(v: boolean): void
  /** The text to send as attestationDocumentId, once confirmed. */
  documentId: number | undefined
  /** Shown and not yet confirmed: the form can't be sent. */
  missing: boolean
  html: string
}

/** The admin's attestation for a dialog: needed per the dialog's own rule, or when the server asked for it. */
export function useAdminAttestation(opened: boolean, needed: boolean, error: unknown): AdminAttestationState {
  const { i18n } = useTranslation()
  const text = useAttestation(purpose, i18n.language, opened)
  const [checked, setChecked] = useState(false)
  const asked = error instanceof ApiError && error.fields.attestation !== undefined
  const shown = !!text.data && (needed || asked)
  return {
    shown, checked, setChecked, html: text.data?.html ?? '',
    documentId: shown && checked ? text.data?.documentId : undefined,
    missing: shown && !checked,
  }
}
