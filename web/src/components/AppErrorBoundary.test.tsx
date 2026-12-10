import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useNavigate } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { Providers } from '../Providers'
import { AppErrorBoundary } from './AppErrorBoundary'

function Broken(): never {
  throw new Error('render failed')
}

function Home() {
  const navigate = useNavigate()
  return <button onClick={() => navigate('/broken')}>go</button>
}

function Back() {
  const navigate = useNavigate()
  return <button onClick={() => navigate('/')}>back</button>
}

describe('AppErrorBoundary', () => {
  it('shows a way out instead of an empty window, and clears on another address', () => {
    const err = vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <Providers env="test">
        <MemoryRouter initialEntries={['/']}>
          <Back />
          <AppErrorBoundary>
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/broken" element={<Broken />} />
            </Routes>
          </AppErrorBoundary>
        </MemoryRouter>
      </Providers>,
    )
    fireEvent.click(screen.getByText('go'))
    expect(screen.getByTestId('app-error')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Оновити' })).toBeInTheDocument()
    fireEvent.click(screen.getByText('back'))
    expect(screen.queryByTestId('app-error')).not.toBeInTheDocument()
    expect(screen.getByText('go')).toBeInTheDocument()
    err.mockRestore()
  })
})
