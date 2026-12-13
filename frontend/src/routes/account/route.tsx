import { Outlet, createFileRoute, useLocation } from '@tanstack/react-router'
import { AccountNav } from '../../components/AccountNav'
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
  const pathname = useLocation({ select: (location) => location.pathname })
  // verify-email is a one-shot inbox flow: no persistent nav
  // (inventory §5) — the shell keeps its workspace panel there, and
  // no compact row here either.
  if (pathname.startsWith('/account/verify-email')) return <Outlet />
  // Desktop: account subnav in the AppShell sidebar panel. Narrow
  // (<lg): compact row above content for one-tap section switching.
  return (
    <>
      <div className="mb-4 lg:hidden">
        <AccountNav variant="compact" />
      </div>
      <Outlet />
    </>
  )
}
