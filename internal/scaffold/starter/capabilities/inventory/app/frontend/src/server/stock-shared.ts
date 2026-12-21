import { readProblem } from './private-ui'
import type { Problem } from './private-ui-types'

export type FlowLocale = 'en' | 'es'

export const text = (locale: FlowLocale, en: string, es: string) => locale === 'es' ? es : en

export function validDate(value: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(`${value}T00:00:00Z`)) && new Date(`${value}T00:00:00Z`).toISOString().slice(0, 10) === value
}

export function formatMinor(minor: string, decimals: number): string | null {
  if (!/^-?\d+$/.test(minor) || !Number.isSafeInteger(decimals) || decimals < 0 || decimals > 18) return null
  const negative = minor.startsWith('-')
  const digits = (negative ? minor.slice(1) : minor).padStart(decimals + 1, '0')
  const whole = decimals ? digits.slice(0, -decimals) : digits
  const fraction = decimals ? `.${digits.slice(-decimals)}` : ''
  return `${negative ? '-' : ''}${whole}${fraction}`
}

export function integerMinor(value: string, decimals: number): bigint | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(value.trim())
  if (!match || (match[2]?.length ?? 0) > decimals) return null
  return BigInt(match[1]) * 10n ** BigInt(decimals) + BigInt((match[2] ?? '').padEnd(decimals, '0') || '0')
}

export async function responseProblem(response: Response): Promise<Problem | null> {
  const problem = await readProblem(response).catch(() => undefined)
  if (problem) return problem
  const body: unknown = await response.json().catch(() => null)
  return body && typeof body === 'object' ? body as Problem : null
}
