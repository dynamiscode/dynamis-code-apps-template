import { createFileRoute, redirect } from '@tanstack/react-router'

export const Route = createFileRoute('/workspaces/$workspaceId/finance/')({
  beforeLoad: ({ params }) => { throw redirect({ href: `/workspaces/${encodeURIComponent(params.workspaceId)}/finance/accounts` }) },
})
