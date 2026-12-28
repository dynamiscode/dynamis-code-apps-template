import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

const offer = { managingWorkspaceName: 'North', grants: { limits: { exercise: true } } }
const data = { status: 'ok', csrf: 'fixture', offer }
mock.module('@tanstack/react-router', () => ({
  createFileRoute: () => options => ({ ...options, useLoaderData: () => data }),
  Link: 'a',
  redirect: mock(),
}))
mock.module('@tanstack/react-query', () => ({ useSuspenseQuery: () => ({ data }) }))
mock.module('../../server/managed-invitation-continuation', () => ({
  managedInvitationContinuationOptions: () => ({}),
  acceptManagedInvitationContinuation: mock(),
  declineManagedInvitationContinuation: mock(),
}))
mock.module('../../lib/route-boundaries', () => ({ RoutePending: () => null }))
mock.module('../../lib/locale', () => ({ createLabels: en => en, useLabels: labels => labels, useLocale: () => 'en' }))
const { Route } = await import('./continue')

test('creation mode controls setup without hiding grants or the decline option', () => {
  for (const modeEnabled of [true, false]) {
    offer.modeEnabled = modeEnabled
    const html = renderToStaticMarkup(createElement(Route.component))
    expect(html).toContain('North')
    expect(html).toContain('management allowed')
    expect(html).toContain('Decline')
    expect(html.includes('managed-name')).toBe(modeEnabled)
    expect(html.includes('managed-locale')).toBe(modeEnabled)
    expect(html.includes('Create workspace')).toBe(modeEnabled)
  }
})
