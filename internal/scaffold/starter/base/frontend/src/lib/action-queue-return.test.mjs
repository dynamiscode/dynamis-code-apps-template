import { expect, test } from 'bun:test'
import { actionQueueReturn, actionQueueSource } from './action-queue-return'

const queue = '/workspaces/7/engagements/actions?filter=today&owner=12&category=actions&page=2'

test('action queue return accepts only same-workspace queue destinations', () => {
  expect(actionQueueReturn(queue, '7')).toBe(queue)
  expect(actionQueueReturn('/workspaces/7/engagements/actions?filter=overdue', '7')).toBe('/workspaces/7/engagements/actions?filter=overdue')
  for (const unsafe of [
    undefined,
    '',
    '//evil.example/workspaces/7/engagements/actions',
    'https://evil.example/workspaces/7/engagements/actions',
    '/workspaces/8/engagements/actions',
    '/workspaces/7/engagements/actions/extra',
    '/workspaces/7/engagements/actions?filter=today#fragment',
    '/workspaces/7/scheduling',
  ]) {
    expect(actionQueueReturn(unsafe, '7')).toBeNull()
  }
})

test('action queue source carries safe return context to due action detail links', () => {
  for (const [category, href] of [
    ['actions', '/workspaces/7/engagements/abc'],
    ['reviewCases', '/workspaces/7/review-cases/abc'],
    ['bookings', '/workspaces/7/scheduling?booking=abc'],
  ]) {
    const source = actionQueueSource(href, '7', category, queue)
    expect(source).not.toBeNull()
    const url = new URL(source, 'https://queue.invalid')
    expect(url.pathname).toBe(new URL(href, 'https://queue.invalid').pathname)
    expect(url.searchParams.get('returnTo')).toBe(queue)
  }
  for (const href of [
    '//evil.example/workspaces/7/engagements/abc',
    '/workspaces/7/engagements/',
    '/workspaces/7/engagements/abc/extra',
    '/workspaces/8/engagements/abc',
  ]) {
    expect(actionQueueSource(href, '7', 'actions', queue)).toBeNull()
  }
})
