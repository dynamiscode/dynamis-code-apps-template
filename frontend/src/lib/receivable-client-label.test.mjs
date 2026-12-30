import { expect, test } from 'bun:test'
import { receivableClientLabel } from './receivable-client-label'

test('missing names retain a localized, distinguishable client reference', () => {
  expect(receivableClientLabel({ clientId: 14 }, false)).toBe('Name unavailable · Client #14')
  expect(receivableClientLabel({ clientId: 15, clientName: '  ' }, true)).toBe('Nombre no disponible · Cliente #15')
  expect(receivableClientLabel({ clientId: 16, clientName: 'Ana' }, true)).toBe('Ana')
})
