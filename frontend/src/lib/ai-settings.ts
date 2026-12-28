export const AI_REASONING_LEVELS = ['low', 'medium', 'high'] as const
export type AIReasoningLevel = (typeof AI_REASONING_LEVELS)[number]

export type AIDraftStatus = 'clean' | 'dirty' | 'saving'

export function aiDraftStatus(configuration: AIDraftStatus, skills: AIDraftStatus, exceptions: AIDraftStatus): AIDraftStatus {
  const editors = [configuration, skills, exceptions]
  if (editors.includes('saving')) return 'saving'
  return editors.includes('dirty') ? 'dirty' : 'clean'
}

export interface AIModelChoice {
  model: string
  reasoningLevels: AIReasoningLevel[]
  maxInputTokens: number
  inputPriceMicrosPerMillion: number
  outputPriceMicrosPerMillion: number
}

export interface AIBudgetUsage {
  currency: string
  periodStart: string
  resetsAt: string
  capCents: number
  actualCents: number
  estimatedCents: number
  reservedCents: number
  unknownCents: number
  overageCents: number
  committedCents: number
  remainingCents: number
  blocked: boolean
  blockReason?: string
  unresolvedOverage?: boolean
}

export type AIBudgetState = 'ok' | 'cap_exceeded' | 'unknown_held' | 'overage_unresolved' | 'blocked'

export interface AIBudgetLineItem {
  key: 'actual' | 'estimated' | 'reserved' | 'unknown' | 'overage'
  cents: number
}

export interface AIRoleGrant {
  role: 'admin' | 'member' | 'viewer'
  granted: boolean
}

export interface AIMemberAccess {
  userId: number
  email: string
  displayName: string
  role: string
  explicitGrant: boolean
  effective: boolean
  source: string
  explicitAutoGrant?: boolean
  autoEffective?: boolean
  autoSource?: string
  explicitUnrestrictedGrant?: boolean
  unrestrictedEffective?: boolean
  unrestrictedSource?: string
}

export interface AISettingsSnapshot {
  revision: number
  provider: string
  model: string
  apiKeySet: boolean
  workspaceMonthlyBudgetCents: number
  userMonthlyBudgetCents: number
  userRequestsPerMinute?: number
  workspaceRequestsPerMinute?: number
  maxOutputTokens?: number
  savedEnabled: boolean
  status: string
  models?: AIModelChoice[]
  roleGrants?: AIRoleGrant[]
  autoRoleGrants?: AIRoleGrant[]
  unrestrictedRoleGrants?: AIRoleGrant[]
  members?: AIMemberAccess[]
}

export interface AISaveDraft {
  provider: string
  model: string
  workspaceMonthlyBudgetCents: number
  userMonthlyBudgetCents: number
  userRequestsPerMinute?: number
  workspaceRequestsPerMinute?: number
  maxOutputTokens?: number
  apiKey: string
  models?: AIModelChoice[]
  roleGrants?: AIRoleGrant[]
  memberGrants?: number[]
  autoRoleGrants?: AIRoleGrant[]
  autoMemberGrants?: number[]
  unrestrictedRoleGrants?: AIRoleGrant[]
  unrestrictedMemberGrants?: number[]
}

export type AIReconcileResult = 'saved' | 'not_saved' | 'changed_elsewhere'

// An ambiguous mutation response is reconciled by re-reading masked settings.
// Never claim success unless the re-read shows the requested state committed.
export function reconcileAISave(draft: AISaveDraft, before: AISettingsSnapshot, after: AISettingsSnapshot): AIReconcileResult {
  if (after.revision <= before.revision) return 'not_saved'
  const keyMatches = draft.apiKey === '' ? true : after.apiKeySet
  const modelsMatch = draft.models === undefined || after.models === undefined
    ? true
    : JSON.stringify(draft.models) === JSON.stringify(after.models)
  const roleGrantsMatch = draft.roleGrants === undefined || after.roleGrants === undefined
    ? true
    : JSON.stringify(draft.roleGrants) === JSON.stringify(after.roleGrants)
  const memberGrantsMatch = draft.memberGrants === undefined || after.members === undefined
    ? true
    : JSON.stringify([...draft.memberGrants].sort((a, b) => a - b)) ===
      JSON.stringify(after.members.filter((member) => member.explicitGrant).map((member) => member.userId).sort((a, b) => a - b))
  const autoRoleGrantsMatch = draft.autoRoleGrants === undefined || after.autoRoleGrants === undefined
    ? true
    : JSON.stringify(draft.autoRoleGrants) === JSON.stringify(after.autoRoleGrants)
  const autoMemberGrantsMatch = draft.autoMemberGrants === undefined || after.members === undefined
    ? true
    : JSON.stringify([...draft.autoMemberGrants].sort((a, b) => a - b)) ===
      JSON.stringify(after.members.filter((member) => member.explicitAutoGrant).map((member) => member.userId).sort((a, b) => a - b))
  const unrestrictedRoleGrantsMatch = draft.unrestrictedRoleGrants === undefined || after.unrestrictedRoleGrants === undefined
    ? true
    : JSON.stringify(draft.unrestrictedRoleGrants) === JSON.stringify(after.unrestrictedRoleGrants)
  const unrestrictedMemberGrantsMatch = draft.unrestrictedMemberGrants === undefined || after.members === undefined
    ? true
    : JSON.stringify([...draft.unrestrictedMemberGrants].sort((a, b) => a - b)) ===
      JSON.stringify(after.members.filter((member) => member.explicitUnrestrictedGrant).map((member) => member.userId).sort((a, b) => a - b))
  const matches =
    after.provider === draft.provider &&
    after.model === draft.model.trim() &&
    after.workspaceMonthlyBudgetCents === draft.workspaceMonthlyBudgetCents &&
    after.userMonthlyBudgetCents === draft.userMonthlyBudgetCents &&
    (draft.userRequestsPerMinute === undefined || after.userRequestsPerMinute === draft.userRequestsPerMinute) &&
    (draft.workspaceRequestsPerMinute === undefined || after.workspaceRequestsPerMinute === draft.workspaceRequestsPerMinute) &&
    (draft.maxOutputTokens === undefined || after.maxOutputTokens === draft.maxOutputTokens) &&
    keyMatches && modelsMatch && roleGrantsMatch && memberGrantsMatch &&
    autoRoleGrantsMatch && autoMemberGrantsMatch &&
    unrestrictedRoleGrantsMatch && unrestrictedMemberGrantsMatch
  return matches ? 'saved' : 'changed_elsewhere'
}

// Mirrors the Go workspace AI policy: owners always have access; otherwise an
// individual member grant and/or a role grant grants access and the source
// names both when both apply. Used for the owner's pre-save effective preview.
export function effectiveMemberAccess(
  member: { role: string; userId?: number },
  roleGrants: ReadonlyArray<AIRoleGrant>,
  memberGrants: ReadonlySet<number>,
): { effective: boolean; source: 'owner' | 'role' | 'member' | 'role_and_member' | 'none' } {
  if (member.role === 'owner') return { effective: true, source: 'owner' }
  const roleGranted = Boolean(roleGrants.find((grant) => grant.role === member.role)?.granted)
  const memberGranted = member.userId !== undefined && memberGrants.has(member.userId)
  if (roleGranted && memberGranted) return { effective: true, source: 'role_and_member' }
  if (roleGranted) return { effective: true, source: 'role' }
  if (memberGranted) return { effective: true, source: 'member' }
  return { effective: false, source: 'none' }
}

export function revokedMembers(
  members: ReadonlyArray<AIMemberAccess>,
  roleGrants: ReadonlyArray<AIRoleGrant>,
  memberGrants: ReadonlySet<number>,
): AIMemberAccess[] {
  return members.filter((member) =>
    member.effective && member.role !== 'owner' && !effectiveMemberAccess(member, roleGrants, memberGrants).effective)
}

export type AutoSource = 'role' | 'member' | 'role_and_member' | 'none'

// Mirrors the Go Auto grant rule: Auto requires current AI access plus a role
// or individual Auto grant. Used for owner review before saving.
export function effectiveMemberAutoAccess(
  member: { role: string; userId?: number },
  roleGrants: ReadonlyArray<AIRoleGrant>,
  memberGrants: ReadonlySet<number>,
  autoRoleGrants: ReadonlyArray<AIRoleGrant>,
  autoMemberGrants: ReadonlySet<number>,
): { effective: boolean; source: AutoSource } {
  const access = effectiveMemberAccess(member, roleGrants, memberGrants)
  const roleAuto = Boolean(autoRoleGrants.find((grant) => grant.role === member.role)?.granted)
  const memberAuto = member.userId !== undefined && autoMemberGrants.has(member.userId)
  if (!access.effective || (!roleAuto && !memberAuto)) return { effective: false, source: 'none' }
  if (roleAuto && memberAuto) return { effective: true, source: 'role_and_member' }
  if (roleAuto) return { effective: true, source: 'role' }
  return { effective: true, source: 'member' }
}

export function effectiveMemberUnrestrictedAccess(
  member: { role: string; userId?: number },
  roleGrants: ReadonlyArray<AIRoleGrant>,
  memberGrants: ReadonlySet<number>,
  autoRoleGrants: ReadonlyArray<AIRoleGrant>,
  autoMemberGrants: ReadonlySet<number>,
  unrestrictedRoleGrants: ReadonlyArray<AIRoleGrant>,
  unrestrictedMemberGrants: ReadonlySet<number>,
): { effective: boolean; source: AutoSource } {
  const auto = effectiveMemberAutoAccess(member, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants)
  if (!auto.effective) return { effective: false, source: 'none' }
  const roleGranted = Boolean(unrestrictedRoleGrants.find((grant) => grant.role === member.role)?.granted)
  const memberGranted = member.userId !== undefined && unrestrictedMemberGrants.has(member.userId)
  if (roleGranted && memberGranted) return { effective: true, source: 'role_and_member' }
  if (roleGranted) return { effective: true, source: 'role' }
  if (memberGranted) return { effective: true, source: 'member' }
  return { effective: false, source: 'none' }
}

export interface AIMemberAutoChange {
  member: AIMemberAccess
  direction: 'granted' | 'revoked'
  before: boolean
  after: boolean
  beforeSource: AutoSource
  afterSource: AutoSource
}

export function autoAccessChanges(
  members: ReadonlyArray<AIMemberAccess>,
  before: { roleGrants: ReadonlyArray<AIRoleGrant>; memberGrants: ReadonlySet<number>; autoRoleGrants: ReadonlyArray<AIRoleGrant>; autoMemberGrants: ReadonlySet<number> },
  after: { roleGrants: ReadonlyArray<AIRoleGrant>; memberGrants: ReadonlySet<number>; autoRoleGrants: ReadonlyArray<AIRoleGrant>; autoMemberGrants: ReadonlySet<number> },
): AIMemberAutoChange[] {
  const changes: AIMemberAutoChange[] = []
  for (const member of members) {
    const previous = effectiveMemberAutoAccess(member, before.roleGrants, before.memberGrants, before.autoRoleGrants, before.autoMemberGrants)
    const next = effectiveMemberAutoAccess(member, after.roleGrants, after.memberGrants, after.autoRoleGrants, after.autoMemberGrants)
    if (previous.effective === next.effective) continue
    changes.push({
      member,
      direction: next.effective ? 'granted' : 'revoked',
      before: previous.effective,
      after: next.effective,
      beforeSource: previous.source,
      afterSource: next.source,
    })
  }
  return changes
}

export interface AIMemberUnrestrictedChange {
  member: AIMemberAccess
  direction: 'granted' | 'revoked'
  before: boolean
  after: boolean
  beforeSource: AutoSource
  afterSource: AutoSource
}

export function unrestrictedAccessChanges(
  members: ReadonlyArray<AIMemberAccess>,
  before: {
    roleGrants: ReadonlyArray<AIRoleGrant>
    memberGrants: ReadonlySet<number>
    autoRoleGrants: ReadonlyArray<AIRoleGrant>
    autoMemberGrants: ReadonlySet<number>
    unrestrictedRoleGrants: ReadonlyArray<AIRoleGrant>
    unrestrictedMemberGrants: ReadonlySet<number>
  },
  after: {
    roleGrants: ReadonlyArray<AIRoleGrant>
    memberGrants: ReadonlySet<number>
    autoRoleGrants: ReadonlyArray<AIRoleGrant>
    autoMemberGrants: ReadonlySet<number>
    unrestrictedRoleGrants: ReadonlyArray<AIRoleGrant>
    unrestrictedMemberGrants: ReadonlySet<number>
  },
): AIMemberUnrestrictedChange[] {
  const changes: AIMemberUnrestrictedChange[] = []
  for (const member of members) {
    const previous = effectiveMemberUnrestrictedAccess(
      member,
      before.roleGrants, before.memberGrants, before.autoRoleGrants, before.autoMemberGrants,
      before.unrestrictedRoleGrants, before.unrestrictedMemberGrants,
    )
    const next = effectiveMemberUnrestrictedAccess(
      member,
      after.roleGrants, after.memberGrants, after.autoRoleGrants, after.autoMemberGrants,
      after.unrestrictedRoleGrants, after.unrestrictedMemberGrants,
    )
    if (previous.effective === next.effective) continue
    changes.push({
      member,
      direction: next.effective ? 'granted' : 'revoked',
      before: previous.effective,
      after: next.effective,
      beforeSource: previous.source,
      afterSource: next.source,
    })
  }
  return changes
}

export function reconcileAIPreference(
  action: 'enable' | 'disable',
  before: AISettingsSnapshot,
  after: AISettingsSnapshot,
): AIReconcileResult {
  if (after.revision <= before.revision) return 'not_saved'
  if (action === 'enable') return after.savedEnabled ? 'saved' : 'changed_elsewhere'
  return after.savedEnabled ? 'changed_elsewhere' : 'saved'
}

export function parseUSDToCents(value: string): number | null {
  const trimmed = value.trim()
  if (trimmed === '') return 0
  if (!/^\d+(\.\d{1,2})?$/.test(trimmed)) return null
  const [whole, fraction = ''] = trimmed.split('.')
  const cents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  return Number.isSafeInteger(cents) ? cents : null
}

export function formatCentsAsUSD(cents: number): string {
  if (!Number.isFinite(cents) || cents <= 0) return ''
  const whole = Math.floor(cents / 100)
  const fraction = cents % 100
  return fraction === 0 ? String(whole) : `${whole}.${String(fraction).padStart(2, '0')}`
}

export function formatCentsUSD(cents: number): string {
  if (!Number.isFinite(cents)) return '$0.00'
  const absolute = Math.abs(Math.trunc(cents))
  const sign = cents < 0 ? '-' : ''
  const whole = Math.floor(absolute / 100)
  const fraction = absolute % 100
  return `${sign}$${whole}.${String(fraction).padStart(2, '0')}`
}

export function formatUSDPerMillionFromMicros(micros: number): string {
  if (!Number.isFinite(micros) || micros <= 0) return ''
  const whole = Math.floor(micros / 1_000_000)
  const fraction = Math.trunc(micros % 1_000_000)
  if (fraction === 0) return String(whole)
  return `${whole}.${String(fraction).padStart(6, '0').replace(/0+$/, '')}`
}

export function parseUSDPerMillionToMicros(value: string): number | null {
  const trimmed = value.trim()
  if (trimmed === '') return 0
  if (!/^\d+(\.\d{1,6})?$/.test(trimmed)) return null
  const [whole, fraction = ''] = trimmed.split('.')
  const micros = Number(whole) * 1_000_000 + Number(fraction.padEnd(6, '0'))
  return Number.isSafeInteger(micros) ? micros : null
}

export function parseLimitInteger(value: string, minimum: number, maximum: number): number | null {
  const trimmed = value.trim()
  if (trimmed === '') return minimum
  if (!/^\d+$/.test(trimmed)) return null
  const parsed = Number(trimmed)
  if (!Number.isSafeInteger(parsed) || parsed < minimum || parsed > maximum) return null
  return parsed
}

export function formatUTCReset(iso: string): string {
  const match = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/.exec(iso)
  if (!match) return iso
  return `${match[1]} ${match[2]} UTC`
}

export function budgetState(usage: AIBudgetUsage | null | undefined): AIBudgetState {
  if (!usage) return 'ok'
  if (usage.unresolvedOverage || usage.blockReason === 'overage_unresolved') return 'overage_unresolved'
  if (usage.blockReason === 'unknown_charges_held') return 'unknown_held'
  if (usage.blocked) return 'cap_exceeded'
  return 'ok'
}

export function budgetUsageItems(usage: AIBudgetUsage | null | undefined): AIBudgetLineItem[] {
  if (!usage) return []
  const items: AIBudgetLineItem[] = [
    { key: 'actual', cents: usage.actualCents },
    { key: 'estimated', cents: usage.estimatedCents },
  ]
  for (const [key, cents] of [['reserved', usage.reservedCents], ['unknown', usage.unknownCents], ['overage', usage.overageCents]] as const) {
    if (cents > 0) items.push({ key, cents })
  }
  return items
}
