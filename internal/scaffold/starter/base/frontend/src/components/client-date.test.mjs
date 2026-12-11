import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { formatClientFilterDate } from './client-date.ts'

test('filter dates retain their calendar day west of UTC', () => {
  const previous = process.env.TZ
  process.env.TZ = 'America/Los_Angeles'
  try {
    assert.equal(formatClientFilterDate('2020-01-01T00:00:00Z', 'en', '—'), 'Jan 1, 2020')
    assert.equal(formatClientFilterDate('2030-01-01', 'en', '—'), 'Jan 1, 2030')
  } finally {
    if (previous === undefined) delete process.env.TZ
    else process.env.TZ = previous
  }
})
