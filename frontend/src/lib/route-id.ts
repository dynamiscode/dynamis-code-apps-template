// Route id params arrive as strings; loaders/components previously repeated
// Number(...) + Number.isInteger(...) + > 0 at every site.
export function parseRouteId(param: string): number | null {
  const value = Number(param)
  return Number.isInteger(value) && value > 0 ? value : null
}

