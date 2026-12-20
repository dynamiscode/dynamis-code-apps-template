import { z } from 'zod'

export const obligationsSearch = {
  obligationsCutoff: z.string().optional().catch(undefined),
}

type ObligationsContext = { obligationsCutoff?: string }
export function ObligationsReturn({ workspaceId, search, locale }: { workspaceId: string; search: ObligationsContext; locale: string }) {
  if (!search.obligationsCutoff) return null
  const query = new URLSearchParams({ cutoff: search.obligationsCutoff })
  return <p><a href={`/workspaces/${encodeURIComponent(workspaceId)}/finance/obligations?${query}`}>{locale === 'es' ? 'Volver a obligaciones' : 'Back to obligations'}</a></p>
}
