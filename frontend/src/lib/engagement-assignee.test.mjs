import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { assigneeLabel } from './engagement-assignee.ts'

test('distinguishes an unassigned engagement from an unavailable assignee', () => {
  for (const labels of [
    { unassigned: 'Unassigned', assigneeUnavailable: 'Assignee unavailable' },
    { unassigned: 'Sin asignar', assigneeUnavailable: 'Asignado no disponible' },
  ]) {
    assert.equal(assigneeLabel('', [], labels), labels.unassigned)
    assert.equal(assigneeLabel('unassigned', [], labels), labels.unassigned)
    assert.equal(assigneeLabel('hidden-id', [], labels), labels.assigneeUnavailable)
    assert.equal(assigneeLabel('member-id', [{ id: 'member-id', email: 'member@example.test' }], labels), 'member@example.test')
  }
})
