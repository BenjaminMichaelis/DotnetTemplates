import { forwardRef } from 'react'
import { Link as RouterLink, type LinkProps as RouterLinkProps } from 'react-router-dom'

/**
 * Adapter that lets MUI components render react-router links from an `href` prop.
 * Registered globally in the theme (MuiLink / MuiButtonBase defaultProps) so that
 * `<Button href="/x">` and `<Link href="/x">` navigate client-side.
 * See https://mui.com/material-ui/integrations/routing/#global-theme-link
 */
const LinkBehavior = forwardRef<
  HTMLAnchorElement,
  Omit<RouterLinkProps, 'to'> & { href: RouterLinkProps['to'] }
>(function LinkBehavior({ href, ...other }, ref) {
  // ButtonBase adds role="button" to non-button roots; reset it so links keep the link role.
  return <RouterLink ref={ref} to={href} {...other} role={undefined} />
})

export default LinkBehavior
