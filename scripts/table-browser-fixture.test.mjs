import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, unlinkSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import { DatabaseSync } from 'node:sqlite'
import path from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')

test('fixture cleans up after a service fails to spawn', () => {
  const temp = mkdtempSync(path.join(os.tmpdir(), 'fixture-test-'))
  try {
    const project = path.join(temp, 'project')
    const bin = path.join(temp, 'bin')
    const work = path.join(temp, 'work')
    mkdirSync(path.join(project, 'scripts'), { recursive: true })
    mkdirSync(path.join(project, 'frontend'))
    mkdirSync(bin)
    mkdirSync(work)
    copyFileSync(path.join(root, 'scripts/table-browser-fixture.mjs'), path.join(project, 'scripts/table-browser-fixture.mjs'))
    copyFileSync(path.join(root, 'scripts/browser-lock.mjs'), path.join(project, 'scripts/browser-lock.mjs'))
    const pidFile = path.join(temp, 'backend.pid')
    const credentialFile = path.join(temp, 'credential')
    const server = path.join(temp, 'server')
    writeFileSync(server, `#!/bin/sh\nexec ${JSON.stringify(process.execPath)} -e ${JSON.stringify(`const http = require('node:http'); const fs = require('node:fs'); fs.writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); fs.writeFileSync(${JSON.stringify(credentialFile)}, process.env.PRIVATE_UI_SERVICE_CREDENTIAL); const [host, port] = process.env.HTTP_ADDRESS.split(':'); http.createServer((req, res) => res.end('ok')).listen(Number(port), host);`)}\n`)
    chmodSync(server, 0o755)
    const go = path.join(bin, 'go')
    writeFileSync(go, `#!/bin/sh\nif [ "$1" = build ]; then cp ${JSON.stringify(server)} "$3"; else echo '{"workspaceId":1}'; fi\n`)
    chmodSync(go, 0o755)
    const result = spawnSync(process.execPath, [path.join(project, 'scripts/table-browser-fixture.mjs')], {
      env: { PATH: `${bin}:/usr/bin:/bin`, HOME: temp, TMPDIR: work }, encoding: 'utf8', timeout: 8000,
    })
    assert.equal(result.error, undefined, `fixture failed to exit: ${result.error}`)
    assert.equal(result.status, 1, result.stderr)
    assert.match(result.stderr, /ENOENT/)
    assert.deepEqual(readdirSync(work), [])
    assert.ok(existsSync(pidFile), result.stderr)
    const credential = readFileSync(credentialFile, 'utf8')
    assert.match(credential, /^[a-f0-9]{64}$/)
    assert.equal((result.stdout + result.stderr).includes(credential), false)
    const pid = Number(readFileSync(pidFile, 'utf8'))
    assert.throws(() => process.kill(pid, 0), { code: 'ESRCH' })
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
})

test('fixture removes its work directory when the build command is missing', () => {
  const temp = mkdtempSync(path.join(os.tmpdir(), 'fixture-build-test-'))
  try {
    const project = path.join(temp, 'project')
    const work = path.join(temp, 'work')
    mkdirSync(path.join(project, 'scripts'), { recursive: true })
    mkdirSync(work)
    copyFileSync(path.join(root, 'scripts/table-browser-fixture.mjs'), path.join(project, 'scripts/table-browser-fixture.mjs'))
    copyFileSync(path.join(root, 'scripts/browser-lock.mjs'), path.join(project, 'scripts/browser-lock.mjs'))
    const result = spawnSync(process.execPath, [path.join(project, 'scripts/table-browser-fixture.mjs')], {
      env: { PATH: temp, HOME: temp, TMPDIR: work }, encoding: 'utf8', timeout: 5000,
    })
    assert.equal(result.error, undefined, String(result.error))
    assert.equal(result.status, 1, result.stderr)
    assert.match(result.stderr, /go failed:.*ENOENT/)
    assert.deepEqual(readdirSync(work), [])
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
})

test('seeder refuses existing databases and SQLite URI paths', () => {
  const temp = mkdtempSync(path.join(os.tmpdir(), 'seed-test-'))
  try {
    const binary = path.join(temp, 'seed')
    const build = spawnSync('go', ['build', '-o', binary, './scripts/table-browser-fixture.go'], { cwd: root, encoding: 'utf8', timeout: 60000 })
    assert.equal(build.status, 0, build.stderr || String(build.error))
    const existing = path.join(temp, 'existing.db')
    writeFileSync(existing, 'untouched')
    const link = path.join(temp, 'dangling.db')
    symlinkSync(path.join(temp, 'missing.db'), link)
    for (const db of [existing, `file:${existing}`, `file:${existing}?mode=rwc`, link, 'relative.db']) {
      const result = spawnSync(binary, [], { env: { ...process.env, SQLITE_PATH: db, STORAGE_LOCAL_PATH: path.join(temp, 'storage') }, encoding: 'utf8', timeout: 5000 })
      assert.equal(result.status, 1, `${db}: ${result.stderr}`)
      assert.match(result.stderr, /fixture database/)
      assert.equal(readFileSync(existing, 'utf8'), 'untouched')
      assert.equal(existsSync(path.join(temp, 'storage')), false)
    }
    const fresh = path.join(temp, 'fresh.db')
    const storage = path.join(temp, 'storage')
    mkdirSync(storage)
    for (const target of [storage, 'relative-storage']) {
      const blocked = spawnSync(binary, [], { env: { ...process.env, SQLITE_PATH: fresh, STORAGE_LOCAL_PATH: target }, encoding: 'utf8', timeout: 5000 })
      assert.equal(blocked.status, 1)
      assert.match(blocked.stderr, /fixture storage/)
      assert.equal(existsSync(fresh), false)
    }
    rmSync(storage, { recursive: true })
    symlinkSync(path.join(temp, 'missing-storage'), storage)
    const linked = spawnSync(binary, [], { env: { ...process.env, SQLITE_PATH: fresh, STORAGE_LOCAL_PATH: storage }, encoding: 'utf8', timeout: 5000 })
    assert.equal(linked.status, 1)
    assert.match(linked.stderr, /fixture storage/)
    assert.equal(existsSync(fresh), false)
    unlinkSync(storage)
    const seeded = spawnSync(binary, [], { env: { ...process.env, SQLITE_PATH: fresh, STORAGE_LOCAL_PATH: storage }, encoding: 'utf8', timeout: 20000 })
    assert.equal(seeded.status, 0, seeded.stderr || String(seeded.error))
    assert.ok(JSON.parse(seeded.stdout).workspaceId > 0)
    assert.equal(existsSync(fresh), true)
    assert.equal(existsSync(storage), true)

    const money = path.join(temp, 'money.db')
    const populated = spawnSync(binary, [], {
      env: { ...process.env, MONEY_FIXTURE: '1', SQLITE_PATH: money, STORAGE_LOCAL_PATH: path.join(temp, 'money-files') },
      encoding: 'utf8', timeout: 20000,
    })
    assert.equal(populated.status, 0, populated.stderr || String(populated.error))
    const db = new DatabaseSync(money, { readOnly: true })
    try {
      assert.equal(db.prepare("SELECT amount_minor FROM finance_receivables WHERE due_on = '2024-02-01'").get().amount_minor, 12500)
      assert.equal(db.prepare(`SELECT p.amount_minor - sum(t.amount_minor) AS remaining
        FROM finance_payables p JOIN finance_payable_payments t ON t.payable_id = p.id
        WHERE p.document_number = 'PARTIAL-1' GROUP BY p.id`).get().remaining, 7500)
      assert.equal(db.prepare('SELECT principal_minor FROM finance_debt_installments').get().principal_minor, 10000)
      assert.equal(db.prepare("SELECT opening_amount_minor FROM finance_cards WHERE currency = 'EUR'").get().opening_amount_minor, 6000)
      assert.equal(db.prepare("SELECT count(*) AS n FROM workspace_role_assignments WHERE role_id = 'table-restricted'").get().n, 1)
    } finally {
      db.close()
    }
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
})
