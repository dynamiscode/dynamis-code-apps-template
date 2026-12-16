import { expect, test } from 'bun:test'
import {
  assistantDraftFor,
  assistantDraftKey,
  safeConversationsReturnHref,
  withAssistantDraft,
} from './assistant-drafts.ts'

test('drafts stay independent per conversation and new conversation', () => {
  let drafts = {}
  drafts = withAssistantDraft(drafts, 'c1', 'draft one')
  drafts = withAssistantDraft(drafts, 'c2', 'draft two')
  drafts = withAssistantDraft(drafts, null, 'new draft')
  expect(assistantDraftFor(drafts, 'c1')).toBe('draft one')
  expect(assistantDraftFor(drafts, 'c2')).toBe('draft two')
  expect(assistantDraftFor(drafts, null)).toBe('new draft')
  expect(assistantDraftKey(undefined)).toBe('new')
  drafts = withAssistantDraft(drafts, 'c1', '')
  expect(assistantDraftFor(drafts, 'c1')).toBe('')
  expect(assistantDraftFor(drafts, 'c2')).toBe('draft two')
})

test('return href accepts only the same workspace conversations path', () => {
  const fallback = '/workspaces/4/conversations'
  expect(safeConversationsReturnHref(4, '/workspaces/4/conversations?q=plan&page=2')).toBe('/workspaces/4/conversations?q=plan&page=2')
  expect(safeConversationsReturnHref(4, '/workspaces/5/conversations')).toBe(fallback)
  expect(safeConversationsReturnHref(4, 'https://evil.example/workspaces/4/conversations')).toBe(fallback)
  expect(safeConversationsReturnHref(4, '/workspaces/4/conversations#frag')).toBe(fallback)
  expect(safeConversationsReturnHref(4, undefined)).toBe(fallback)
})
