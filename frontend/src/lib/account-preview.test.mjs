import { expect, test } from 'bun:test'
import { accountPreview } from './account-preview'

test('transfer, reversal and allocation previews preserve exact workspace precision', () => {
  expect(accountPreview('USD 5,130.00', ['200'], 'en')).toBe('USD 4930.00')
  expect(accountPreview('USD 4930,00', ['-USD 200,00'], 'es', true)).toBe('USD 5130,00')
  expect(accountPreview('USD 4,00', ['1', '2,00'], 'es')).toBe('USD 1,00')
  expect(accountPreview('USD 90,071,992,547,409.93', ['0.01'], 'en')).toBe('USD 90071992547409.92')
  expect(accountPreview('JPY 0', ['1'], 'en')).toBe('-JPY 1')
  for (const bad of ['1.234', '3,1', '1.2.3', '-3', '1e2']) {
    expect(accountPreview('USD 4.00', [bad], 'en')).toBeUndefined()
  }
})
