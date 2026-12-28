import { expect, mock, test } from 'bun:test'
import { parseSearchWith } from '@tanstack/router-core'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

const query = '?workspace=1&operation=cancel&reservation=2&booking=3'
let locale = 'en'
mock.module('@tanstack/react-router', () => ({
  createFileRoute: () => (options) => options,
  redirect: () => {},
  useNavigate: () => () => {},
  useLocation: ({ select }) => select({ searchStr: query }),
}))
mock.module('../server/customer-bookings', () => ({ fetchCustomerCheckInCode: () => {}, mutateCustomerBooking: () => {}, loadCustomerBookings: () => {} }))
mock.module('../lib/locale', () => ({ useLabels: labels => labels[locale], intlLocale: () => 'en-US', useLocale: () => locale }))

const { Route } = await import('./my-bookings')

test('booking recovery retries the review GET and returns to the workspace after login', () => {
  Route.useSearch = () => Route.validateSearch.parse(parseSearchWith(JSON.parse)(query))
  Route.useLoaderData = () => ({ status: 'unavailable' })
  for (const [language, retry, home] of [['en', 'Try again', 'Home'], ['es', 'Reintentar', 'Inicio']]) {
    locale = language
    const html = renderToStaticMarkup(createElement(Route.component))
    expect(html).toContain(`href="/my-bookings${query.replaceAll('&', '&amp;')}">${retry}</a>`)
    expect(html).toContain(`href="/">${home}</a>`)
    expect(html).not.toContain('<form')
  }
  Route.useLoaderData = () => ({ status: 'signed-out' })
  expect(renderToStaticMarkup(createElement(Route.component))).toContain('href="/login?return_to=%2Fmy-bookings%3Fworkspace%3D1"')
})

test('numeric workspace and reservation survive router search parsing', () => {
  const parsed = parseSearchWith(JSON.parse)('?workspace=1&reservation=2&booking=dwac&operation=move&targetBookingId=9wdu')
  const search = Route.validateSearch.parse(parsed)
  expect(search.workspace).toBe('1')
  expect(search.reservation).toBe('2')
  expect(search.booking).toBe('dwac')
  expect(search.targetBookingId).toBe('9wdu')
})
