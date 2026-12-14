import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { pageRecoveryHref } from './table-helpers.ts'

test('out-of-range pages recover without losing search criteria', () => {
  assert.equal(
    pageRecoveryHref('/clients', '?q=smith&filter=a&filter=b&page=5&limit=10', 5, 21, 10),
    '/clients?q=smith&filter=a&filter=b&page=3&limit=10',
  )
  assert.equal(pageRecoveryHref('/files', '?q=missing&page=2', 2, 0, 30), '/files?q=missing')
  assert.equal(pageRecoveryHref('/members', '?role=admin&page=3', 3, 20, 0), '/members?role=admin')
  assert.equal(pageRecoveryHref('/clients', '?page=2', 2, 11, 10), undefined)
})
