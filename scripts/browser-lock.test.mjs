import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import test from 'node:test'
import { acquireBrowserLock, browserStackStatus } from './browser-lock.mjs'

function lockDirectory(t) {
  const directory = mkdtempSync(path.join(tmpdir(), 'browser-lock-test-'))
  t.after(() => rmSync(directory, { recursive: true, force: true }))
  return directory
}

test('status identifies the active fixture without disclosing its lock token', (t) => {
  const directory = lockDirectory(t)
  assert.equal(browserStackStatus(directory).state, 'idle')
  const release = acquireBrowserLock('fixture', { directory, worktree: '/project', port: 5555 })
  const { startedAt, ...status } = browserStackStatus(directory)
  assert.ok(startedAt)
  assert.deepEqual(status, { state: 'active', label: 'fixture', pid: process.pid, worktree: '/project', port: 5555 })
  release()
  assert.equal(browserStackStatus(directory).state, 'idle')
})

test('browser lock rejects a second stack while the owner is alive', (t) => {
  const directory = lockDirectory(t)
  const release = acquireBrowserLock('table-browser-fixture', { directory })
  assert.throws(
    () => acquireBrowserLock('browser-regression', { directory }),
    /Browser stack already in use \(table-browser-fixture, pid \d+\)/,
  )
  release()
  release()
  const next = acquireBrowserLock('browser-regression', { directory })
  next()
})

test('browser lock reclaims a lock left by a dead process', (t) => {
  const directory = lockDirectory(t)
  writeFileSync(path.join(directory, 'dynamis-browser-stack.lock'), JSON.stringify({ pid: 2147483647, label: 'dead', token: 'old' }))
  const release = acquireBrowserLock('table-browser-fixture', { directory })
  assert.match(readFileSync(path.join(directory, 'dynamis-browser-stack.lock'), 'utf8'), new RegExp(`"pid":${process.pid}`))
  release()
  assert.equal(existsSync(path.join(directory, 'dynamis-browser-stack.lock')), false)
})

test('browser lock reports an unreadable lock instead of stealing it', (t) => {
  const directory = lockDirectory(t)
  const lockPath = path.join(directory, 'dynamis-browser-stack.lock')
  writeFileSync(lockPath, 'not json')
  assert.throws(() => acquireBrowserLock('table-browser-fixture', { directory }), /Browser lock is busy or unreadable/)
  assert.equal(readFileSync(lockPath, 'utf8'), 'not json')
})

test('browser lock release leaves a replaced lock alone', (t) => {
  const directory = lockDirectory(t)
  const lockPath = path.join(directory, 'dynamis-browser-stack.lock')
  const release = acquireBrowserLock('table-browser-fixture', { directory })
  writeFileSync(lockPath, JSON.stringify({ pid: process.pid, label: 'replacement', token: 'different' }))
  release()
  assert.equal(existsSync(lockPath), true)
})
