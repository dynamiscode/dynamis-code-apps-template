import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { ColumnSelector, normalizeColumnPrefs, visibleColumnPrefs } from './ColumnSelector.tsx'

const options = [
  { key: 'displayName', label: 'Display name' },
  { key: 'email', label: 'Email' },
  { key: 'phone', label: 'Phone' },
  { key: 'notes', label: 'Notes' },
]

test('fixed columns stay first and visible; stale saved keys are ignored', () => {
  const prefs = { visible: { displayName: false, email: false, phone: true, stale: true }, order: ['stale', 'phone', 'email'] }
  assert.deepEqual(normalizeColumnPrefs(options, prefs).map((option) => option.key), ['phone', 'email', 'displayName', 'notes'])
  assert.deepEqual(visibleColumnPrefs(options, prefs, ['displayName']).map((option) => option.key), ['displayName', 'phone', 'notes'])
})

test('fixed columns keep their declared position in dynamic tables', () => {
  const reportOptions = [
    { key: 'effectiveOn', label: 'effectiveOn' },
    { key: 'dueOn', label: 'dueOn' },
    { key: 'sourceId', label: 'sourceId' },
    { key: 'createdAt', label: 'createdAt' },
  ]
  assert.deepEqual(
    visibleColumnPrefs(reportOptions, { visible: { sourceId: false }, order: [] }, ['sourceId']).map((option) => option.key),
    ['effectiveOn', 'dueOn', 'sourceId', 'createdAt'],
  )
})

test('column selector renders a standalone Columns button with an accessible collapsed state', () => {
  const html = renderToStaticMarkup(createElement(ColumnSelector, {
    options,
    visible: { displayName: true, email: true, phone: false, notes: false },
    order: [],
    fixedKeys: ['displayName'],
    locale: 'es',
    onChange: () => {},
  }))
  assert.match(html, /aria-expanded="false"/)
  assert.doesNotMatch(html, /aria-controls=/)
  assert.match(html, />Columnas</)
  assert.doesNotMatch(html, /Display name/)
})
