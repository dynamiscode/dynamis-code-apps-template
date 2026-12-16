import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { effectiveMemberAccess, formatCentsAsUSD, parseUSDToCents, reconcileAIPreference, reconcileAISave, revokedMembers } from './ai-settings.ts'

function snapshot(overrides = {}) {
  return {
    revision: 1,
    provider: 'openai',
    model: 'gpt-approved',
    apiKeySet: false,
    workspaceMonthlyBudgetCents: 5000,
    userMonthlyBudgetCents: 1000,
    savedEnabled: false,
    status: 'ready',
    ...overrides,
  }
}

test('ambiguous save reconciles only from a matching masked re-read', () => {
  const draft = { provider: 'openai', model: 'gpt-approved', workspaceMonthlyBudgetCents: 5000, userMonthlyBudgetCents: 1000, apiKey: 'sk-new' }
  assert.equal(reconcileAISave(draft, snapshot(), snapshot({ revision: 2, apiKeySet: true })), 'saved')
  assert.equal(reconcileAISave(draft, snapshot(), snapshot({ revision: 1, apiKeySet: true })), 'not_saved')
  assert.equal(reconcileAISave(draft, snapshot(), snapshot({ revision: 2, apiKeySet: true, model: 'gpt-other' })), 'changed_elsewhere')
  assert.equal(reconcileAISave({ ...draft, apiKey: '' }, snapshot(), snapshot({ revision: 2, apiKeySet: false })), 'saved')
  assert.equal(reconcileAISave({ ...draft, apiKey: '' }, snapshot(), snapshot({ revision: 2, apiKeySet: true })), 'saved')
})

test('ambiguous preference change reconciles saved preference from re-read', () => {
  const before = snapshot({ savedEnabled: false, revision: 3 })
  assert.equal(reconcileAIPreference('enable', before, { ...before, revision: 4, savedEnabled: true }), 'saved')
  assert.equal(reconcileAIPreference('enable', before, { ...before, revision: 3, savedEnabled: true }), 'not_saved')
  assert.equal(reconcileAIPreference('disable', { ...before, savedEnabled: true }, { ...before, revision: 5, savedEnabled: false }), 'saved')
  assert.equal(reconcileAIPreference('disable', { ...before, savedEnabled: true }, { ...before, revision: 5, savedEnabled: true }), 'changed_elsewhere')
})

test('USD budget conversion is exact and rejects malformed input', () => {
  assert.equal(parseUSDToCents(''), 0)
  assert.equal(parseUSDToCents('50'), 5000)
  assert.equal(parseUSDToCents('10.25'), 1025)
  assert.equal(parseUSDToCents('0.05'), 5)
  assert.equal(parseUSDToCents('1.234'), null)
  assert.equal(parseUSDToCents('-1'), null)
  assert.equal(parseUSDToCents('abc'), null)
  assert.equal(formatCentsAsUSD(5000), '50')
  assert.equal(formatCentsAsUSD(1025), '10.25')
  assert.equal(formatCentsAsUSD(0), '')
})


test('effective access preview separates role and individual grants and lists revocations', () => {
  const roleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const memberGrants = new Set([7])
  assert.deepEqual(effectiveMemberAccess({ role: 'owner', userId: 1 }, roleGrants, memberGrants), { effective: true, source: 'owner' })
  assert.deepEqual(effectiveMemberAccess({ role: 'member', userId: 7 }, roleGrants, memberGrants), { effective: true, source: 'role_and_member' })
  assert.deepEqual(effectiveMemberAccess({ role: 'member', userId: 8 }, roleGrants, memberGrants), { effective: true, source: 'role' })
  assert.deepEqual(effectiveMemberAccess({ role: 'admin', userId: 7 }, roleGrants, memberGrants), { effective: true, source: 'member' })
  assert.deepEqual(effectiveMemberAccess({ role: 'viewer', userId: 9 }, roleGrants, memberGrants), { effective: false, source: 'none' })
  const members = [
    { userId: 1, email: 'owner@example.com', displayName: 'Owner', role: 'owner', explicitGrant: false, effective: true, source: 'owner' },
    { userId: 7, email: 'm@example.com', displayName: 'M', role: 'member', explicitGrant: true, effective: true, source: 'role_and_member' },
    { userId: 8, email: 'n@example.com', displayName: 'N', role: 'member', explicitGrant: false, effective: true, source: 'role' },
    { userId: 9, email: 'v@example.com', displayName: 'V', role: 'viewer', explicitGrant: false, effective: false, source: 'none' },
  ]
  const revoked = revokedMembers(members, [{ role: 'admin', granted: false }, { role: 'member', granted: false }, { role: 'viewer', granted: false }], new Set())
  assert.deepEqual(revoked.map((m) => m.userId), [7, 8])
})
