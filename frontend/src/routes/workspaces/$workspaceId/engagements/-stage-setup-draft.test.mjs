import { expect, test } from 'bun:test'
import {
  DEFAULT_SETUP_FLOW,
  SETUP_FLOW_KEYS,
  parseSetupSnapshot,
  parseStoredStages,
  removeSetupFlowDraft,
  serializeSetupSnapshot,
  setupStorageKey,
} from './-stage-setup-draft.ts'

const makeState = () => ({
  activeFlow: DEFAULT_SETUP_FLOW,
  drafts: Object.fromEntries(SETUP_FLOW_KEYS.map((key) => [key, {
    stages: [{ id: `${key}-0`, name: `Stage ${key}`, kind: 'open' }],
    baseline: [{ id: `${key}-0`, name: `Stage ${key}`, kind: 'open' }],
  }])),
})

const baselineFor = (flow) => [{ id: `${flow}-base`, name: `Baseline ${flow}`, kind: 'open' }]

test('isolates drafts by workspace and actor and ignores unowned keys', () => {
  const key = setupStorageKey(7, 1)
  expect(key).not.toBe(setupStorageKey(7, 2))
  expect(key).not.toBe(setupStorageKey(8, 1))
  expect(key).not.toBe('dynamis:stage-setup:v1:7')
})

test('parses valid stored stages and rejects malformed data', () => {
  expect(parseStoredStages([{ id: 'a', name: 'A', kind: 'open' }])).toEqual([{ id: 'a', name: 'A', kind: 'open' }])
  expect(parseStoredStages(null)).toBeNull()
  expect(parseStoredStages([{ id: 'a', name: 'A', kind: 'open' }, { id: 'a', name: 'B', kind: 'won' }])).toBeNull()
  expect(parseStoredStages([{ id: 'a', name: 'A', kind: 'other' }])).toBeNull()
  expect(parseStoredStages([{ id: '', name: 'A', kind: 'open' }])).toBeNull()
})

test('round-trips active flow and per-flow drafts', () => {
  const initial = { activeFlow: DEFAULT_SETUP_FLOW, drafts: Object.fromEntries(SETUP_FLOW_KEYS.map((key) => [key, {
    stages: baselineFor(key),
    baseline: baselineFor(key),
  }])) }
  const drafts = {
    simple: { stages: [{ id: 'extra-4', name: 'Edited', kind: 'won' }], baseline: baselineFor('simple') },
    blank: { stages: [{ id: 'blank-0', name: '', kind: 'open' }], baseline: baselineFor('blank') },
  }
  const parsed = parseSetupSnapshot(serializeSetupSnapshot('blank', drafts), initial, baselineFor)
  expect(parsed.state.activeFlow).toBe('blank')
  expect(parsed.state.drafts.simple.stages).toEqual(drafts.simple.stages)
  expect(parsed.state.drafts.simple.baseline).toEqual(drafts.simple.baseline)
  expect(parsed.state.drafts.blank).toEqual(drafts.blank)
  expect(parsed.nextExtraStageId).toBe(5)
  expect(parsed.state.drafts.sales.stages).toEqual(baselineFor('sales'))
})

test('falls back for invalid storage and invalid flow entries', () => {
  const initial = makeState()
  expect(parseSetupSnapshot('not json', initial, baselineFor).state).toBe(initial)
  const parsed = parseSetupSnapshot(JSON.stringify({
    activeFlow: 'unknown',
    drafts: { simple: { stages: [{ id: '', name: 'Bad', kind: 'open' }] } },
  }), initial, baselineFor)
  expect(parsed.state.activeFlow).toBe(DEFAULT_SETUP_FLOW)
  expect(parsed.state.drafts.simple).toEqual(initial.drafts.simple)
})

test('removes only the saved flow from stored drafts', () => {
  const state = makeState()
  state.drafts.simple.stages = [{ id: 'extra-2', name: 'Saved', kind: 'won' }]
  state.drafts.sales.stages = [{ id: 'for-sales', name: 'Kept sales', kind: 'open' }]
  const next = removeSetupFlowDraft(serializeSetupSnapshot('simple', state.drafts), 'simple')
  const parsed = JSON.parse(next)
  expect(parsed.activeFlow).toBe('simple')
  expect(parsed.drafts.simple).toBeUndefined()
  expect(parsed.drafts.sales.stages).toEqual(state.drafts.sales.stages)
  expect(removeSetupFlowDraft(null, 'simple')).toBeNull()
})
