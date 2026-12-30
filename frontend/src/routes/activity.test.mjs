import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import * as router from '@tanstack/react-router'
import * as query from '@tanstack/react-query'
import { AssistantLauncherContext } from '../lib/assistant-launcher'

let search = {}
let hydrated = false
let pages = []
const data = { status: 'ok', conversations: [], total: 0, page: 1, limit: 20 }
mock.module('@tanstack/react-router', () => ({
  ...router, useHydrated: () => hydrated,
  getRouteApi: () => ({ useLoaderData: () => undefined }),
  createFileRoute: () => options => ({
    ...options, useLoaderData: () => ({ pages }), useSearch: () => search, useParams: () => ({ workspaceId: '1' }),
  }),
  Link: ({ children, search, to }) => createElement('a', { href: search ? '?' + new URLSearchParams(search) : to }, children),
}))
mock.module('@tanstack/react-query', () => ({
  ...query, useSuspenseQuery: () => ({ data }), useSuspenseInfiniteQuery: () => ({ data: { pages }, hasNextPage: true }),
  useQueryClient: () => ({}), useMutation: () => ({}),
}))
mock.module('@tanstack/react-start', () => ({ useServerFn: fn => fn }))
mock.module('../server/notifications', () => ({ markNotificationRead: mock(), NOTIFICATIONS_MAX_PAGES: 5, notificationsInfiniteOptions: () => ({}) }))
mock.module('../server/assistant', () => ({ deleteAssistantConversation: mock(), renameAssistantConversation: mock(), assistantConversationsOptions: () => ({}) }))
mock.module('../server/list-views', () => ({ loadWorkspaceListColumns: mock(), mutateWorkspaceListView: mock() }))
mock.module('../settings/FeatureSettingsLink', () => ({ FeatureSettingsLink: () => null }))

const { Route: notifications } = await import('./notifications')
const { Route: conversations } = await import('./workspaces/$workspaceId/conversations')

test('intake notifications open the client in the numeric browser workspace', () => {
  search = { filter: 'unread', page: 2 }
  pages = [{ status: 'ok', context: {
    ...search, total: 21, totalPages: 2, unreadCount: 21,
    notifications: [{ id: 'intake', notificationType: 'public_intake', workspaceId: 1, read: false,
      title: 'New intake submission', body: '/workspaces/njuz/clients/hdsy', createdAt: '2026-01-01' }],
  } }]
  const html = renderToStaticMarkup(createElement(notifications.component))
  expect(html).toContain('href="/workspaces/1/clients/hdsy"')
})

test('notification range brackets unique rows and preserves direct paging with the filter', () => {
  search = { filter: 'read', page: 2 }
  pages = [2, 3].map(page => ({ status: 'ok', context: {
    ...search, page, total: 140, totalPages: 7, unreadCount: 0,
    notifications: [{ id: 'shared', read: true, title: 'Shared row', body: '', createdAt: '2026-01-01' }],
  } }))
  const html = renderToStaticMarkup(createElement(notifications.component))
  expect(html).toContain('Pages 2–3 of 7')
  expect(html.match(/Shared row/g)).toHaveLength(1)
  expect(html).toContain('?filter=read&amp;page=1">Previous')
  expect(html).toContain('?filter=read&amp;page=4">Next')
  hydrated = true
  const feed = renderToStaticMarkup(createElement(notifications.component))
  expect(feed).toContain('Load more')
  expect(feed).not.toContain('>Next<')
  for (const page of [4, 5, 6]) pages.push({ status: 'ok', context: { ...pages[0].context, page } })
  const capped = renderToStaticMarkup(createElement(notifications.component))
  expect(capped).not.toContain('Load more')
  expect(capped).toContain('?filter=read&amp;page=7">Next')
})

test('the first conversation action requires AI access and a genuinely empty list', () => {
  const render = available => renderToStaticMarkup(createElement(AssistantLauncherContext.Provider,
    { value: { available } }, createElement(conversations.component)))
  search = { page: 1, limit: 20 }
  expect(render(true)).toContain('aria-controls="assistant-panel"')
  expect(render(false)).not.toContain('aria-controls="assistant-panel"')
  search.q = 'missing'
  expect(render(true)).not.toContain('aria-controls="assistant-panel"')
})
