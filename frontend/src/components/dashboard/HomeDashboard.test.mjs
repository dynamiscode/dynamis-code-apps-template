import { expect, mock, test } from 'bun:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

mock.module('@tanstack/react-router', () => ({
  Link: ({ to, children }) => createElement('a', { href: to }, children),
}))
const { StoryRows } = await import('./HomeDashboard.tsx')

test('recent activity links every returned record and hides unavailable data', () => {
  const activity = Array.from({ length: 5 }, (_, i) => ({
    clientId: i + 1, clientName: 'Example', kind: 'note', text: 'Note ' + i,
    createdAt: '2026-01-01T00:00:00Z',
  }))
  const render = activityAvailable => renderToStaticMarkup(createElement(StoryRows, {
    activity, activityAvailable, locale: 'en', base: '/workspaces/1', labels: { notAvailable: 'Unavailable' },
  }))
  const html = render(true)
  for (const { clientId } of activity) expect(html).toContain('href="/workspaces/1/clients/' + clientId + '"')
  expect(render(false)).not.toContain('/clients/')
})
