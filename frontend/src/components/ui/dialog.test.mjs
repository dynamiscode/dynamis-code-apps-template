import { expect, test } from 'bun:test'
import { dialogVariants } from './dialog'

test('task panels occupy the viewport on mobile without inheriting bottom sheet constraints', () => {
  const panel = dialogVariants({ surface: 'panel', size: 'form' }).split(' ')
  for (const token of ['ml-auto', 'h-dvh', 'max-sm:max-w-full', 'max-w-2xl', 'overflow-y-auto']) {
    expect(panel).toContain(token)
  }
  expect(panel).not.toContain('max-sm:top-auto')
  expect(panel).not.toContain('m-auto')
})

test('short decisions retain default dialog layout', () => {
  const dialog = dialogVariants().split(' ')
  expect(dialog).toContain('m-auto')
  expect(dialog).toContain('h-fit')
  expect(dialog).not.toContain('ml-auto')
})
