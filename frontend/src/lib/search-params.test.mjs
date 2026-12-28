import { expect, test } from 'bun:test'
import { clearedListHref } from './search-params'

test('explicit list clears bypass defaults and preserve remaining display settings', () => {
  for (const path of ['/clients', '/files']) {
    expect(clearedListHref(path, new URLSearchParams())).toBe(path + '?all=1')
    const settings = new URLSearchParams('sort=name&limit=25')
    expect(clearedListHref(path, settings)).toBe(path + '?sort=name&limit=25')
  }
})
