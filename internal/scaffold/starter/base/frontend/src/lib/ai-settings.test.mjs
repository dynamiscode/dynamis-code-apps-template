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

test('Auto preview composes access, role and individual Auto grants and lists affected users', async () => {
  const { autoAccessChanges, effectiveMemberAutoAccess } = await import('./ai-settings.ts')
  const roleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const memberGrants = new Set([7, 8])
  const autoRoleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const autoMemberGrants = new Set([7])
  assert.deepEqual(effectiveMemberAutoAccess({ role: 'member', userId: 7 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants), { effective: true, source: 'role_and_member' })
  assert.deepEqual(effectiveMemberAutoAccess({ role: 'member', userId: 8 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants), { effective: true, source: 'role' })
  assert.deepEqual(effectiveMemberAutoAccess({ role: 'admin', userId: 7 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants), { effective: true, source: 'member' })
  // Auto requires current AI access.
  assert.deepEqual(effectiveMemberAutoAccess({ role: 'viewer', userId: 9 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants), { effective: false, source: 'none' })
  const viewerAuto = [{ role: 'viewer', granted: true }]
  assert.deepEqual(effectiveMemberAutoAccess({ role: 'viewer', userId: 9 }, roleGrants, memberGrants, viewerAuto, new Set()), { effective: false, source: 'none' })
  const members = [
    { userId: 1, email: 'owner@example.com', displayName: 'Owner', role: 'owner', explicitGrant: false, effective: true, source: 'owner' },
    { userId: 7, email: 'm@example.com', displayName: 'M', role: 'member', explicitGrant: false, effective: true, source: 'role' },
    { userId: 9, email: 'v@example.com', displayName: 'V', role: 'viewer', explicitGrant: false, effective: false, source: 'none' },
  ]
  const before = { roleGrants, memberGrants, autoRoleGrants: [{ role: 'admin', granted: false }, { role: 'member', granted: false }, { role: 'viewer', granted: false }], autoMemberGrants: new Set() }
  const after = { roleGrants, memberGrants, autoRoleGrants: [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }], autoMemberGrants: new Set([1]) }
  const changes = autoAccessChanges(members, before, after)
  assert.deepEqual(changes.map((change) => [change.member.userId, change.direction, change.afterSource]), [[1, 'granted', 'member'], [7, 'granted', 'role']])
  assert.deepEqual(autoAccessChanges(members, after, before).map((change) => [change.member.userId, change.direction]), [[1, 'revoked'], [7, 'revoked']])
})

test('Auto fields participate in ambiguous save reconciliation', async () => {
  const { reconcileAISave } = await import('./ai-settings.ts')
  const draft = {
    provider: 'openai', model: 'gpt-approved', workspaceMonthlyBudgetCents: 5000, userMonthlyBudgetCents: 1000, apiKey: '',
    autoRoleGrants: [{ role: 'member', granted: true }], autoMemberGrants: [7],
  }
  const before = snapshot({ revision: 3, autoRoleGrants: [{ role: 'member', granted: false }], members: [] })
  const after = snapshot({
    revision: 4,
    autoRoleGrants: [{ role: 'member', granted: true }],
    members: [{ userId: 7, email: 'm@example.com', displayName: 'M', role: 'member', explicitGrant: false, effective: true, source: 'role', explicitAutoGrant: true, autoEffective: true, autoSource: 'role_and_member' }],
  })
  assert.equal(reconcileAISave(draft, before, after), 'saved')
  assert.equal(reconcileAISave(draft, before, { ...after, autoRoleGrants: [{ role: 'member', granted: false }] }), 'changed_elsewhere')
  assert.equal(reconcileAISave(draft, before, { ...after, members: [{ ...after.members[0], explicitAutoGrant: false }] }), 'changed_elsewhere')
})

test('Unrestricted preview requires both Auto and Unrestricted grants and lists affected users', async () => {
  const { effectiveMemberUnrestrictedAccess, unrestrictedAccessChanges } = await import('./ai-settings.ts')
  const roleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const memberGrants = new Set([7, 8])
  const autoRoleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const autoMemberGrants = new Set([7])
  const unrestrictedRoleGrants = [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }]
  const unrestrictedMemberGrants = new Set([7])
  assert.deepEqual(
    effectiveMemberUnrestrictedAccess({ role: 'member', userId: 7 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants, unrestrictedRoleGrants, unrestrictedMemberGrants),
    { effective: true, source: 'role_and_member' },
  )
  assert.deepEqual(
    effectiveMemberUnrestrictedAccess({ role: 'member', userId: 8 }, roleGrants, memberGrants, autoRoleGrants, autoMemberGrants, unrestrictedRoleGrants, unrestrictedMemberGrants),
    { effective: true, source: 'role' },
  )
  // Unrestricted requires Auto: without Auto it is never effective.
  const noAutoRole = [{ role: 'admin', granted: false }, { role: 'member', granted: false }, { role: 'viewer', granted: false }]
  assert.deepEqual(
    effectiveMemberUnrestrictedAccess({ role: 'member', userId: 7 }, roleGrants, memberGrants, noAutoRole, new Set(), unrestrictedRoleGrants, unrestrictedMemberGrants),
    { effective: false, source: 'none' },
  )
  // Individual Unrestricted grant requires live Auto too.
  assert.deepEqual(
    effectiveMemberUnrestrictedAccess({ role: 'member', userId: 7 }, roleGrants, memberGrants, noAutoRole, new Set(), [{ role: 'admin', granted: false }, { role: 'member', granted: false }, { role: 'viewer', granted: false }], unrestrictedMemberGrants),
    { effective: false, source: 'none' },
  )
  const members = [
    { userId: 1, email: 'owner@example.com', displayName: 'Owner', role: 'owner', explicitGrant: false, effective: true, source: 'owner' },
    { userId: 7, email: 'm@example.com', displayName: 'M', role: 'member', explicitGrant: false, effective: true, source: 'role' },
    { userId: 9, email: 'v@example.com', displayName: 'V', role: 'viewer', explicitGrant: false, effective: false, source: 'none' },
  ]
  const before = {
    roleGrants, memberGrants, autoRoleGrants: noAutoRole, autoMemberGrants: new Set(),
    unrestrictedRoleGrants: [{ role: 'admin', granted: false }, { role: 'member', granted: true }, { role: 'viewer', granted: false }],
    unrestrictedMemberGrants: new Set(),
  }
  const after = {
    roleGrants, memberGrants, autoRoleGrants, autoMemberGrants: new Set(),
    unrestrictedRoleGrants, unrestrictedMemberGrants: new Set(),
  }
  const changes = unrestrictedAccessChanges(members, before, after)
  assert.deepEqual(changes.map((change) => [change.member.userId, change.direction, change.afterSource]), [[7, 'granted', 'role']])
  assert.deepEqual(unrestrictedAccessChanges(members, after, before).map((change) => [change.member.userId, change.direction]), [[7, 'revoked']])
})

test('Unrestricted fields participate in ambiguous save reconciliation', async () => {
  const { reconcileAISave } = await import('./ai-settings.ts')
  const draft = {
    provider: 'openai', model: 'gpt-approved', workspaceMonthlyBudgetCents: 5000, userMonthlyBudgetCents: 1000, apiKey: '',
    unrestrictedRoleGrants: [{ role: 'member', granted: true }], unrestrictedMemberGrants: [7],
  }
  const before = snapshot({ revision: 3, unrestrictedRoleGrants: [{ role: 'member', granted: false }], members: [] })
  const after = snapshot({
    revision: 4,
    unrestrictedRoleGrants: [{ role: 'member', granted: true }],
    members: [{ userId: 7, email: 'm@example.com', displayName: 'M', role: 'member', explicitGrant: false, effective: true, source: 'role', explicitUnrestrictedGrant: true, unrestrictedEffective: true, unrestrictedSource: 'role_and_member' }],
  })
  assert.equal(reconcileAISave(draft, before, after), 'saved')
  assert.equal(reconcileAISave(draft, before, { ...after, unrestrictedRoleGrants: [{ role: 'member', granted: false }] }), 'changed_elsewhere')
  assert.equal(reconcileAISave(draft, before, { ...after, members: [{ ...after.members[0], explicitUnrestrictedGrant: false }] }), 'changed_elsewhere')
})
