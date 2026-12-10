import { Button, Container, Stack, Text, Title } from '@mantine/core'
import { Component, type ErrorInfo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'

function ErrorScreen() {
  const { t } = useTranslation()
  return (
    <Container size="sm" py="xl" data-testid="app-error">
      <Stack gap="md" align="flex-start">
        <Title order={2}>{t('appError.title', 'The page could not be opened')}</Title>
        <Text c="dimmed">{t('appError.text', 'A new version of the app may have come out. Reload the page.')}</Text>
        <Button onClick={() => window.location.reload()}>{t('appError.reload', 'Reload')}</Button>
      </Stack>
    </Container>
  )
}

interface Props {
  pathname: string
  children: ReactNode
}

interface State {
  failed: boolean
  /** The address the error happened at: leaving it clears the error. */
  at: string
}

class Boundary extends Component<Props, State> {
  state: State = { failed: false, at: '' }

  static getDerivedStateFromError(): Partial<State> {
    return { failed: true }
  }

  static getDerivedStateFromProps(props: Props, state: State): Partial<State> | null {
    if (!state.failed) return { at: props.pathname }
    return props.pathname !== state.at ? { failed: false, at: props.pathname } : null
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('page failed', error, info.componentStack)
  }

  render() {
    return this.state.failed ? <ErrorScreen /> : this.props.children
  }
}

/**
 * Catches what a page throws while it renders (or fails to load), so the window shows a way out
 * instead of going blank. Moving to another address starts afresh.
 */
export function AppErrorBoundary({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  return <Boundary pathname={pathname}>{children}</Boundary>
}
