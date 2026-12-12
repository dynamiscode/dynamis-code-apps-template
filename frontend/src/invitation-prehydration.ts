type InvitationDraft = {
  path: string
  email: string
  role: string
  roleIds: string[]
  replaceId: string
  lifetime: string
}

let captured: InvitationDraft | null = null

export function captureInvitationBeforeHydration() {
  const path = window.location.pathname
  if (!/^\/workspaces\/\d+\/settings\/invitations\/?$/.test(path)) return
  const form = document.querySelector<HTMLFormElement>('section[aria-labelledby="invitation-create-title"] form')
  if (!form) return
  const values = new FormData(form)
  const text = (name: string, fallback = '') => {
    const value = values.get(name)
    return typeof value === 'string' ? value : fallback
  }
  const email = text('email')
  const role = text('role', 'member')
  const roleIds = values.getAll('role_ids').filter((id): id is string => typeof id === 'string')
  const replaceId = text('replace_invitation_id')
  const lifetime = text('lifetime', '10080')
  if (email !== '' || role !== 'member' || roleIds.length > 0 || replaceId !== '' || lifetime !== '10080') {
    captured = { path, email, role, roleIds, replaceId, lifetime }
  }
}

export function readInvitationBeforeHydration() {
  return typeof window !== 'undefined' && captured?.path === window.location.pathname ? captured : null
}

export function clearInvitationBeforeHydration() {
  captured = null
}
