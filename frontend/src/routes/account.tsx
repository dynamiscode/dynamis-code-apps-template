import { createFileRoute, Outlet } from '@tanstack/react-router'

// Layout for /account and its children (/account/security). The account
// page itself lives in account/index.tsx; this route only hosts children.
export const Route = createFileRoute('/account')({
  component: () => <Outlet />,
})
