import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { requiresPlainSource } from './notes-source.ts'

test('only plain single-line words enter the visual editor', () => {
  for (const value of ['', 'Hello', 'Hola mundo', 'Résumé 123']) assert.equal(requiresPlainSource(value), false, value)
  for (const value of [
    '  leading space', 'trailing space ', 'two  spaces', 'line one\nline two',
    '# heading', '**bold**', '~~strike~~', '- [x] task', '[link](https://example.com)',
    '| a | b |\n| - | - |\n| c | d |', '```js\nalert(1)\n```',
    '[^note]: footnote', '<script>alert(1)</script>', '![image](data:text/html,x)',
    '[reference][id]\n\n[id]: https://example.com', 'escaped \\* marker',
  ]) assert.equal(requiresPlainSource(value), true, value)
})
