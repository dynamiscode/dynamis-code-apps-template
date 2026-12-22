import { expect, test } from 'bun:test'
import { redirect } from '@tanstack/react-router'
import { deserialize, serialize } from 'seroval'
import { normalizeDeferredRedirect } from './deferred-redirect.ts'

test('normalizes redirect rejections to a serializable marker with the login href', async () => {
  const promise = normalizeDeferredRedirect(Promise.reject(redirect({ href: '/login?return_to=%2Fworkspaces%2F1' })))
  const marker = await promise
  expect(marker).toEqual({ __deferredRedirect: true, href: '/login?return_to=%2Fworkspaces%2F1' })
  expect(deserialize(serialize(marker))).toEqual(marker)
})

test('keeps ordinary rejections rejecting', async () => {
  const promise = normalizeDeferredRedirect(Promise.reject(new Error('secondary failed')))
  const error = await promise.then(() => null, (reason) => reason)
  expect(error).toBeInstanceOf(Error)
  expect(error.message).toBe('secondary failed')
})
