import { Modal, type ModalProps } from '@mantine/core'
import type { ReactNode } from 'react'

/**
 * A dialog whose form may open another on top of it: closing that one leaves the form and what is typed in it.
 * The camera opens from inside the form; a dialog the page opens over the form (the consent) goes in `over`: a stack
 * lies above every dialog outside it.
 */
export function PetDialog({ over, ...props }: Omit<ModalProps, 'stackId'> & { over?: ReactNode }) {
  return <Modal.Stack><Modal {...props} stackId="form" />{over}</Modal.Stack>
}
