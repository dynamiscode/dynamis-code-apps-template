import { createServerFn } from '@tanstack/react-start'
import { getCookies, getRequestHeader, setResponseHeader } from '@tanstack/react-start/server'
import type { ListViewsContext, SavedViewState } from './private-ui-types'
import { privateUIFetch, readProblem, sessionCookieName } from './private-ui'
import { clearSessionCookies } from './session'

export type WorkspaceListViewsLoadResult =
  | { status: 'ok'; views: ListViewsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export type ListColumnsContext = Pick<ListViewsContext, 'listKey' | 'visible' | 'order'> & { fixed?: string[] }

export type WorkspaceListColumnsLoadResult =
  | { status: 'ok'; columns: ListColumnsContext }
  | { status: 'signed-out' }
  | { status: 'denied' }
  | { status: 'unavailable' }

export function savedFilterQuery(query: string): string {
  const params = new URLSearchParams(query)
  for (const key of ['sort', 'order', 'q', 'page', 'limit', 'all', '_defaultView']) params.delete(key)
  return params.toString()
}

export function resolveDefaultListView(result: WorkspaceListViewsLoadResult | null, search: string) {
  if (result?.status !== 'ok' || !result.views.defaultViewId) return { result, redirectQuery: null }
  const view = result.views.views.find((item) => item.id === result.views.defaultViewId)
  if (!view) return { result, redirectQuery: null }
  if (!search) {
    const query = new URLSearchParams(savedFilterQuery(view.query))
    query.set('_defaultView', String(view.id))
    return { result, redirectQuery: query.toString() }
  }
  return { result, redirectQuery: null }
}

export type ListViewAction = 'create' | 'update' | 'apply' | 'rename' | 'delete' | 'default' | 'clear-default' | 'columns' | 'reset-columns'

export type MutateListViewInput = {
  workspaceId: number
  list: string
  csrf: string
  action: ListViewAction
  viewId?: number
  name?: string
  shared?: boolean
  query?: string
  visible?: Record<string, boolean>
  order?: string[]
  q?: string
}

export type MutateListViewResult =
  | { status: 'ok'; context: ListViewsContext; applied: null }
  | { status: 'applied'; context: null; applied: SavedViewState }
  | { status: 'signed-out'; context: null; applied: null }
  | { status: 'denied'; context: null; applied: null }
  | { status: 'error'; context: null; applied: null; problem: { code?: string; detail?: string } | null; httpStatus: number }

const listViewsBase = (workspaceId: number, list: string) =>
  `/_internal/ui/v1/workspaces/${workspaceId}/lists/${list}/views`

export const loadWorkspaceListColumns = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; list: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceListColumnsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: `${listViewsBase(data.workspaceId, data.list)}/columns`,
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) {
      return { status: response.status === 404 ? 'unavailable' : 'denied' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load list columns')
    }
    return { status: 'ok', columns: (await response.json()) as ListColumnsContext }
  })

export const loadWorkspaceListViews = createServerFn({ method: 'GET' })
  .validator((input: { workspaceId: number; list: string }) => input)
  .handler(async ({ data }): Promise<WorkspaceListViewsLoadResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const response = await privateUIFetch({
      path: listViewsBase(data.workspaceId, data.list),
      method: 'GET',
      session: getCookies()[sessionCookieName],
      requestId: getRequestHeader('x-request-id'),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out' }
    }
    if (response.status === 403 || response.status === 404) {
      // 404 when the ops are not wired; 403 when Go denies this list.
      return { status: response.status === 404 ? 'unavailable' : 'denied' }
    }
    if (!response.ok) {
      const problem = await readProblem(response)
      throw new Error(problem?.detail ?? 'Unable to load saved views')
    }
    return { status: 'ok', views: (await response.json()) as ListViewsContext }
  })

export const mutateWorkspaceListView = createServerFn({ method: 'POST' })
  .validator((input: MutateListViewInput) => input)
  .handler(async ({ data }): Promise<MutateListViewResult> => {
    setResponseHeader('Cache-Control', 'private, no-store')
    const base = listViewsBase(data.workspaceId, data.list)
    let path = base
    let body: unknown = {}
    switch (data.action) {
      case 'columns':
        path = `${base}/columns`
        body = { visible: data.visible ?? {}, order: data.order ?? [] }
        break
      case 'reset-columns':
        path = `${base}/columns`
        body = { visible: {}, order: [], reset: true }
        break
      case 'create':
        body = { name: data.name ?? '', shared: data.shared ?? false, query: savedFilterQuery(data.query ?? '') }
        break
      case 'update':
        path = `${base}/${data.viewId}/update`
        body = { name: data.name, query: savedFilterQuery(data.query ?? '') }
        break
      case 'apply':
        path = `${base}/${data.viewId}/apply`
        body = { q: data.q ?? '' }
        break
      case 'rename':
        path = `${base}/${data.viewId}/rename`
        body = { name: data.name ?? '' }
        break
      case 'delete':
        path = `${base}/${data.viewId}/delete`
        break
      case 'default':
        path = `${base}/${data.viewId}/default`
        break
      case 'clear-default':
        path = `${base}/clear/default`
        break
    }
    const response = await privateUIFetch({
      path,
      method: 'POST',
      session: getCookies()[sessionCookieName],
      csrf: data.csrf,
      origin: getRequestHeader('origin'),
      requestId: getRequestHeader('x-request-id'),
      body: JSON.stringify(body),
    })
    if (response.status === 401) {
      clearSessionCookies()
      return { status: 'signed-out', context: null, applied: null }
    }
    if (response.status === 403 || response.status === 404) {
      return { status: 'denied', context: null, applied: null }
    }
    if (!response.ok) {
      return {
        status: 'error',
        context: null,
        applied: null,
        problem: (await readProblem(response)) ?? null,
        httpStatus: response.status,
      }
    }
    if (data.action === 'apply') {
      return { status: 'applied', context: null, applied: (await response.json()) as SavedViewState }
    }
    return { status: 'ok', context: (await response.json()) as ListViewsContext, applied: null }
  })
