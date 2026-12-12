import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { canAttemptVisual, sameMarkdownStructure } from './notes-source.ts'

test('allows supported GFM to be checked and keeps unsafe features in source', () => {
  for (const value of ['# heading', '**bold**', '~~strike~~', '- [x] task', '[link](https://example.com)', '| a | b |\n| - | - |\n| c | d |', '```js\nalert(1)\n```']) {
    assert.equal(canAttemptVisual(value), true, value)
  }
  for (const value of ['[^note]: footnote\n\n[^note]', '<script>alert(1)</script>', '![image](data:text/html,x)', '[ref][id]\n\n[id]: https://example.com', '[x](javascript:alert(1))']) {
    assert.equal(canAttemptVisual(value), false, value)
  }
})

test('compares GFM meaning rather than source spelling', () => {
  assert.equal(sameMarkdownStructure('**bold**', '__bold__'), true)
  assert.equal(sameMarkdownStructure('- one\n- two', '* one\n* two'), true)
  assert.equal(sameMarkdownStructure('[x](https://safe.test)', '[x](https://other.test)'), false)
  assert.equal(sameMarkdownStructure('~~deleted~~', 'deleted'), false)
  assert.equal(sameMarkdownStructure('- [x] done', '- [ ] done'), false)
  assert.equal(sameMarkdownStructure('| a |\n| - |\n| b |', '| a |\n| - |\n| c |'), false)
  assert.equal(sameMarkdownStructure('<script>alert(1)</script>', ''), false)
})
