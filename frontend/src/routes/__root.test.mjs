import { expect, test } from 'bun:test'

if (process.env.ROOT_SHELL_TEST_CHILD !== '1') {
  test('root shell tests run in an isolated process', async () => {
    const child = Bun.spawn([process.execPath, 'test', import.meta.path], {
      env: { ...process.env, ROOT_SHELL_TEST_CHILD: '1' },
      stdout: 'pipe',
      stderr: 'pipe',
    })
    const [exitCode, stdout, stderr] = await Promise.all([
      child.exited, new Response(child.stdout).text(), new Response(child.stderr).text(),
    ])
    if (exitCode !== 0) throw new Error(`${stdout}\n${stderr}`)
  })
} else {
  const { beforeEach, mock } = await import('bun:test')

  let calls = []
  let nextShell

  mock.module('../server/shell', () => ({
    loadShellContext: async (input) => {
      calls.push(input)
      return nextShell
    },
  }))

  const { Route } = await import('./__root.tsx')
  test('root failures only offer a reload for recoverable errors', async () => {
    const { createElement } = await import('react')
    const { renderToStaticMarkup } = await import('react-dom/server')
    const render = error => renderToStaticMarkup(createElement(Route.options.errorComponent, { error }))
    for (const [error, message] of [[{ status: 403 }, 'do not have access'], [{ statusCode: 404 }, 'no longer available']]) {
      const html = render(error)
      expect(html).toContain(message)
      expect(html).toContain('href="/"')
      expect(html).toContain('Go home')
      expect(html).toContain('Ir al inicio')
      expect(html).not.toContain('Try again')
      expect(html).not.toContain('connection')
    }
    expect(render(new Error('offline'))).toContain('Try again')
  })
  const beforeLoad = Route.options.beforeLoad
  const shouldReload = Route.options.shouldReload

  function shellFor(workspaceId, locale = 'en') {
    return {
      user: { locale, theme: 'system' },
      workspaces: [{ id: workspaceId, name: `Workspace ${workspaceId}` }],
      currentWorkspace: { id: workspaceId, name: `Workspace ${workspaceId}` },
    }
  }

  function previousMatch(loaderData, overrides = {}) {
    return { status: 'success', invalid: false, loaderData, ...overrides }
  }

  function args(pathname, matches = []) {
    return { location: { pathname, search: {} }, matches }
  }

  beforeEach(() => {
    calls = []
    nextShell = undefined
  })

  test('initial load fetches the shell for the requested workspace', async () => {
    const shell = shellFor(1)
    nextShell = { shell, csrf: 'csrf-1', locale: 'en' }

    const result = await beforeLoad(args('/workspaces/1/clients'))

    expect(calls).toEqual([{ data: { workspaceId: 1 } }])
    expect(result).toMatchObject({
      shell,
      csrf: 'csrf-1',
      locale: 'en',
      shellRequestedWorkspaceId: 1,
      shellWorkspaceChanged: true,
    })
  })

  test('same-workspace navigation reuses the loaded shell without fetching', async () => {
    const shell = shellFor(1)
    const loaderData = { shell, csrf: 'csrf-1', locale: 'es', shellRequestedWorkspaceId: 1 }

    const result = await beforeLoad(args('/workspaces/1/engagements', [previousMatch(loaderData)]))

    expect(calls).toEqual([])
    expect(result).toMatchObject({
      shell,
      csrf: 'csrf-1',
      locale: 'es',
      shellRequestedWorkspaceId: 1,
      shellWorkspaceChanged: false,
    })
    expect(shouldReload({ context: result, preload: false })).toBe(false)
  })

  test('workspace switch fetches and reports the shell change', async () => {
    const shell2 = shellFor(2, 'es')
    nextShell = { shell: shell2, csrf: 'csrf-2', locale: 'es' }
    const loaderData = { shell: shellFor(1), csrf: 'csrf-1', locale: 'en', shellRequestedWorkspaceId: 1 }

    const result = await beforeLoad(args('/workspaces/2/clients', [previousMatch(loaderData)]))

    expect(calls).toEqual([{ data: { workspaceId: 2 } }])
    expect(result).toMatchObject({
      shell: shell2,
      csrf: 'csrf-2',
      locale: 'es',
      shellRequestedWorkspaceId: 2,
      shellWorkspaceChanged: true,
    })
    expect(shouldReload({ context: result, preload: false })).toBe(true)
    expect(shouldReload({ context: result, preload: true })).toBe(false)
  })

  test('explicit invalidation refreshes the shell', async () => {
    const fresh = shellFor(1, 'es')
    nextShell = { shell: fresh, csrf: 'csrf-fresh', locale: 'es' }
    const loaderData = { shell: shellFor(1), csrf: 'csrf-old', locale: 'en', shellRequestedWorkspaceId: 1 }

    const result = await beforeLoad(args('/workspaces/1/clients', [previousMatch(loaderData, { invalid: true })]))

    expect(calls).toEqual([{ data: { workspaceId: 1 } }])
    expect(result).toMatchObject({
      shell: fresh,
      csrf: 'csrf-fresh',
      locale: 'es',
      shellRequestedWorkspaceId: 1,
      shellWorkspaceChanged: false,
    })
  })

  test('non-workspace navigation reuses the shell after a null requested workspace', async () => {
    const shell = shellFor(1)
    nextShell = { shell, csrf: 'csrf-1', locale: 'en' }
    const fetched = await beforeLoad(args('/account'))
    expect(calls).toEqual([{ data: { workspaceId: undefined } }])
    expect(fetched.shellRequestedWorkspaceId).toBeNull()

    calls = []
    const loaderData = { shell, csrf: 'csrf-1', locale: 'en', shellRequestedWorkspaceId: null }
    const reused = await beforeLoad(args('/account/ai', [previousMatch(loaderData)]))
    expect(calls).toEqual([])
    expect(reused.shell).toBe(shell)
    expect(reused.shellRequestedWorkspaceId).toBeNull()
  })

  test('signed-out cached shell is ignored and refreshed after sign-in', async () => {
    const shell = shellFor(1, 'es')
    nextShell = { shell, csrf: 'csrf-2', locale: 'es' }
    const signedOut = { shell: null, csrf: null, locale: 'en', shellRequestedWorkspaceId: 1 }

    const result = await beforeLoad(args('/', [previousMatch(signedOut)]))

    expect(calls).toEqual([{ data: { workspaceId: undefined } }])
    expect(result).toMatchObject({
      shell,
      csrf: 'csrf-2',
      locale: 'es',
      shellRequestedWorkspaceId: null,
      shellWorkspaceChanged: true,
    })
  })

  test('denied fallback shell is reused on same-workspace navigation', async () => {
    const fallback = shellFor(1)
    nextShell = { shell: fallback, csrf: 'csrf-1', locale: 'en' }
    const beforeSwitch = { shell: fallback, csrf: 'csrf-1', locale: 'en', shellRequestedWorkspaceId: 1 }
    const denied = await beforeLoad(args('/workspaces/999/clients', [previousMatch(beforeSwitch)]))
    expect(calls).toEqual([{ data: { workspaceId: 999 } }])
    expect(denied).toMatchObject({
      shell: fallback,
      csrf: 'csrf-1',
      shellRequestedWorkspaceId: 999,
      shellWorkspaceChanged: true,
    })

    calls = []
    const afterFallback = { shell: fallback, csrf: 'csrf-1', locale: 'en', shellRequestedWorkspaceId: 999 }
    const reused = await beforeLoad(args('/workspaces/999/clients', [previousMatch(afterFallback)]))
    expect(calls).toEqual([])
    expect(reused.shell).toBe(fallback)
  })

  test('signed-in cached shell is reused on same-workspace navigation', async () => {
    const shell = shellFor(1)
    const loaderData = { shell, csrf: 'csrf-1', locale: 'en', shellRequestedWorkspaceId: 1 }

    const result = await beforeLoad(args('/workspaces/1/clients', [previousMatch(loaderData)]))

    expect(calls).toEqual([])
    expect(result).toMatchObject({
      shell,
      csrf: 'csrf-1',
      shellRequestedWorkspaceId: 1,
      shellWorkspaceChanged: false,
    })
  })
}
