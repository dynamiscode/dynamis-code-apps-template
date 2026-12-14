export function assigneeLabel(
  id: string,
  members: readonly { id: string; email: string }[],
  labels: { unassigned: string; assigneeUnavailable: string },
): string {
  if (id === '' || id === 'unassigned') return labels.unassigned
  return members.find((member) => member.id === id)?.email ?? labels.assigneeUnavailable
}
