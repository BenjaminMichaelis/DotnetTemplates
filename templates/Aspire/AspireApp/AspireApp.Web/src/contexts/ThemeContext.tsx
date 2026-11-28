import type { ReactNode } from 'react'
import { ThemeProvider as MuiThemeProvider, createTheme } from '@mui/material/styles'
import CssBaseline from '@mui/material/CssBaseline'
import type { LinkProps } from '@mui/material/Link'
import LinkBehavior from '@/components/LinkBehavior'

// Matches the key used before the move to MUI's built-in color scheme storage,
// so users keep their saved light/dark preference.
const THEME_STORAGE_KEY = 'AspireAppTheme'

// Light + dark color schemes backed by CSS theme variables.
// https://mui.com/material-ui/customization/dark-mode/
// The 'class' selector lets the user toggle manually (the default media-query
// selector only follows the OS preference).
// https://mui.com/material-ui/customization/css-theme-variables/configuration/
const theme = createTheme({
  cssVariables: {
    colorSchemeSelector: 'class',
  },
  colorSchemes: {
    light: true,
    dark: true,
  },
  components: {
    MuiLink: {
      // Route every MUI <Link href> through react-router.
      defaultProps: {
        component: LinkBehavior,
      } as LinkProps,
    },
    MuiButtonBase: {
      // Route every MUI button-like component with an href (Button, IconButton, ...) through react-router.
      defaultProps: {
        LinkComponent: LinkBehavior,
      },
    },
    MuiCssBaseline: {
      // Plain anchors (e.g. react-router <Link>) are not MUI components, so give
      // them readable colors in dark mode. applyStyles is the documented way to
      // target a color scheme instead of checking theme.palette.mode.
      styleOverrides: (theme) => ({
        a: theme.applyStyles('dark', {
          color: theme.vars.palette.primary.main,
          '&:visited': {
            color: theme.vars.palette.secondary.main,
          },
        }),
      }),
    },
  },
})

export function ThemeProvider({ children }: { children: ReactNode }) {
  return (
    <MuiThemeProvider
      theme={theme}
      defaultMode="system"
      modeStorageKey={THEME_STORAGE_KEY}
      disableTransitionOnChange
      noSsr
    >
      <CssBaseline />
      {children}
    </MuiThemeProvider>
  )
}
