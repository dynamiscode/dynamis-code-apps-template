import { afterAll, beforeEach, describe, expect, mock, test } from 'bun:test'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { join } from 'node:path'

if (process.env.SHELL_TEST_CHILD !== '1') {
  test('generated starter shell tests run in an isolated process', async () => {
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
process.env.GO_UI_API_URL = 'http://127.0.0.1:8080'
process.env.GO_UI_SERVICE_TOKEN = 'test-service-credential'
process.env.PUBLIC_ORIGIN = 'http://127.0.0.1:5173'

let cleared = 0
mock.module('@tanstack/react-start', () => ({
  createServerFn: () => {
    const chain = { validator: () => chain, handler: (fn) => fn }
    return chain
  },
}))
mock.module('@tanstack/react-start/server', () => ({
  getRequestHeader: () => undefined,
  getCookies: () => ({ session: 'session', csrf: 'csrf' }),
  setResponseHeader: () => undefined,
}))
mock.module('../../../internal/scaffold/starter/base/frontend/src/server/session', () => ({
  clearSessionCookies: () => { cleared++ },
}))

const starter = new URL('../../../internal/scaffold/starter/base/frontend/src/server/', import.meta.url)
const temporary = await mkdtemp(fileURLToPath(new URL('./.starter-shell-test-', import.meta.url)))
const source = await readFile(new URL('shell.ts', starter), 'utf8')
await writeFile(join(temporary, 'shell.ts'), source
  .replace("'./private-ui'", `'${new URL('private-ui.ts', starter).href}'`)
  .replace("'./session'", `'${new URL('session.ts', starter).href}'`))
const { loadShellContext } = await import(pathToFileURL(join(temporary, 'shell.ts')).href)
const originalFetch = globalThis.fetch
const shell = { user: {}, workspaces: [{ id: 1 }] }

beforeEach(() => { cleared = 0 })
afterAll(async () => { globalThis.fetch = originalFetch; await rm(temporary, { recursive: true, force: true }) })

describe('generated starter workspace shell', () => {
  test('a forbidden workspace falls back to the signed-in shell', async () => {
    const paths = []
    globalThis.fetch = async (url) => {
      paths.push(new URL(url).pathname + new URL(url).search)
      return paths.length === 1 ? new Response(null, { status: 403 }) : Response.json(shell)
    }
    expect(await loadShellContext({ data: { workspaceId: 999 } })).toEqual({ shell, csrf: 'csrf' })
    expect(paths).toEqual(['/_internal/ui/v1/shell-context?workspaceId=999', '/_internal/ui/v1/shell-context'])
    expect(cleared).toBe(0)
  })

  test('an expired fallback session clears cookies', async () => {
    let calls = 0
    globalThis.fetch = async () => new Response(null, { status: ++calls === 1 ? 403 : 401 })
    expect(await loadShellContext({ data: { workspaceId: 999 } })).toEqual({ shell: null, csrf: null })
    expect(calls).toBe(2)
    expect(cleared).toBe(1)
  })

  test('an unscoped forbidden response does not retry', async () => {
    let calls = 0
    globalThis.fetch = async () => { calls++; return new Response(null, { status: 403 }) }
    await expect(loadShellContext({ data: {} })).rejects.toThrow('Unable to load shell context')
    expect(calls).toBe(1)
    expect(cleared).toBe(0)
  })
})
}
