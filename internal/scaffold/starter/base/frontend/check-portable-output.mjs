import { closeSync, openSync, readSync, readdirSync } from 'node:fs'
import { join } from 'node:path'

const directories = [process.argv[2] ?? '.output']
const header = Buffer.allocUnsafe(4)

while (directories.length) {
  const directory = directories.pop()
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) {
      directories.push(path)
      continue
    }
    if (!entry.isFile() || entry.name.endsWith('.node')) {
      throw new Error(`Non-portable frontend output: ${path}`)
    }
    const file = openSync(path, 'r')
    let count
    try {
      count = readSync(file, header, 0, header.length, 0)
    } finally {
      closeSync(file)
    }
    if (count === 4 && header[0] === 0x7f && header[1] === 0x45 && header[2] === 0x4c && header[3] === 0x46) {
      throw new Error(`Non-portable frontend output: ${path}`)
    }
  }
}
