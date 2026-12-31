import { TableRouteError } from '../../../lib/route-boundaries'
import { Outlet, createFileRoute, notFound } from '@tanstack/react-router'
import { throwSignedOut } from '../../../lib/auth-redirects'
import { z } from 'zod'

// Absent-key semantics (decision): manual validator returned {} — not
// { workspaceId: undefined } — when missing/invalid, so strip the key after
// parsing instead of prefaulting to a present-undefined key (the pattern the
// leaf routes use). z.custom<number> keeps NaN/Infinity -> 'NaN'/'Infinity'
// via String(), as manual did (z.number() rejects both).
const workspaceSearchSchema = z
  .object({
    workspaceId: z
      .union([z.string().min(1), z.custom<number>((value) => typeof value === 'number').transform((value) => String(value))])
      .optional()
      .catch(undefined),
    assistantConversation: z.string().min(1).optional().catch(undefined),
    assistantReturn: z.string().min(1).max(2048).optional().catch(undefined),
  })
  .transform(({ workspaceId, assistantConversation, assistantReturn }): {
    workspaceId?: string
    assistantConversation?: string
    assistantReturn?: string
  } => ({
    ...(workspaceId === undefined ? {} : { workspaceId }),
    ...(assistantConversation === undefined ? {} : { assistantConversation }),
    ...(assistantReturn === undefined ? {} : { assistantReturn }),
  }))

export const Route = createFileRoute('/workspaces/$workspaceId')({
  params: {
    // Validate only: workspaceId stays string-typed for all 58 child routes
    // (server handlers take string); invalid id rejects match -> root notFound.
    // Digits only, canonicalized: raw strings like `1e3` or `007` would fail
    // Go int parsing downstream instead of 404ing here.
    parse: (raw) => {
      if (!/^\d+$/.test(raw.workspaceId)) return false
      const n = Number(raw.workspaceId)
      return Number.isInteger(n) && n > 0 ? { workspaceId: String(n) } : false
    },
    stringify: (params) => ({ workspaceId: params.workspaceId }),
  },
  validateSearch: workspaceSearchSchema,
  beforeLoad: ({ context, location, params }) => {
    if (!context.shell) {
      throwSignedOut({ returnTo: `${location.pathname}${location.searchStr}` })
    }
    if (!context.shell.workspaces.some((workspace) => String(workspace.id) === params.workspaceId)) {
      throw notFound()
    }
  },
  errorComponent: TableRouteError,
  component: WorkspaceLayout,
})

function WorkspaceLayout() {
  return <Outlet />
}
