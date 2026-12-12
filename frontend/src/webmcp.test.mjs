import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { prepareWebMCP } from './webmcp.ts'
import { confirmedAction } from './confirmed-action.ts'

test('WebMCP focuses only the matching visible control without submitting', async (t) => {
  const original = globalThis.document
  const originalStyle = globalThis.getComputedStyle
  t.after(() => {
    if (original === undefined) delete globalThis.document; else globalThis.document = original
    if (originalStyle === undefined) delete globalThis.getComputedStyle; else globalThis.getComputedStyle = originalStyle
  })
  globalThis.getComputedStyle = () => ({ visibility: 'visible', opacity: '1' })
  const id = '0123456789abcdef0123456789abcdef'
  let focused = 0
  let submitted = 0
  const control = {
    dataset: { webmcpTool: 'session-revoke-v1', webmcpId: id },
    getClientRects: () => [1],
    closest: () => null,
    matches: (selector) => selector === 'button, a, input',
    getAttribute: () => null,
    hasAttribute: () => false,
    focus: () => { focused++; doc.activeElement = control },
    click: () => { submitted++ },
  }
  const doc = { querySelectorAll: () => [control], activeElement: null }
  globalThis.document = doc
  const tool = { id: 'sessionId', schema: {} }
  assert.equal((await prepareWebMCP('session-revoke-v1', tool, { sessionId: id, secret: 'never' })).status, 'invalid-input')
  assert.equal((await prepareWebMCP('session-revoke-v1', tool, { sessionId: 'invalid' })).status, 'invalid-input')
  assert.equal((await prepareWebMCP('session-revoke-v1', tool, { sessionId: 'ffffffffffffffffffffffffffffffff' })).status, 'resource-not-found')
  assert.equal((await prepareWebMCP('session-revoke-v1', tool, { sessionId: id })).status, 'ready-for-user-submission')
  assert.equal(focused, 1)
  assert.equal(submitted, 0)
  control.getClientRects = () => []
  assert.equal((await prepareWebMCP('session-revoke-v1', tool, { sessionId: id })).status, 'resource-not-found')
})

test('confirmation guard never performs the mutation until confirmed', async () => {
  let mutations = 0
  const revoke = async () => { mutations++ }
  await confirmedAction(false, revoke)
  assert.equal(mutations, 0)
  await confirmedAction(true, revoke)
  assert.equal(mutations, 1)
})
