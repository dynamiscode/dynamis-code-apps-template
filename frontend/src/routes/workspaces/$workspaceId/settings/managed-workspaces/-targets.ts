import type { ManagedWorkspacesOverview } from '../../../../../server/private-ui-types'

export function managedTargets(overview: ManagedWorkspacesOverview | undefined, targetId: string | undefined, applying: boolean, readOnly: string) {
  const targets = (overview?.workspaces ?? []).map(({ id, name }) => ({ value: String(id), label: name, direct: true }))
  if (!applying) {
    for (const { id, name } of overview?.descendants ?? []) {
      targets.push({ value: String(id), label: `${name} (${readOnly})`, direct: false })
    }
  }
  return { targets, currentTarget: targets.find(target => target.value === targetId) }
}
