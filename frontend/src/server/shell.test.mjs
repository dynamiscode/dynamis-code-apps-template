import { afterAll, beforeEach, describe, expect, mock, test } from 'bun:test'

if (process.env.SHELL_TEST_CHILD !== '1') {
  test('workspace shell tests run in an isolated process', async () => {
    const child = Bun.spawn([process.execPath, 'test', import.meta.path], {
      env: { ...process.env, SHELL_TEST_CHILD: '1' },
      stdout: 'pipe',
      stderr: 'pipe',
    })
    const [exitCode, stdout, stderr] = await Promise.all([
      child.exited, new Response(child.stdout).text(), new Response(child.stderr).text(),
    ])
    if (exitCode !== 0) throw new Error(`${stdout}\n${stderr}`)
  })
} else {
process.env.PRIVATE_UI_API_URL = 'http://127.0.0.1:8080'
process.env.PRIVATE_UI_SERVICE_CREDENTIAL = 'test-service-credential'
process.env.PUBLIC_ORIGIN = 'http://127.0.0.1:5173'

let cleared = 0
mock.module('@tanstack/react-start', () => ({
  createMiddleware: () => ({ server: () => ({}) }),
  createServerFn: () => {
    const chain = { middleware: () => chain, validator: () => chain, handler: (fn) => fn }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getRequestHeader: () => 'en',
  getCookies: () => ({}),
  setResponseHeader: () => undefined,
}))
mock.module('./session', () => ({ clearSessionCookies: () => { cleared++ } }))

const { loadShellContext } = await import('./shell.ts')
const originalFetch = globalThis.fetch
const context = { session: 'session', csrfCookie: 'csrf', origin: undefined, requestId: undefined }
const shell = { user: { locale: 'es' }, workspaces: [{ id: 1 }], currentWorkspaceId: 1 }

beforeEach(() => { cleared = 0 })
afterAll(() => { globalThis.fetch = originalFetch })

describe('workspace shell loading', () => {
  test('a forbidden workspace preserves the signed-in shell without clearing cookies', async () => {
    const paths = []
    globalThis.fetch = async (url) => {
      paths.push(new URL(url).pathname + new URL(url).search)
      return paths.length === 1 ? new Response(null, { status: 403 }) : Response.json(shell)
    }
    expect(await loadShellContext({ data: { workspaceId: 999 }, context })).toEqual({ shell, csrf: 'csrf', locale: 'es' })
    expect(paths).toEqual(['/_internal/ui/v1/shell-context?workspaceId=999', '/_internal/ui/v1/shell-context'])
    expect(cleared).toBe(0)
  })

  test('an expired session clears cookies instead of retrying', async () => {
    let calls = 0
    globalThis.fetch = async () => { calls++; return new Response(null, { status: 401 }) }
    expect(await loadShellContext({ data: { workspaceId: 999 }, context })).toEqual({ shell: null, csrf: null, locale: 'en' })
    expect(calls).toBe(1)
    expect(cleared).toBe(1)
  })

  test('an expired session on the fallback clears cookies', async () => {
    let calls = 0
    globalThis.fetch = async () => new Response(null, { status: ++calls === 1 ? 403 : 401 })
    expect(await loadShellContext({ data: { workspaceId: 999 }, context })).toEqual({ shell: null, csrf: null, locale: 'en' })
    expect(calls).toBe(2)
    expect(cleared).toBe(1)
  })

  test('unexpected errors do not become sign-out or retry', async () => {
    let calls = 0
    globalThis.fetch = async () => { calls++; return new Response(null, { status: 500 }) }
    await expect(loadShellContext({ data: { workspaceId: 999 }, context })).rejects.toThrow('Unable to load shell context')
    expect(calls).toBe(1)
    expect(cleared).toBe(0)
  })
})
}
