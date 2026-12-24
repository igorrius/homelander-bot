import { Children, type CSSProperties, type ReactNode } from 'react'
import classes from './FieldRow.module.css'

/** Inputs side by side (one under another on a phone), their boxes always on one line. */
export function FieldRow({ children }: { children: ReactNode }) {
  return <div className={classes.row} style={{ '--field-cols': Children.count(children) } as CSSProperties}>{children}</div>
}
