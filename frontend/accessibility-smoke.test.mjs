import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { copyFileSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const dir = mkdtempSync(join(tmpdir(), 'accessibility-smoke-test-'))
copyFileSync(fileURLToPath(new URL('./accessibility-smoke.mjs', import.meta.url)), join(dir, 'accessibility-smoke.mjs'))
writeFileSync(join(dir, 'accessibility-origin-guard.mjs'), 'export async function guardOrigin() {}')
writeFileSync(join(dir, 'browser-smoke.mjs'), `
export async function launch() {
  return {
    browser: { close: async () => {} },
    context: {
      setDefaultNavigationTimeout() {},
    },
    page: { goto: async () => { throw new Error('browser reached') } },
  }
}
export async function signIn() {}
export async function waitForSignIn() {}
`)
after(() => rmSync(dir, { recursive: true, force: true }))

function run(base) {
  return spawnSync(process.execPath, [join(dir, 'accessibility-smoke.mjs')], {
    encoding: 'utf8',
    env: { PATH: process.env.PATH, A11Y_BASE_URL: base, A11Y_EMAIL: 'fixture@example.test', A11Y_PASSWORD: 'fixture-password' },
  })
}

test('accepts HTTPS and loopback HTTP origins', () => {
  for (const base of ['https://example.test', 'http://localhost:5173', 'http://127.0.0.1:5173', 'http://[::1]:5173']) {
    const result = run(base)
    assert.match(result.stderr, /browser reached/, base)
    assert.equal(result.stdout, '', base)
  }
})

test('rejects unsafe or invalid origins without exposing credentials', () => {
  for (const base of ['http://example.test', 'http://localhost.example.test', 'http://192.168.1.1', 'ftp://localhost', 'https://name:fixture-url-password@example.test', 'https://example.test/path', 'https://example.test/?token=fixture-url-token', 'not a URL']) {
    const result = run(base)
    assert.notEqual(result.status, 0, base)
    assert.match(result.stderr, /A11Y_BASE_URL must be an HTTPS origin or a localhost HTTP origin/)
    assert.equal(result.stdout, '')
    assert.doesNotMatch(result.stderr, /fixture-password|fixture-url-password|fixture-url-token/)
  }
})
