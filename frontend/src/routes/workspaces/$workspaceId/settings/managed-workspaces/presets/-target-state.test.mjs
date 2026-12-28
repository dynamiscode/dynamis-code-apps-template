import assert from 'node:assert/strict'
import test from 'node:test'
import { presetTargetState } from './-target-state.ts'

test('only a successful idle overview exposes preset targets', () => {
  const overview = { workspaces: [{ id: 1, name: 'North' }] }
  const cached = { fetchStatus: 'idle', data: { status: 'ok', overview } }
  assert.equal(presetTargetState({ fetchStatus: 'idle', isPending: true }), 'loading')
  assert.equal(presetTargetState({ ...cached, isError: true }), 'error')
  assert.equal(presetTargetState({ ...cached, isError: true, fetchStatus: 'fetching' }), 'loading')
  assert.equal(presetTargetState({ ...cached, fetchStatus: 'fetching' }), 'loading')
  for (const status of ['denied', 'signed-out']) {
    assert.equal(presetTargetState({ fetchStatus: 'idle', data: { status } }), status)
  }
  assert.equal(presetTargetState(cached), overview)
})
