import { createFileRoute } from '@tanstack/react-router'
import { handleRoleDetailForm } from '../../../../../../server/role-detail-form'

export const Route = createFileRoute('/workspaces/$workspaceId/settings/roles/$roleId/form')({
  server: {
    handlers: {
      POST: ({ request, params }) => handleRoleDetailForm(request, Number(params.workspaceId), params.roleId),
    },
  },
})
