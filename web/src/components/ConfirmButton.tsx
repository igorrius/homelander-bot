import { Button, Group, Modal, Text, type ButtonProps } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { useRef, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

/** A button that asks for confirmation in a modal before running onConfirm. */
export function ConfirmButton({ children, message, onConfirm, onOpenChange, confirmDisabled, title, ...props }: ButtonProps & { children: ReactNode; message: ReactNode; onConfirm(): void; /** Called when the dialog opens or closes, e.g. to load what it says. */ onOpenChange?(opened: boolean): void; /** Keeps the confirm button off, e.g. while the dialog's text loads. */ confirmDisabled?: boolean; /** Dialog title when the button shows only an icon. */ title?: string }) {
  const { t } = useTranslation()
  const [opened, { open, close }] = useDisclosure(false, { onOpen: () => onOpenChange?.(true), onClose: () => onOpenChange?.(false) })
  // The dialog stays clickable while it fades out; confirm at most once per opening.
  const confirmed = useRef(false)
  return (
    <>
      <Button
        {...props}
        onClick={() => {
          confirmed.current = false
          open()
        }}
      >
        {children}
      </Button>
      <Modal opened={opened} onClose={close} title={title ?? children} centered>
        {typeof message === 'string' ? <Text mb="lg">{message}</Text> : message}
        <Group justify="flex-end">
          <Button variant="default" onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button
            color={props.color}
            disabled={confirmDisabled}
            onClick={() => {
              if (confirmed.current) return
              confirmed.current = true
              close()
              onConfirm()
            }}
          >
            {t('common.confirm')}
          </Button>
        </Group>
      </Modal>
    </>
  )
}
