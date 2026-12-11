import type { ZodTypeAny } from 'zod'

// catch+prefault: missing/invalid/non-string -> undefined (key always
// present, as manual validator; valid '' kept, invalid enum -> undefined).
export function catchPrefault<S extends ZodTypeAny>(schema: S) {
  return schema.optional().catch(undefined).prefault(undefined)
}
