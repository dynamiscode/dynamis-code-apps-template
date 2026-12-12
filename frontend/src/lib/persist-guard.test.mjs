import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { APPROVED_PERSIST_KEYS, DENIED_PERSIST_KEYS, isPersistAllowed } from './persist-guard.ts'

// STORE-11 / UNBLOCK-R307: persistence is default-deny with no approved keys
// yet (ADR 0023), so every root must be rejected on key alone.

test('denied cookie, shell, query, token-check, and mutation roots are rejected', () => {
  for (const key of [
    'session',
    '__Host-session',
    '__Host-csrf',
    'csrf',
    '__Host-setup-csrf',
    '__Host-mfa-challenge',
    '__Host-mfa-csrf',
    'oidc_flow',
    'oidc_state',
    'oidc_verifier',
    'oidc_nonce',
    'ownership_reauth',
    '__Host-invitation-handoff',
    '__Host-managed_invitation_handoff',
    'shell',
    ['workspace-clients', { workspaceId: 1 }],
    ['workspace-members', { workspaceId: 1 }],
    ['workspace-transactions', { workspaceId: 1 }],
    ['workspace-engagements', { workspaceId: 1 }],
    ['workspace-files', { workspaceId: 1 }],
    ['workspace-catalog', { workspaceId: 1 }],
    ['workspace-scheduling', { workspaceId: 1 }],
    ['notifications', { page: 1 }],
    ['invitation-proof-check'],
    ['managed-invitation-proof-check'],
    ['public-intake-check'],
    ['password-reset-token-check'],
    ['email-verification-token-check'],
    'mutation',
    'mutations',
  ]) {
    assert.equal(isPersistAllowed(key), false, String(key))
    assert.equal(isPersistAllowed(key, { status: 'ok' }), false, String(key))
  }
})

test('a csrf-embedded payload is rejected even for a non-denied key', () => {
  assert.equal(isPersistAllowed('future-public-key', { csrf: 'secret' }), false)
  assert.equal(isPersistAllowed(['future-public-key'], { nested: [{ csrfToken: 'secret' }] }), false)
  assert.equal(isPersistAllowed(['future-public-key'], { context: { CSRF: 'secret' } }), false)
})

test('a cyclic payload is denied without stack overflow', () => {
  const cyclic = { status: 'ok' }
  cyclic.self = cyclic
  assert.equal(isPersistAllowed('future-public-key', cyclic), false)
  const cyclicArray = ['ok']
  cyclicArray.push(cyclicArray)
  assert.equal(isPersistAllowed('future-public-key', cyclicArray), false)
  const nestedCyclic = { child: { leaf: 1 } }
  nestedCyclic.child.parent = nestedCyclic
  assert.equal(isPersistAllowed('future-public-key', nestedCyclic), false)
})

test('a payload that throws while scanning is denied, not thrown', () => {
  const throwing = {}
  Object.defineProperty(throwing, 'boom', {
    enumerable: true,
    get() { throw new Error('boom') },
  })
  assert.equal(isPersistAllowed('future-public-key', throwing), false)
})

test('unknown and malformed keys are rejected (no approved keys yet)', () => {
  assert.deepEqual(APPROVED_PERSIST_KEYS, [])
  for (const key of ['unknown-key', ['never-audited'], '', [], [42], null, undefined, 42, {}]) {
    assert.equal(isPersistAllowed(key), false, String(key))
    assert.equal(isPersistAllowed(key, { status: 'ok' }), false, String(key))
  }
})

test('the exported denylist covers session, csrf, shell, and csrf-embedded query roots', () => {
  for (const root of ['session', 'csrf', 'shell', 'workspace-clients', 'workspace-members', 'notifications']) {
    assert.ok(DENIED_PERSIST_KEYS.includes(root), root)
  }
})
