import { execFileSync } from 'node:child_process'
import { mkdtemp, mkdir, readFile, rm, copyFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const args = process.argv.slice(2)
if (args.length > 1 || (args.length === 1 && args[0] !== '--update')) {
  console.error('Usage: node .storybook/visual.mjs [--update]')
  process.exit(1)
}
if (process.platform !== 'linux' || process.arch !== 'x64') {
  console.error('Visual baselines require linux/amd64 and mcr.microsoft.com/playwright:v1.66.0-noble')
  process.exit(1)
}

const directory = dirname(fileURLToPath(import.meta.url))
const baselineDirectory = join(directory, 'visual-baselines')
const cases = [
  { id: 'components-button--primary' },
  { id: 'components-input--invalid' },
  { id: 'components-dialog--default', options: ['--viewport', '--click', 'View project details'] },
]
const temporary = await mkdtemp(join(tmpdir(), 'storybook-visual-'))
try {
  if (args[0] === '--update') await mkdir(baselineDirectory, { recursive: true })
  let failed = false
  for (const { id, options = [] } of cases) {
    const actual = join(temporary, `${id}.png`)
    const baseline = join(baselineDirectory, `${id}.png`)
    execFileSync(process.execPath, [join(directory, 'screenshot.mjs'), id, actual, ...options], { stdio: 'inherit' })
    if (args[0] === '--update') {
      await copyFile(actual, baseline)
      console.log(`Updated ${baseline}`)
      continue
    }
    let expected
    try {
      expected = await readFile(baseline)
    } catch (error) {
      if (error.code !== 'ENOENT') throw error
      console.error(`Missing baseline: ${baseline}`)
      failed = true
      continue
    }
    if (!expected.equals(await readFile(actual))) {
      console.error(`Visual mismatch: ${id}`)
      failed = true
    } else console.log(`Visual match: ${id}`)
  }
  if (failed) process.exitCode = 1
} finally {
  await rm(temporary, { recursive: true, force: true })
}
