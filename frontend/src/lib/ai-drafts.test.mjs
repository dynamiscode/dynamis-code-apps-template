import assert from 'node:assert/strict'
import { test } from 'node:test'
import { aiDraftStatus } from './ai-settings.ts'

test('AI settings can leave and refresh only after every editor settles', () => {
  assert.equal(aiDraftStatus('clean', 'clean', 'clean'), 'clean')
  for (let editor = 0; editor < 3; editor++) {
    const states = ['clean', 'clean', 'clean']
    states[editor] = 'dirty'
    assert.equal(aiDraftStatus(...states), 'dirty')
    states[(editor + 1) % 3] = 'saving'
    assert.equal(aiDraftStatus(...states), 'saving')
    states[editor] = 'clean'
    assert.equal(aiDraftStatus(...states), 'saving')
    states[(editor + 1) % 3] = 'dirty'
    assert.equal(aiDraftStatus(...states), 'dirty')
  }
})
