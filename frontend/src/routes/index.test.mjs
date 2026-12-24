import { beforeEach, expect, mock, test } from 'bun:test'
import { createElement, forwardRef } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import * as routerActual from '@tanstack/react-router'

mock.module('@tanstack/react-router', () => ({
  ...routerActual,
  useNavigate: () => () => Promise.resolve(),
  Link: forwardRef(function Link({ to, params, children, autoFocus, ...rest }, ref) {
    const href = to === '/workspaces/$workspaceId'
      ? `/workspaces/${params?.workspaceId}`
      : typeof to === 'string' ? to : undefined
    return createElement('a', { ...rest, href, ref, autoFocus }, children)
  }),
}))

const { isNotFound, isRedirect } = routerActual

let calls = []
let nextShell

mock.module('../server/shell', () => ({
  loadShellContext: async (input) => {
    calls.push(input)
    return nextShell
  },
}))

mock.module('../server/workspace-selection', () => ({
  createWorkspace: async () => ({ status: 'ok', workspaceId: '1' }),
}))

const { Route: RootRoute } = await import('./__root.tsx')
const { Route } = await import('./index.tsx')

function shellFor(workspaces, multiWorkspaceEnabled = false) {
  return {
    user: { locale: 'en', theme: 'system' },
    workspaces,
    canCreateWorkspace: false,
    multiWorkspaceEnabled,
  }
}

function workspace(id) {
  return { id, name: `Workspace ${id}`, role: 'Owner' }
}

function loadRoot(search = {}) {
  return RootRoute.options.beforeLoad({
    location: { pathname: '/', search },
    matches: [],
  })
}

function runLoader(context, deps = {}) {
  const routeDeps = { workspaceId: undefined, workspaces: undefined, ...deps }
  return Route.options.loader({ deps: routeDeps, context })
}

async function loaderError(context, deps) {
  return runLoader(context, deps).then(() => null, (error) => error)
}

beforeEach(() => {
  calls = []
  nextShell = undefined
})

test('signed-out cold / redirects to login after one shell fetch', async () => {
  nextShell = { shell: null, csrf: null, locale: 'en' }

  const context = await loadRoot()
  const error = await loaderError(context)

  expect(calls).toEqual([{ data: { workspaceId: undefined } }])
  expect(isRedirect(error)).toBe(true)
  expect(error.options.href).toBe('/login?return_to=%2F')
})

test('single-workspace mode / redirects to that workspace after one shell fetch', async () => {
  const shell = shellFor([workspace(1)])
  nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

  const context = await loadRoot()
  const error = await loaderError(context)

  expect(calls).toEqual([{ data: { workspaceId: undefined } }])
  expect(isRedirect(error)).toBe(true)
  expect(error.options.href).toBe('/workspaces/1')
})

test('single-workspace mode keeps the explicit workspace list route reachable', async () => {
  const shell = shellFor([workspace(1)])
  nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

  const context = await loadRoot({ workspaces: '1' })
  const loaded = await runLoader(context, { workspaces: '1' })

  expect(isRedirect(loaded)).toBe(false)
  expect(loaded).toEqual({ shell, csrf: 'csrf-1' })
})

test('multi-workspace mode with one workspace renders the picker instead of redirecting', async () => {
  const shell = shellFor([workspace(1)], true)
  nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

  const context = await loadRoot()
  const loaded = await runLoader(context)

  expect(isRedirect(loaded)).toBe(false)
  expect(loaded).toEqual({ shell, csrf: 'csrf-1' })

  Route.useLoaderData = () => loaded
  Route.useSearch = () => ({ workspaces: undefined })
  const html = renderToStaticMarkup(createElement(Route.options.component))

  expect(html).toContain('role="listbox"')
  expect(html).toContain('Choose a workspace')
  expect(html).toContain('Workspace 1')
})

test('selected workspace redirects to it after one shell fetch', async () => {
  const shell = shellFor([workspace(1), workspace(2)])
  nextShell = { shell, csrf: 'csrf-2', locale: 'en' }

  const context = await loadRoot({ workspaceId: '2' })
  const error = await loaderError(context, { workspaceId: '2' })

  expect(calls).toEqual([{ data: { workspaceId: 2 } }])
  expect(isRedirect(error)).toBe(true)
  expect(error.options.href).toBe('/workspaces/2')
})

test('requested non-member workspace returns not found after one shell fetch', async () => {
  const shell = shellFor([workspace(1), workspace(2)])
  nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

  const context = await loadRoot({ workspaceId: '999' })
  const error = await loaderError(context, { workspaceId: '999' })

  expect(calls).toEqual([{ data: { workspaceId: 999 } }])
  expect(isNotFound(error)).toBe(true)
  expect(isRedirect(error)).toBe(false)
})

test('multi-workspace / renders the picker from reused root context without another fetch', async () => {
  const shell = shellFor([workspace(1), workspace(2)], true)
  nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

  const context = await loadRoot()
  const loaded = await runLoader(context)

  expect(calls).toEqual([{ data: { workspaceId: undefined } }])
  expect(loaded).toEqual({ shell, csrf: 'csrf-1' })

  Route.useLoaderData = () => loaded
  Route.useSearch = () => ({ workspaces: undefined })
  const html = renderToStaticMarkup(createElement(Route.options.component))

  expect(html).toContain('role="listbox"')
  expect(html).toContain('Choose a workspace')
  expect(html).toContain('Workspace 1')
  expect(html).toContain('Workspace 2')
})
