import { strict as assert } from 'node:assert'
import { test } from 'node:test'
import { QueryCache, QueryClient, QueryObserver, dehydrate, hydrate } from '@tanstack/react-query'
import { createMemoryHistory } from '@tanstack/react-router'
import { getRouter } from './router.tsx'
import { workspaceHomeOptions } from './server/workspace-home.ts'

function pause(ms = 20) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

test('hydrated staleTime 0 suspense query does not refetch on mount; navigation still revalidates', async () => {
  const base = workspaceHomeOptions({ workspaceId: 1 })
  assert.equal(base.staleTime, 0)
  let fetches = 0
  const queryFn = async () => {
    fetches += 1
    return { status: 'denied' }
  }
  const options = { ...base, queryFn, suspense: true }

  const server = new QueryClient({ queryCache: new QueryCache() })
  await server.query({ ...base, queryFn })
  assert.equal(fetches, 1)

  const router = getRouter({ history: createMemoryHistory({ initialEntries: ['/'] }) })
  const client = router.options.context.queryClient
  hydrate(client, dehydrate(server))

  const observer = new QueryObserver(client, options)
  const unsubscribe = observer.subscribe(() => {})
  try {
    await pause()
    assert.equal(fetches, 1, 'hydrated staleTime 0 data must not refetch immediately on mount')

    // Router navigation still revalidates through the awaited loader query.
    await client.query({ ...base, queryFn })
    assert.equal(fetches, 2, 'navigation loader query must revalidate staleTime 0 data')

    // Mutations/SSE invalidation still refresh the active observer.
    await client.invalidateQueries({ queryKey: base.queryKey })
    assert.equal(fetches, 3, 'invalidation must refresh an active staleTime 0 query')
  } finally {
    unsubscribe()
  }
})

test('client-only suspense query still refetches staleTime 0 data on mount', async () => {
  const router = getRouter({ history: createMemoryHistory({ initialEntries: ['/'] }) })
  const client = router.options.context.queryClient

  let fetches = 0
  const options = {
    queryKey: ['hydration-refetch-client-suspense'],
    queryFn: async () => {
      fetches += 1
      return fetches
    },
    staleTime: 0,
    suspense: true,
  }
  await client.query(options)
  assert.equal(fetches, 1)

  const observer = new QueryObserver(client, options)
  const unsubscribe = observer.subscribe(() => {})
  try {
    await pause()
    assert.equal(fetches, 2, 'client-created suspense query must still refetch on mount')
  } finally {
    unsubscribe()
  }
})

test('non-suspense query keeps refetchOnMount behavior and focus default', async () => {
  const router = getRouter({ history: createMemoryHistory({ initialEntries: ['/'] }) })
  const client = router.options.context.queryClient
  assert.equal(client.getDefaultOptions().queries.refetchOnWindowFocus, undefined)

  let fetches = 0
  const options = {
    queryKey: ['hydration-refetch-plain'],
    queryFn: async () => {
      fetches += 1
      return fetches
    },
    staleTime: 0,
  }
  await client.query(options)
  assert.equal(fetches, 1)

  const observer = new QueryObserver(client, options)
  const unsubscribe = observer.subscribe(() => {})
  try {
    await pause()
    assert.equal(fetches, 2, 'non-suspense stale query still refetches on mount')
  } finally {
    unsubscribe()
  }
})
