import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { EngagementNotesDisplay } from './engagement-notes.tsx'
import { prefixNotesLines, wrapNotesSelection } from './notes-source.ts'

test('notes display renders only paired bare underline markers as HTML', () => {
  const notes = 'An <u>**important** note</u>, `<u>example</u>`, <u title="literal">other</u>, <b>literal</b>, and <u>unclosed.'
  const html = renderToStaticMarkup(createElement(EngagementNotesDisplay, { notes }))
  assert.match(html, /<u><strong>important<\/strong> note<\/u>/)
  assert.match(html, /<code>&lt;u&gt;example&lt;\/u&gt;<\/code>/)
  assert.match(html, /&lt;u title=&quot;literal&quot;&gt;other&lt;\/u&gt;/)
  assert.match(html, /&lt;b&gt;literal&lt;\/b&gt;, and &lt;u&gt;unclosed/)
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

