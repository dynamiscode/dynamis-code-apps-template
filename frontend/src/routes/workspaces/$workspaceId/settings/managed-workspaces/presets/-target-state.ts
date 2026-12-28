import type { UseQueryResult } from '@tanstack/react-query'
import type { ManagedWorkspacesView } from '../../../../../../server/managed-workspaces'

export function presetTargetState(query: UseQueryResult<ManagedWorkspacesView>) {
  if (query.fetchStatus !== 'idle' || query.isPending) return 'loading'
  if (query.isError) return 'error'
  return query.data.status === 'ok' ? query.data.overview : query.data.status
}
