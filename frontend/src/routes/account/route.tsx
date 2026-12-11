import { Outlet, createFileRoute, redirect } from '@tanstack/react-router'

export const Route = createFileRoute('/account')({
  beforeLoad: ({ context, location }) => {
    if (!context.shell) {
      throw redirect({ href: `/login?return_to=${encodeURIComponent(`${location.pathname}${location.searchStr}`)}` })
    }
  },
  component: AccountLayout,
})

function AccountLayout() {
  return <Outlet />
}
