import { randomBytes } from 'node:crypto'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'

const LOCK_FILE = 'dynamis-browser-stack.lock'

function processAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false
  try {
    process.kill(pid, 0)
    return true
  } catch (error) {
    return error.code !== 'ESRCH'
  }
}

export function browserStackStatus(directory = tmpdir()) {
  let holder
  try {
    holder = JSON.parse(readFileSync(path.join(directory, LOCK_FILE), 'utf8'))
  } catch (error) {
    if (error.code === 'ENOENT') return { state: 'idle' }
    throw new Error('Browser lock is unreadable')
  }
  const { pid, label, startedAt, worktree, port } = holder
  return { state: processAlive(pid) ? 'active' : 'stale', pid, label, startedAt, worktree, port }
}

export function acquireBrowserLock(label, { directory = tmpdir(), worktree = process.cwd(), port } = {}) {
  mkdirSync(directory, { recursive: true })
  const lockPath = path.join(directory, LOCK_FILE)
  const token = randomBytes(16).toString('hex')
  const payload = JSON.stringify({
    pid: process.pid,
    worktree,
    port,
    label,
    token,
    startedAt: new Date().toISOString(),
  })

  for (let attempt = 0; attempt < 3; attempt++) {
    try {
      writeFileSync(lockPath, payload, { flag: 'wx' })
      let released = false
      return () => {
        if (released) return
        released = true
        try {
          const current = JSON.parse(readFileSync(lockPath, 'utf8'))
          if (current.token === token) rmSync(lockPath, { force: true })
        } catch {}
      }
    } catch (error) {
      if (error.code !== 'EEXIST') throw error
      let holder
      try {
        holder = JSON.parse(readFileSync(lockPath, 'utf8'))
      } catch {
        throw new Error(`Browser lock is busy or unreadable: ${lockPath}`)
      }
      if (processAlive(holder.pid)) {
        const owner = holder.label ? `${holder.label}, pid ${holder.pid}` : `pid ${holder.pid}`
        throw new Error(`Browser stack already in use (${owner}); stop it before starting another. Lock: ${lockPath}`)
      }
      rmSync(lockPath, { force: true })
    }
  }
  throw new Error(`Could not acquire browser lock: ${lockPath}`)
}
