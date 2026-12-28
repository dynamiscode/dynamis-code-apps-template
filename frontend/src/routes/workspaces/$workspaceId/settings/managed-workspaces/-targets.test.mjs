import assert from 'node:assert/strict'
import test from 'node:test'
import { directTargets, managedTargets } from './-targets.ts'

test('inspection labels descendants and Apply offers only direct workspaces', () => {
  const child = { id: 1, name: 'North' }
  const other = { id: 2, name: 'South' }
  for (const workspaces of [[], [child], [child, other]]) {
    const overview = { workspaces, descendants: [{ id: 3, name: 'East' }] }
    assert.deepEqual(directTargets(overview), workspaces.map(({ id, name }) => ({ value: String(id), label: name, direct: true })))
    const view = managedTargets(overview, '3', false, 'Read only')
    assert.equal(view.currentTarget.label, 'East (Read only)')
    assert.equal(view.currentTarget.direct, false)
    const apply = managedTargets(overview, '3', true, 'Read only')
    assert.equal(apply.currentTarget, undefined)
    assert.deepEqual(apply.targets.map(target => target.label), workspaces.map(workspace => workspace.name))
    assert.equal(managedTargets(overview, undefined, false, 'Read only').currentTarget, undefined)
    assert.equal(managedTargets(overview, '1', false, 'Read only').currentTarget?.direct, workspaces.length ? true : undefined)
  }
})
