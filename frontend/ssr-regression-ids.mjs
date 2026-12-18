import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'

const baseAlphabet = '23456789abcdefghjkmnpqrstuvwxyz'
const mask64 = (1n << 64n) - 1n

function hashToUint64(value) {
  return createHash('sha256').update(value, 'utf8').digest().readBigUInt64BE(0)
}

function splitmixShuffle(input, key) {
  const chars = [...input]
  let state = key
  for (let i = chars.length - 1; i > 0; i--) {
    state = (state + 0x9e3779b97f4a7c15n) & mask64
    let z = state
    z = ((z ^ (z >> 30n)) * 0xbf58476d1ce4e5b9n) & mask64
    z = ((z ^ (z >> 27n)) * 0x94d049bb133111ebn) & mask64
    z ^= z >> 31n
    const j = Number(z % BigInt(i + 1))
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars.join('')
}

function sqidsShuffle(chars) {
  const shuffled = [...chars]
  for (let i = 0, j = shuffled.length - 1; j > 0; i++, j--) {
    const r = (i * j + shuffled[i].codePointAt(0) + shuffled[j].codePointAt(0)) % shuffled.length
    ;[shuffled[i], shuffled[r]] = [shuffled[r], shuffled[i]]
  }
  return shuffled
}

function toID(value, alphabet) {
  const chars = [...alphabet]
  const count = BigInt(chars.length)
  let result = value
  let id = ''
  do {
    id = chars[Number(result % count)] + id
    result /= count
  } while (result > 0n)
  return id
}

export function encodeKey(code, key) {
  const sqidsAlphabet = sqidsShuffle(splitmixShuffle(baseAlphabet, hashToUint64(code)))
  const value = BigInt(key)
  const length = sqidsAlphabet.length
  const offset = (1 + sqidsAlphabet[Number(value % BigInt(length))].codePointAt(0)) % length
  const rotated = [...sqidsAlphabet.slice(offset), ...sqidsAlphabet.slice(0, offset)]
  const prefix = rotated[0]
  let alphabet = rotated.reverse()
  let id = prefix + toID(value, alphabet.slice(1).join(''))
  if (id.length < 4) {
    id += alphabet[0]
    while (4 - id.length > 0) {
      alphabet = sqidsShuffle(alphabet)
      id += alphabet.slice(0, Math.min(4 - id.length, alphabet.length)).join('')
    }
  }
  return id
}

// Fixed vectors from Go internal/platform/id.EncodeKey; drift fails every
// browser test that imports this module.
const codecVectors = {
  client: [[1n, 'hdsy'], [42n, 'ujv3'], [1099511627776n, 'hd8gjxfwe7'], [9007199254740993n, 'dvztabvdsb79']],
  scheduling_booking: [[1n, 'dwac'], [42n, 'dwta'], [1099511627776n, 'dwjqvshmtg'], [9007199254740993n, 'tdfw8vdtcvyr']],
  catalog_entry: [[1n, 'q45d'], [42n, 'h92g'], [1099511627776n, 'q4yfujgm63'], [9007199254740993n, 'ey6k3qye4qbf']],
  review_case: [[1n, 'pnt3'], [42n, 'ehu2'], [1099511627776n, 'pnfz8kvycu'], [9007199254740993n, 'uemhpkeu4kas']],
  client_timeline_entry: [[1n, 'bfhw'], [42n, 'z97n'], [1099511627776n, 'bfp72ugnwr'], [9007199254740993n, 'g7cues7gpsk8']],
  workspace: [[1n, 'njuz'], [42n, 'muyr'], [1099511627776n, 'nja5qvbfpc'], [9007199254740993n, 'fps856pfh6yk']],
  finance_account: [[1n, 'wzj3'], [42n, '3mkh'], [1099511627776n, 'wzqasb2k3x'], [9007199254740993n, 's4xfqg4sdg23']],
  finance_movement: [[1n, 'tp27'], [42n, 'hekw'], [1099511627776n, 'tpa7quvf5b'], [9007199254740993n, 'f5w6735fn3sz']],
  supplier: [[1n, 'cqd4'], [42n, '7vzu'], [1099511627776n, 'cq4gy3nhxz'], [9007199254740993n, 'p8futb8pxbcr']],
}

for (const [code, vectors] of Object.entries(codecVectors)) {
  for (const [key, expected] of vectors) {
    assert.equal(encodeKey(code, key), expected, `short ID codec drifted from Go for ${code}/${key}`)
  }
}
