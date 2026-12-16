export interface AISettingsSnapshot {
  revision: number
  provider: string
  model: string
  apiKeySet: boolean
  workspaceMonthlyBudgetCents: number
  userMonthlyBudgetCents: number
  savedEnabled: boolean
  status: string
}

export interface AISaveDraft {
  provider: string
  model: string
  workspaceMonthlyBudgetCents: number
  userMonthlyBudgetCents: number
  apiKey: string
}

export type AIReconcileResult = 'saved' | 'not_saved' | 'changed_elsewhere'

// An ambiguous mutation response is reconciled by re-reading masked settings.
// Never claim success unless the re-read shows the requested state committed.
export function reconcileAISave(draft: AISaveDraft, before: AISettingsSnapshot, after: AISettingsSnapshot): AIReconcileResult {
  if (after.revision <= before.revision) return 'not_saved'
  const keyMatches = draft.apiKey === '' ? true : after.apiKeySet
  const matches =
    after.provider === draft.provider &&
    after.model === draft.model.trim() &&
    after.workspaceMonthlyBudgetCents === draft.workspaceMonthlyBudgetCents &&
    after.userMonthlyBudgetCents === draft.userMonthlyBudgetCents &&
    keyMatches
  return matches ? 'saved' : 'changed_elsewhere'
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
