// STORE-11 / UNBLOCK-R307 denylist policy for browser persistence.
// Default-deny: no key is approved for persistence today (see ADR 0023 in
// docs/decisions/0023-query-persistence-whitelist.md and the mirrored table
// in docs/contracts/private-ui-api.md). No persister exists in the tree and this guard
// is intentionally not wired into the router; a future persister must gate
// on isPersistAllowed before writing anything to storage.

export type PersistKey = string | readonly unknown[]

// Key roots that must never reach browser storage. Matching uses only the
// first segment of an array query key (or the string itself), lowercased,
// with any `__Host-` cookie prefix stripped, so every cookie/query spelling
// below resolves to one root.
export const DENIED_PERSIST_KEYS: readonly string[] = [
  // Session/CSRF/MFA/setup cookies (frontend/src/server/private-ui.ts).
  'session',
  'csrf',
  'setup-csrf',
  'mfa-challenge',
  'mfa-csrf',
  // OIDC flow cookies and the ownership-reauth cookie (same file).
  'oidc_flow',
  'oidc_browser',
  'oidc_state',
  'oidc_verifier',
  'oidc_nonce',
  'oidc_return',
  'ownership_reauth',
  // Invitation handoff cookies (same file).
  'invitation-handoff',
  'invitation-handoff-binding',
  'managed_invitation_handoff',
  'managed_invitation_binding',
  // Auth shell loader result: identity, workspaces, permissions, plus csrf
  // (frontend/src/server/shell.ts).
  'shell',
  // Query roots whose results embed the session-bound csrf secret
  // (docs/decisions/0023-query-persistence-whitelist.md).
  'workspace-clients',
  'workspace-members',
  'workspace-transactions',
  'workspace-engagements',
  'workspace-files',
  'workspace-catalog',
  'workspace-scheduling',
  'notifications',
  // Remaining query roots in frontend/src/server/*.ts; all results are
  // session/workspace-scoped and carry csrf or permission facts.
  'account',
  'account-security',
  'account-sessions',
  'workspace-audit-history',
  'client-detail',
  'client-fields',
  'new-client',
  'client-write-result',
  'email-verification-token-check',
  'engagement-board',
  'engagement-detail',
  'engagement-stages',
  'new-engagement',
  'workspace-due-actions',
  'expense-categories',
  'file-copy',
  'file-versions',
  'files-export',
  'intake-email-authority',
  'intake-settings',
  'public-intake-check',
  'invitation-continuation-check',
  'invitation-proof-check',
  'managed-invitation-continuation-check',
  'managed-invitation-proof-check',
  'managed-connections',
  'managed-features',
  'managed-grants',
  'managed-limits',
  'managed-workspaces',
  'management-presets',
  'oauth-authorize-check',
  'workspace-ownership',
  'password-reset-token-check',
  'workspace-payment-methods',
  'preset-invitation',
  'preset-apply',
  'workspace-provisioning',
  'recoverable-workspaces',
  'workspace-reminder-authority',
  'role-detail',
  'transaction-settings',
  'webhook-deliveries',
  'workspace-webhooks',
  'workspace-allowances',
  'workspace-currencies',
  'workspace-deletion',
  'workspace-email-settings',
  'workspace-export-settings',
  'workspace-general-settings',
  'workspace-home',
  'workspace-invitations',
  'workspace-member-tokens',
  'workspace-roles',
  'workspace-settings',
  'workspace-api-tokens',
  // Mutation state/variables: POST validators repeat csrf and variables may
  // carry submitted secrets or payloads (QUERY-32 stays closed).
  'mutation',
  'mutations',
]

// The only roots a future persister may write. Empty until a key is audited
// public under ADR 0023; unlisted keys deny by default in the meantime.
export const APPROVED_PERSIST_KEYS: readonly string[] = []

function persistKeyRoot(key: unknown): string | null {
  const root = Array.isArray(key) ? key[0] : key
  if (typeof root !== 'string' || root.trim() === '') return null
  return root.trim().toLowerCase().replace(/^__host-/, '')
}

function embedsCsrf(value: unknown, seen: Set<object> = new Set()): boolean {
  // Deny on any throw (throwing getter, proxy, ...) and on cycles: a
  // revisiting ancestor means the payload graph is cyclic, which no
  // approved payload should be. Ancestors only (deleted on unwind), so a
  // shared non-cyclic sub-object still scans cleanly.
  try {
    if (value === null || typeof value !== 'object') return false
    if (seen.has(value)) return true
    seen.add(value)
    try {
      if (Array.isArray(value)) return value.some((item) => embedsCsrf(item, seen))
      return Object.entries(value).some(
        ([field, nested]) => /csrf/i.test(field) || embedsCsrf(nested, seen),
      )
    } finally {
      seen.delete(value)
    }
  } catch {
    return true
  }
}

export function isPersistAllowed(key: unknown, payload?: unknown): boolean {
  if (embedsCsrf(payload)) return false
  const root = persistKeyRoot(key)
  if (root === null || DENIED_PERSIST_KEYS.includes(root)) return false
  return APPROVED_PERSIST_KEYS.includes(root)
}
