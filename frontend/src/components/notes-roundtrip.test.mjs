import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { canAttemptVisual, prefixNotesLines, sameMarkdownStructure, wrapNotesSelection } from './notes-source.ts'

// SDK-094 (absorbed SDK-087c): byte-exact roundtrip corpus. Safe strings are
// byte-identical to notes-source.test.mjs where borrowed; each must survive
// parse->structure comparison unchanged (sameMarkdownStructure(x, x)) and be
// visual-eligible. Unsafe strings must stay source-only.
const SAFE = [
  '# heading',
  '## heading',
  '###### heading',
  '**bold**',
  '*italic*',
  '__bold__',
  '_italic_',
  '~~strike~~',
  '- [x] task',
  '- [ ] task',
  '- one\n- two',
  '* one\n* two',
  '1. one\n2. two',
  '[link](https://example.com)',
  '[x](https://safe.test)',
  '| a | b |\n| - | - |\n| c | d |',
  '| a |\n| - |\n| b |',
  '```js\nalert(1)\n```',
  '> quote',
  '<u>hi</u>',
  '---',
  'plain paragraph',
]

const UNSAFE = [
  '[^note]: footnote\n\n[^note]',
  '<script>alert(1)</script>',
  '![image](data:text/html,x)',
  '[ref][id]\n\n[id]: https://example.com',
  '[x](javascript:alert(1))',
  '<u class="x">hi</u>',
]

test('roundtrip corpus: safe GFM is visual-eligible and structure-stable', () => {
  for (const value of SAFE) {
    assert.equal(canAttemptVisual(value), true, value)
    assert.equal(sameMarkdownStructure(value, value), true, value)
  }
})

test('roundtrip corpus: unsafe GFM stays source-only', () => {
  for (const value of UNSAFE) {
    assert.equal(canAttemptVisual(value), false, value)
  }
})

test('edit helpers: wrap and unwrap selections', () => {
  assert.deepEqual(wrapNotesSelection('hello world', 6, 11, '**', '**'), { value: 'hello **world**', start: 8, end: 13 })
  assert.deepEqual(wrapNotesSelection('**world**', 2, 7, '**', '**'), { value: 'world', start: 0, end: 5 })
  assert.deepEqual(wrapNotesSelection('**world**', 0, 9, '**', '**'), { value: 'world', start: 0, end: 5 })
  assert.deepEqual(wrapNotesSelection('ab', 1, 1, '*', '*'), { value: 'a**b', start: 2, end: 2 })
  assert.deepEqual(wrapNotesSelection('hi', 0, 2, '<u>', '</u>'), { value: '<u>hi</u>', start: 3, end: 5 })
})

test('edit helpers: block prefixes, renumbering, and mixed lines', () => {
  assert.deepEqual(prefixNotesLines('one\ntwo', 0, 7, 'bullet'), { value: '- one\n- two', start: 0, end: 11 })
  assert.deepEqual(prefixNotesLines('one\n2. two\n\nthree', 0, 18, 'numbered'), { value: '1. one\n2. two\n\n3. three', start: 0, end: 23 })
  assert.deepEqual(prefixNotesLines('one\ntwo', 0, 7, 'check'), { value: '- [ ] one\n- [ ] two', start: 0, end: 19 })
  // Mixed: checked line + plain line both become unchecked tasks.
  assert.deepEqual(prefixNotesLines('- [x] done\nplain', 0, 16, 'check'), { value: '- [ ] done\n- [ ] plain', start: 0, end: 22 })
  assert.deepEqual(prefixNotesLines('- one\ntwo', 0, 9, 'bullet'), { value: '- one\n- two', start: 0, end: 11 })
})

test('edit helpers: toggling a carrying block strips its prefix', () => {
  // Checked items strip the prefix; they are never reset to unchecked.
  assert.deepEqual(prefixNotesLines('- [x] done\n- [ ] todo', 0, 21, 'check'), { value: 'done\ntodo', start: 0, end: 9 })
  assert.deepEqual(prefixNotesLines('- [X] done', 0, 10, 'check'), { value: 'done', start: 0, end: 4 })
  assert.deepEqual(prefixNotesLines('- one\n- two', 0, 11, 'bullet'), { value: 'one\ntwo', start: 0, end: 7 })
  assert.deepEqual(prefixNotesLines('1. one\n2. two', 0, 13, 'numbered'), { value: 'one\ntwo', start: 0, end: 7 })
})

test('edit helpers: over-limit results are rejected, never truncated', () => {
  assert.equal(wrapNotesSelection('a'.repeat(4998), 0, 4998, '**', '**'), null)
  assert.equal(prefixNotesLines('a'.repeat(4999), 0, 4999, 'bullet'), null)
  assert.equal(prefixNotesLines('a'.repeat(4995), 0, 4995, 'check'), null)
  // Exactly at the limit is accepted.
  assert.deepEqual(wrapNotesSelection('a'.repeat(4996), 0, 4996, '**', '**'), { value: `**${'a'.repeat(4996)}**`, start: 2, end: 4998 })
})

test('roundtrip corpus: meaning not spelling, and meaning differences detected', () => {
  assert.equal(sameMarkdownStructure('**bold**', '__bold__'), true)
  assert.equal(sameMarkdownStructure('- one\n- two', '* one\n* two'), true)
  assert.equal(sameMarkdownStructure('[x](https://safe.test)', '[x](https://other.test)'), false)
  assert.equal(sameMarkdownStructure('~~deleted~~', 'deleted'), false)
  assert.equal(sameMarkdownStructure('- [x] done', '- [ ] done'), false)
  assert.equal(sameMarkdownStructure('| a |\n| - |\n| b |', '| a |\n| - |\n| c |'), false)
  assert.equal(sameMarkdownStructure('<script>alert(1)</script>', ''), false)
})
