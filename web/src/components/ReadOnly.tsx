import type { ReactNode } from 'react'

/**
 * Shows a form as it is but lets nothing in it be changed or sent, for a person whose permissions open the page and
 * not the change (the server would refuse it). Without readOnly the children render as they are.
 */
export function ReadOnly({ readOnly, children }: { readOnly: boolean; children: ReactNode }) {
  if (!readOnly) return <>{children}</>
  return (
    <fieldset disabled data-testid="read-only" style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
      {children}
    </fieldset>
  )
}
