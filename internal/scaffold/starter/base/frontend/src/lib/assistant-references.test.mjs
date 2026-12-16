import { expect, test } from 'bun:test'
import {
  appendAssistantReference,
  assistantReferencesFor,
  hasUnavailableReference,
  listReferenceQuery,
  makeAssistantListReference,
  makeAssistantRecordReference,
  removeAssistantReference,
  toAssistantReferenceInput,
  withAssistantReferences,
} from './assistant-references.ts'

test('references are separate per conversation and workspace draft map', () => {
  const record = makeAssistantRecordReference('client', 'c-1', 'Acme Ltd')
  const list = makeAssistantListReference('clients', 'q=acme&filter=email:contains:acme', 'Clients · search “acme”')
  let references = {}
  references = withAssistantReferences(references, 'conv-1', [record])
  references = withAssistantReferences(references, 'conv-2', [list])
  references = withAssistantReferences(references, null, [record])
  expect(assistantReferencesFor(references, 'conv-1').map((r) => r.key)).toEqual([record.key])
  expect(assistantReferencesFor(references, 'conv-2')[0].label).toContain('acme')
  expect(assistantReferencesFor(references, 'missing')).toEqual([])
  references = withAssistantReferences(references, 'conv-1', [])
  expect(assistantReferencesFor(references, 'conv-1')).toEqual([])
  expect(assistantReferencesFor(references, 'conv-2')).toHaveLength(1)
})

test('adding and removing keeps multiple references distinct and caps at eight', () => {
  const first = makeAssistantRecordReference('client', 'c-1', 'Acme')
  const second = makeAssistantRecordReference('client', 'c-2', 'Beta')
  let refs = appendAssistantReference([], first)
  refs = appendAssistantReference(refs, second)
  expect(refs).toHaveLength(2)
  expect(refs[0].key).not.toBe(refs[1].key)
  refs = removeAssistantReference(refs, first.key)
  expect(refs.map((r) => r.label)).toEqual(['Beta'])
  for (let i = 0; i < 10; i += 1) {
    refs = appendAssistantReference(refs, makeAssistantRecordReference('file', `f-${i}`, `File ${i}`))
  }
  expect(refs).toHaveLength(8)
})

test('wire input strips local labels and carries compact identifiers', () => {
  expect(toAssistantReferenceInput(makeAssistantRecordReference('engagement', 'e-1', 'Name'))).toEqual({
    kind: 'record', type: 'engagement', id: 'e-1',
  })
  expect(toAssistantReferenceInput(makeAssistantListReference('transactions', 'q=rent&direction=out', 'Transactions · search “rent”'))).toEqual({
    kind: 'list', type: 'transactions', query: 'q=rent&direction=out',
  })
})

test('list query builder keeps filter semantics and skips UI-only fields', () => {
  expect(listReferenceQuery(
    { q: 'acme', filter: ['email:contains:acme', 'archiveStatus:equals:all'], page: 3, limit: 25, filter_field: 'email', filter_action: 'add' },
    ['q', 'filter', 'page', 'limit'],
  )).toBe('q=acme&filter=email%3Acontains%3Aacme&filter=archiveStatus%3Aequals%3Aall&page=3&limit=25')
})

test('unavailable flag is derived only from resolved state', () => {
  const ref = { ...makeAssistantRecordReference('client', 'c-1', 'Acme'), available: false }
  expect(hasUnavailableReference([ref])).toBe(true)
  expect(hasUnavailableReference([{ ...ref, available: null }])).toBe(false)
})
