import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { readStoredTableDensity, storeTableDensity } from './table-classes.ts'

test('density remains usable when storage rejects writes and recovers when writes work', () => {
  const previousWindow = globalThis.window
  let stored = 'comfortable'
  let blocked = true
  const events = []
  globalThis.window = {
    localStorage: {
      getItem: () => stored,
      setItem: (_key, value) => {
        if (blocked) throw new Error('Storage denied')
        stored = value
      },
    },
    dispatchEvent: (event) => events.push(event.type),
  }
  try {
    storeTableDensity('compact')
    assert.equal(readStoredTableDensity(), 'compact')
    assert.equal(stored, 'comfortable')
    blocked = false
    storeTableDensity('comfortable')
    assert.equal(readStoredTableDensity(), 'comfortable')
    assert.equal(stored, 'comfortable')
    assert.deepEqual(events, ['dyco-density-change', 'dyco-density-change'])
  } finally {
    globalThis.window = previousWindow
  }
})
