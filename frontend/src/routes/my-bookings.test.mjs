import { expect, mock, test } from 'bun:test'
import { parseSearchWith } from '@tanstack/router-core'

mock.module('@tanstack/react-router', () => ({ createFileRoute: () => (options) => options, useNavigate: () => () => {} }))
mock.module('../server/customer-bookings', () => ({ fetchCustomerCheckInCode: () => {}, mutateCustomerBooking: () => {}, loadCustomerBookings: () => {} }))
mock.module('../lib/locale', () => ({ useLabels: () => ({}), formatDateTimeMedium: () => '', useLocale: () => 'en' }))

const { Route } = await import('./my-bookings')

test('numeric workspace and reservation survive router search parsing', () => {
  const parsed = parseSearchWith(JSON.parse)('?workspace=1&reservation=2&booking=dwac&operation=move&targetBookingId=9wdu')
  const search = Route.validateSearch.parse(parsed)
  expect(search.workspace).toBe('1')
  expect(search.reservation).toBe('2')
  expect(search.booking).toBe('dwac')
  expect(search.targetBookingId).toBe('9wdu')
})
