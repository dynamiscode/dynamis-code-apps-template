import { beforeEach, expect, mock, test } from 'bun:test'
import { isNotFound, isRedirect } from '@tanstack/react-router'
import { deserialize, serialize } from 'seroval'

let detailGate
let bookingGate
let reviewGate
let calls

function gate() {
  let resolve
  let reject
  const promise = new Promise((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}

function okDetail() {
  return {
    status: 'ok',
    context: { client: { id: 'client-1', displayName: 'Ada Lovelace' } },
  }
}

mock.module('../../../../server/client-detail', () => ({
  clientDetailOptions: () => ({ queryKey: ['client-detail'], queryFn: () => detailGate.promise }),
  addClientTimelineEntry: async () => ({ status: 200 }),
  archiveClient: async () => ({ status: 200 }),
  clearClientValue: async () => ({ status: 200 }),
  sendClientEmailVerification: async () => ({ status: 200 }),
  attestClientEmailVerification: async () => ({ status: 200 }),
  updateClientOnboarding: async () => ({ status: 200 }),
  setClientValue: async () => ({ status: 200 }),
  unarchiveClient: async () => ({ status: 200 }),
  updateClientField: async () => ({ status: 200 }),
}))
mock.module('../../../../server/client-bookings', () => ({
  loadClientBookings: () => {
    calls.push('bookings')
    return bookingGate.promise
  },
}))
mock.module('../../../../server/review-cases', () => ({
  reviewQueueOptions: () => ({ queryKey: ['review-cases'], queryFn: () => {
    calls.push('review-cases')
    return reviewGate.promise
  } }),
}))

const { Route, bookingReadState } = await import('./$clientId.tsx')
const loader = Route.options.loader

test('booking summary and filtered periods have distinct empty states', () => {
  const empty = { status: 'ok', data: { bookings: [] } }
  expect(bookingReadState(empty, false)).toBe('empty')
  expect(bookingReadState(empty, true)).toBe('noMatches')
  expect(bookingReadState({ status: 'denied' }, true)).toBe('denied')
  expect(bookingReadState({ status: 'not-found' }, true)).toBe('missing')
  expect(bookingReadState({ status: 'ok', data: { bookings: [{ id: '1' }] } }, true)).toBeUndefined()
})

function loaderArgs() {
  return {
    params: { workspaceId: '7', clientId: 'client-1' },
    deps: { timelinePage: 1, messagesPage: 1, bookings: undefined, period: 'upcoming', bookingPage: 1 },
    context: {
      queryClient: {
        query: () => {
          calls.push('detail')
          return detailGate.promise
        },
        fetchQuery: (options) => {
          calls.push('fetch-review')
          return options.queryFn()
        },
      },
    },
  }
}

beforeEach(() => {
  detailGate = gate()
  bookingGate = gate()
  reviewGate = gate()
  calls = []
})

test('awaits critical client detail before starting deferred bookings and review cases', async () => {
  const resultPromise = loader(loaderArgs())
  await Promise.resolve()
  expect(calls).toEqual(['detail'])

  detailGate.resolve(okDetail())
  const loaded = await resultPromise
  expect(calls).toEqual(['detail', 'bookings', 'fetch-review', 'review-cases'])
  expect(loaded.status).toBe('ok')
  expect(loaded.headTitle).toBe('Ada Lovelace')

  const booking = loaded.bookings.then((value) => value, (error) => error)
  const review = loaded.reviewCases.then((value) => value, (error) => error)
  bookingGate.resolve({ status: 'ok', data: { bookings: [], hasNext: false } })
  reviewGate.resolve({ status: 'ok', queue: { cases: [], members: [], eligibleAssignees: [], currentUserId: 'u1', canCreate: false } })
  expect(await booking).toMatchObject({ status: 'ok' })
  expect(await review).toMatchObject({ status: 'ok' })
})

test('signed-out critical detail redirects without starting deferred work', async () => {
  const resultPromise = loader(loaderArgs())
  detailGate.resolve({ status: 'signed-out' })
  const error = await resultPromise.then(() => null, (reason) => reason)
  expect(isRedirect(error)).toBe(true)
  expect(calls).toEqual(['detail'])
})

test('denied critical detail is not found without starting deferred work', async () => {
  const resultPromise = loader(loaderArgs())
  detailGate.resolve({ status: 'denied' })
  const error = await resultPromise.then(() => null, (reason) => reason)
  expect(isNotFound(error)).toBe(true)
  expect(calls).toEqual(['detail'])
})

test('critical detail failure propagates without starting deferred work', async () => {
  const resultPromise = loader(loaderArgs())
  detailGate.reject(new Error('detail unavailable'))
  const error = await resultPromise.then(() => null, (reason) => reason)
  expect(error).toBeInstanceOf(Error)
  expect(error.message).toBe('detail unavailable')
  expect(calls).toEqual(['detail'])
})

test('deferred bookings signed-out result resolves to a serializable login redirect marker', async () => {
  const resultPromise = loader(loaderArgs())
  detailGate.resolve(okDetail())
  const loaded = await resultPromise
  const booking = loaded.bookings.then((value) => value, (error) => error)
  bookingGate.resolve({ status: 'signed-out' })
  const value = await booking
  expect(isRedirect(value)).toBe(false)
  expect(value).toEqual({ __deferredRedirect: true, href: '/login?return_to=%2Fworkspaces%2F7%2Fclients%2Fclient-1' })
  expect(deserialize(serialize(value))).toEqual(value)
})
