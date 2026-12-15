import { expect, test } from 'bun:test'
import { applyStageMove } from './stage-editor-model.ts'

const stage = (id, kind = 'open', archived = false) => ({ id, name: id, kind, archived })

test('moves a stage before a target within the same group', () => {
  const stages = [stage('a'), stage('b'), stage('c')]
  expect(applyStageMove(stages, { stageId: 'c', kind: 'open', beforeId: 'a', fromKind: 'open' }).map((item) => item.id))
    .toEqual(['c', 'a', 'b'])
  expect(stages.map((item) => item.id)).toEqual(['a', 'b', 'c'])
})

test('moves a stage to the end of a different group when beforeId is empty or unknown', () => {
  const stages = [stage('a', 'open'), stage('b', 'won'), stage('c', 'open')]
  const moved = applyStageMove(stages, { stageId: 'a', kind: 'won', beforeId: 'missing', fromKind: 'open' })
  expect(moved.map((item) => `${item.id}:${item.kind}`)).toEqual(['b:won', 'a:won', 'c:open'])
})

test('ignores archived stages when choosing the default end position', () => {
  const stages = [stage('a', 'open'), stage('b', 'won'), stage('archived', 'won', true)]
  const moved = applyStageMove(stages, { stageId: 'a', kind: 'won', beforeId: '', fromKind: 'open' })
  expect(moved.map((item) => item.id)).toEqual(['b', 'a', 'archived'])
})

test('returns the original array when the stage is missing', () => {
  const stages = [stage('a')]
  expect(applyStageMove(stages, { stageId: 'missing', kind: 'won', beforeId: '', fromKind: 'open' })).toBe(stages)
})
