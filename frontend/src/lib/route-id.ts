// Route id params arrive as strings; loaders/components previously repeated
// Number(...) + Number.isInteger(...) + > 0 at every site.
export function parseRouteId(param: string): number | null {
  const value = Number(param)
  return Number.isInteger(value) && value > 0 ? value : null
}

export function isValidRouteId(value: string | number): boolean {
  const parsed = typeof value === 'number' ? value : Number(value)
  return Number.isInteger(parsed) && parsed > 0
}
