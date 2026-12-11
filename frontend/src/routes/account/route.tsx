import { Outlet, createFileRoute } from '@tanstack/react-router'
import { throwSignedOut } from '../../lib/auth-redirects'

export const Route = createFileRoute('/account')({
  beforeLoad: ({ context, location }) => {
    if (!context.shell) {
      throwSignedOut({ returnTo: `${location.pathname}${location.searchStr}` })
    }
  },
  component: AccountLayout,
})

function AccountLayout() {
  return <Outlet />
}
