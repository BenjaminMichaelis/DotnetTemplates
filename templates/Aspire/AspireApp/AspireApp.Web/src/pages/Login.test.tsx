import { beforeEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { apiClient } from '@/services/apiClient'
import { renderWithProviders } from '@/test/renderWithProviders'
import Login from './Login'

vi.mock('@/services/apiClient', () => ({
  apiClient: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
}))

describe('Login', () => {
  beforeEach(() => {
    vi.mocked(apiClient.get).mockRejectedValue(new Error('not signed in'))
    vi.mocked(apiClient.post).mockReset()
  })

  it('submits the credentials typed into the labelled fields', async () => {
    const user = userEvent.setup()
    vi.mocked(apiClient.post).mockResolvedValue({
      userId: '1',
      userName: 'a@b.c',
      email: 'a@b.c',
      isAuthenticated: true,
    })
    renderWithProviders(<Login />, { route: '/login', path: '/login' })

    await user.type(screen.getByRole('textbox', { name: /email/i }), 'a@b.c')
    await user.type(screen.getByLabelText(/password/i), 'P@ssw0rd!')
    await user.click(screen.getByRole('button', { name: /login/i }))

    expect(apiClient.post).toHaveBeenCalledWith('/api/auth/login', {
      email: 'a@b.c',
      password: 'P@ssw0rd!',
    })
    expect(await screen.findByText('Navigated to /my-rooms')).toBeInTheDocument()
  })

  it('renders the register link as a real router link', async () => {
    const user = userEvent.setup()
    renderWithProviders(<Login />, { route: '/login', path: '/login' })

    const link = screen.getByRole('link', { name: 'Register' })
    expect(link).toHaveAttribute('href', '/register')

    await user.click(link)
    expect(await screen.findByText('Navigated to /register')).toBeInTheDocument()
  })
})
