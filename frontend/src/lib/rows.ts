// A long list of conversations, drawn a window at a time (#328). Every row of a view is the same
// height, so which rows are in view follows from where the list is scrolled to; only those, and
// a few either side, are in the page.

/** Up to this many rows, the list is drawn whole. */
export const WHOLE = 500

/** How many rows are drawn beyond each edge of the view, so a quick scroll doesn't show a gap. */
export const OVERSCAN = 10

export interface View {
  /** How many rows the list has. */
  rows: number
  /** One row's height, top to top, in pixels; 0 before it is known. */
  rowHeight: number
  /** How far the scrolling pane is scrolled, and how tall it shows. */
  scrollTop: number
  viewHeight: number
  /** Where the list begins within the scrolling pane's content. */
  listTop: number
}

/** The rows to draw, from start up to, not including, end. */
export function windowOf(v: View, overscan = OVERSCAN): { start: number; end: number } {
  if (v.rows <= WHOLE) return { start: 0, end: v.rows }
  // Before a row has been measured, enough to fill a tall window and measure one.
  if (v.rowHeight <= 0) return { start: 0, end: Math.min(v.rows, 50) }
  const top = v.scrollTop - v.listTop
  const first = Math.floor(top / v.rowHeight)
  const last = Math.ceil((top + v.viewHeight) / v.rowHeight)
  const start = Math.min(Math.max(0, first - overscan), v.rows)
  const end = Math.min(v.rows, Math.max(start, last + overscan))
  return { start, end }
}

/**
 * Where to scroll the pane so that row `at` is in view, or null if it already is: the least
 * movement that shows it whole.
 */
export function reveal(v: View, at: number): number | null {
  if (v.rowHeight <= 0 || at < 0 || at >= v.rows) return null
  const top = v.listTop + at * v.rowHeight
  if (top < v.scrollTop) return top
  if (top + v.rowHeight > v.scrollTop + v.viewHeight) return top + v.rowHeight - v.viewHeight
  return null
}

const same = (a: unknown, b: unknown): boolean => {
  if (a === b) return true
  if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((x, i) => same(x, b[i]))
  return false
}

/**
 * The list read afresh, with each row that hasn't changed kept as the very object it was, so
 * that the page draws only what changed. The list given before is given back if nothing did.
 */
export function keepSame<T extends object>(before: readonly T[], fresh: readonly T[], key: (row: T) => string): T[] {
  const had = new Map(before.map((row) => [key(row), row]))
  let changed = before.length !== fresh.length
  const out = fresh.map((row, i) => {
    const old = had.get(key(row))
    const keep = old !== undefined && (Object.keys(row) as (keyof T)[]).every((k) => same(old[k], row[k])) && Object.keys(old).length === Object.keys(row).length
    const now = keep ? old : row
    if (now !== before[i]) changed = true
    return now
  })
  return changed ? out : (before as T[])
}
