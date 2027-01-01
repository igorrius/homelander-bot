import { Modal, type ModalProps } from '@mantine/core'

/** A dialog whose form may open the camera on top of it: closing the camera leaves the form and what is typed in it. */
export function PetDialog(props: Omit<ModalProps, 'stackId'>) {
  return <Modal.Stack><Modal {...props} stackId="form" /></Modal.Stack>
}
