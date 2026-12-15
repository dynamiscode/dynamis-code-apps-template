import { test } from 'node:test'
import assert from 'node:assert/strict'

import { applyWorkspaceTerms, workspaceTerms } from './workspace-terms.ts'

test('workspaceTerms uses localized defaults when empty', () => {
  assert.deepEqual(workspaceTerms('en', '', ''), { singular: 'Engagement', plural: 'Engagements' })
  assert.deepEqual(workspaceTerms('es', '', ''), { singular: 'Gestión', plural: 'Gestiones' })
})

test('workspaceTerms falls back legacy singular-only labels for plural', () => {
  assert.deepEqual(workspaceTerms('en', 'Matter', ''), { singular: 'Matter', plural: 'Matter' })
})

test('applyWorkspaceTerms replaces localized engagement nouns with custom labels', () => {
  const custom = applyWorkspaceTerms({ title: 'Engagements', create: 'Create engagement', empty: 'No engagements yet', stage: 'Engagement stages' }, 'en', 'Deal', 'Deals')
  assert.deepEqual(custom, { title: 'Deals', create: 'Create Deal', empty: 'No Deals yet', stage: 'Deal stages' })
  const spanish = applyWorkspaceTerms({ title: 'Aún no hay gestiones', create: 'Crear gestión' }, 'es', 'Acuerdo', 'Acuerdos')
  assert.deepEqual(spanish, { title: 'Aún no hay Acuerdos', create: 'Crear Acuerdo' })
})

test('applyWorkspaceTerms preserves labels without custom terms', () => {
  const labels = { create: 'Create engagement' }
  assert.equal(applyWorkspaceTerms(labels, 'en', '', ''), labels)
})
