import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'

const script = fileURLToPath(new URL('../check-portable-output.mjs', import.meta.url))

test('cross-platform output accepts portable files and rejects native files and links', (t) => {
  const root = mkdtempSync(join(tmpdir(), 'portable-output-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const nested = join(root, 'nested')
  mkdirSync(nested)
  writeFileSync(join(root, 'server.mjs'), 'export default 1')
  writeFileSync(join(nested, 'short'), 'x')
  const check = () => spawnSync(process.execPath, [script, root], { encoding: 'utf8' })
  assert.equal(check().status, 0)

  const executable = join(nested, 'executable')
  writeFileSync(executable, Buffer.from([0x7f, 0x45, 0x4c, 0x46, 0]))
  assert.notEqual(check().status, 0)
  rmSync(executable)

  const addon = join(nested, 'module.node')
  writeFileSync(addon, 'not elf')
  assert.notEqual(check().status, 0)
  rmSync(addon)

  symlinkSync('../server.mjs', join(nested, 'link'))
  assert.notEqual(check().status, 0)
})
