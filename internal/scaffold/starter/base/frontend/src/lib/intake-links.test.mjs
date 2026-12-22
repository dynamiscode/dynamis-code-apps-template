import assert from 'node:assert/strict'
import { test } from 'node:test'
import { intakeOfferingHref, intakeOfferingPrice } from './intake-links.ts'

test('fragment links keep the opaque token in the URL fragment', () => {
  const href = intakeOfferingHref('fragment', 'opaque-token', '7', '9')
  assert.equal(href, '/intake?entry=7&price=9#opaque-token')
  assert.equal(intakeOfferingHref('fragment', 'opaque-token', 'general'), '/intake?entry=general#opaque-token')
  assert.equal(intakeOfferingHref('fragment', 'opaque-token', ''), '/intake#opaque-token')
})

test('legacy path links keep the token in the path', () => {
  assert.equal(intakeOfferingHref('path', 'opaque-token', '7', '9'), '/intake/opaque-token?entry=7&price=9')
  assert.equal(intakeOfferingHref('path', 'opaque-token', 'general'), '/intake/opaque-token?entry=general')
})

test('configured fixed prices stay exact and manual or missing prices stay explicit', () => {
  assert.equal(intakeOfferingPrice('fixed', '125.00', 'USD'), '125.00 USD')
  assert.equal(intakeOfferingPrice('manual', null, 'USD'), 'Price on request')
  assert.equal(intakeOfferingPrice('fixed', null, 'USD'), 'Price unavailable')
})
