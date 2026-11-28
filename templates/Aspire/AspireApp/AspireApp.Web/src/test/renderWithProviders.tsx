import type { ReactElement } from 'react'
import { render } from '@testing-library/react'
import { MemoryRouter, Routes, Route, useLocation } from 'react-router-dom'
import { SnackbarProvider } from 'notistack'
import { ThemeProvider } from '@/contexts/ThemeContext'
import { AuthProvider } from '@/contexts/AuthContext'

interface Options {
  /** Initial URL for the in-memory router. */
  route?: string
  /** Route pattern the UI under test is mounted at (e.g. '/room/:friendlyName/manage'). */
  path?: string
}

/**
 * Renders UI inside the same providers the app uses, so tests interact with it the way a user would.
 * A catch-all route renders the current pathname, letting tests assert on navigation.
 */
export function renderWithProviders(ui: ReactElement, { route = '/', path = '/' }: Options = {}) {
  return render(
    <MemoryRouter initialEntries={[route]}>
      <ThemeProvider>
        <SnackbarProvider>
          <AuthProvider>
            <Routes>
              <Route path={path} element={ui} />
              <Route path="*" element={<LocationProbe />} />
            </Routes>
          </AuthProvider>
        </SnackbarProvider>
      </ThemeProvider>
    </MemoryRouter>
  )
}

// eslint-disable-next-line react-refresh/only-export-components -- test helper, never hot-reloaded
function LocationProbe() {
  const { pathname } = useLocation()
  return <p>Navigated to {pathname}</p>
}
