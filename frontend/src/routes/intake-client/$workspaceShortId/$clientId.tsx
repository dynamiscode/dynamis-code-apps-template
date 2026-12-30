import { createFileRoute, notFound, redirect } from '@tanstack/react-router'
import { throwSignedOut } from '../../../lib/auth-redirects'

export const Route = createFileRoute('/intake-client/$workspaceShortId/$clientId')({
  beforeLoad: ({ context, params, location }) => {
    const { workspaceShortId, clientId } = params
    if (!/^[2-9a-hjkmnp-z]{4,}$/.test(clientId)) throw notFound()
    if (!context.shell) throwSignedOut({ returnTo: location.pathname })

    // A short ID can be all digits. Never interpret it as a numeric workspace key.
    const { workspaces } = context.shell
    const workspace = workspaces.find((row) => row.shortId === workspaceShortId)
    if (!workspace) {
      if (workspaces.some((row) => !row.shortId)) throw redirect({ href: '/notifications', replace: true })
      throw notFound()
    }
    throw redirect({
      to: '/workspaces/$workspaceId/clients/$clientId',
      params: { workspaceId: String(workspace.id), clientId },
      replace: true,
    })
  },
})
