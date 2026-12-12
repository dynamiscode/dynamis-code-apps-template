import { describe, expect, test } from 'bun:test'
import { loadPrivateGet } from './private-ui.ts'

const problem = (status, code, detail) =>
  new Response(JSON.stringify({ title: 'Problem', status, code, detail }), {
    status,
    headers: { 'content-type': 'application/problem+json' },
  })
const ok = (data) =>
  new Response(JSON.stringify(data), { status: 200, headers: { 'content-type': 'application/json' } })
const plain = (status) => new Response(null, { status })

const load = (response, options = {}) =>
  loadPrivateGet(async () => response, {
    onUnauthorized: () => undefined,
    errorMessage: 'fallback failure',
    ...options,
  })

describe('loadPrivateGet default table (no mapStatus)', () => {
  test('401 clears via callback and reports signed-out', async () => {
    let cleared = 0
    const result = await load(plain(401), { onUnauthorized: () => cleared++ })
    expect(result).toEqual({ status: 'signed-out' })
    expect(cleared).toBe(1)
  })

  test('deniedStatuses and mapNotFound still apply', async () => {
    expect(await load(problem(403, 'forbidden', 'no'), { deniedStatuses: [403] })).toEqual({
      status: 'denied',
    })
    expect(await load(plain(404), { mapNotFound: true })).toEqual({ status: 'not-found' })
  })

  test('other non-OK throws problem detail, else the fallback message', async () => {
    await expect(load(problem(500, 'boom', 'detail here'))).rejects.toThrow('detail here')
    await expect(load(plain(500))).rejects.toThrow('fallback failure')
  })

  test('ok returns the JSON data', async () => {
    expect(await load(ok({ id: 7 }))).toEqual({ status: 'ok', data: { id: 7 } })
  })
})

describe('loadPrivateGet mapStatus override', () => {
  test('401 still wins and mapStatus is not consulted', async () => {
    let mapped = 0
    const result = await load(plain(401), {
      mapStatus: () => {
        mapped++
        return { status: 'unavailable' }
      },
    })
    expect(result).toEqual({ status: 'signed-out' })
    expect(mapped).toBe(0)
  })

  test('status-only mappings: 404 unavailable and 400 invalid, bare or object discriminant', async () => {
    const byStatus = (status) =>
      status === 404 ? { status: 'unavailable' } : status === 400 ? 'invalid' : null
    expect(await load(plain(404), { mapStatus: byStatus })).toEqual({ status: 'unavailable' })
    expect(await load(plain(400), { mapStatus: byStatus })).toEqual({ status: 'invalid' })
  })

  test('403 code variants carry the code-derived payload', async () => {
    const byCode = (status, problem) =>
      status === 403
        ? { status: 'denied', reason: problem?.code === 'mfa-required' ? 'mfa-required' : 'forbidden' }
        : null
    expect(await load(problem(403, 'mfa-required', 'mfa'), { mapStatus: byCode })).toEqual({
      status: 'denied',
      reason: 'mfa-required',
    })
    expect(await load(problem(403, 'other', 'no'), { mapStatus: byCode })).toEqual({
      status: 'denied',
      reason: 'forbidden',
    })
    // Non-problem 403 body: problem is undefined, variant still maps.
    expect(await load(plain(403), { mapStatus: byCode })).toEqual({
      status: 'denied',
      reason: 'forbidden',
    })
  })

  test('409 code variant maps only its code; other codes fall through to the throw', async () => {
    const deletion = (status, problem) =>
      status === 409 && problem?.code === 'workspace-deletion-root' ? { status: 'blocked' } : null
    expect(await load(problem(409, 'workspace-deletion-root', 'root'), { mapStatus: deletion })).toEqual({
      status: 'blocked',
    })
    await expect(load(problem(409, 'workspace-deletion-changed', 'changed'), { mapStatus: deletion })).rejects.toThrow(
      'changed',
    )
  })

  test('null falls through to the default denied table, then the throw', async () => {
    const unavailableOnly = (status) => (status === 404 ? { status: 'unavailable' } : null)
    expect(
      await load(problem(403, 'forbidden', 'no'), { deniedStatuses: [403], mapStatus: unavailableOnly }),
    ).toEqual({ status: 'denied' })
    expect(
      await load(problem(403, 'mfa-required', 'mfa first'), {
        mapStatus: (status, problem) =>
          status === 403 && problem?.code === 'mfa-required' ? { status: 'mfa-required' } : null,
      }),
    ).toEqual({ status: 'mfa-required' })
    await expect(
      load(problem(403, 'other', 'plain denied'), {
        mapStatus: (status, problem) =>
          status === 403 && problem?.code === 'mfa-required' ? { status: 'mfa-required' } : null,
      }),
    ).rejects.toThrow('plain denied')
  })

  test('malformed problem body still maps by status; unmapped fallthrough rethrows the parse error', async () => {
    const malformed = () =>
      new Response('{not json', { status: 404, headers: { 'content-type': 'application/problem+json' } })
    const unavailableOnly = (status) => (status === 404 ? { status: 'unavailable' } : null)
    expect(await load(malformed(), { mapStatus: unavailableOnly })).toEqual({ status: 'unavailable' })
    await expect(load(malformed(), { mapStatus: () => null })).rejects.toThrow()
  })

  test('malformed body: 403-only parseError guard rethrows on 403 but 400 still maps by status', async () => {
    const malformed = (status) =>
      new Response('{not json', { status, headers: { 'content-type': 'application/problem+json' } })
    // preset-apply-style mapper: only 403 derives from problem.code.
    const presetApply = (status, problem, parseError) => {
      if (status === 403 && parseError) throw parseError
      return status === 403
        ? { status: problem?.code === 'target-invalid' ? 'invalid-target' : 'denied' }
        : status === 400
          ? { status: 'invalid-target' }
          : null
    }
    await expect(load(malformed(403), { mapStatus: presetApply })).rejects.toThrow()
    expect(await load(malformed(400), { mapStatus: presetApply })).toEqual({ status: 'invalid-target' })
    // Well-formed bodies still map by code / status.
    expect(await load(problem(403, 'target-invalid', 'bad target'), { mapStatus: presetApply })).toEqual({
      status: 'invalid-target',
    })
    expect(await load(problem(403, 'other', 'no'), { mapStatus: presetApply })).toEqual({ status: 'denied' })
    // A mapper without the guard still maps a malformed 403 by status.
    const byCode = (status, problem) =>
      status === 403
        ? { status: 'denied', reason: problem?.code === 'mfa-required' ? 'mfa-required' : 'forbidden' }
        : null
    expect(await load(malformed(403), { mapStatus: byCode })).toEqual({ status: 'denied', reason: 'forbidden' })
  })

  test('ok bypasses mapStatus entirely', async () => {
    let mapped = 0
    const result = await load(ok({ id: 1 }), {
      mapStatus: () => {
        mapped++
        return { status: 'unavailable' }
      },
    })
    expect(result).toEqual({ status: 'ok', data: { id: 1 } })
    expect(mapped).toBe(0)
  })
})
