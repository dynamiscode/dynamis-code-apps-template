import { expect, test } from 'bun:test'
import { reportLabel } from './-report-labels.ts'

test('report columns distinguish account and origin from identifiers in both locales', () => {
  const columns = ['account', 'accountId', 'origin', 'sourceId', 'recordId', 'installmentId', 'movementId', 'entryId']
  expect(columns.map(key => reportLabel(key, 'en'))).toEqual([
    'Account', 'Account ID', 'Origin', 'Source ID', 'Record ID', 'Installment ID', 'Movement ID', 'Entry ID',
  ])
  expect(columns.map(key => reportLabel(key, 'es'))).toEqual([
    'Cuenta', 'ID de cuenta', 'Origen', 'ID de origen', 'ID de registro', 'ID de cuota', 'ID de movimiento', 'ID de artículo',
  ])
})
