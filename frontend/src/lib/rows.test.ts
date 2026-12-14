import { describe, expect, it } from 'vitest'
import { WHOLE, keepSame, reveal, windowOf } from './rows'

const view = { rows: 10_000, rowHeight: 60, scrollTop: 0, viewHeight: 600, listTop: 100 }

describe('windowOf', () => {
  it('draws a short list whole', () => {
    expect(windowOf({ ...view, rows: WHOLE })).toEqual({ start: 0, end: WHOLE })
  })

  it('draws enough to measure a row before one is measured', () => {
    expect(windowOf({ ...view, rowHeight: 0 })).toEqual({ start: 0, end: 50 })
  })

  it('draws the rows in view, and a few either side', () => {
    // Scrolled to the top, the list starts 100 px down: 500 px of it, rows 0 to 8, in view.
    expect(windowOf(view, 5)).toEqual({ start: 0, end: 14 })
    // 1,000 rows down: rows 1,000 to 1,010.
    expect(windowOf({ ...view, scrollTop: 100 + 60_000 }, 5)).toEqual({ start: 995, end: 1015 })
  })

  it('stops at the ends', () => {
    expect(windowOf({ ...view, scrollTop: 100 + 60 * 9_998 }, 5)).toEqual({ start: 9_993, end: 10_000 })
    expect(windowOf({ ...view, scrollTop: 10_000_000 }, 5)).toEqual({ start: 10_000, end: 10_000 })
  })
})

describe('reveal', () => {
  const at = { ...view, scrollTop: 100 + 60 * 100 } // rows 100 to 109 in view

  it('leaves a row in view where it is', () => {
    expect(reveal(at, 100)).toBeNull()
    expect(reveal(at, 109)).toBeNull()
  })

  it('scrolls the least that shows a row whole', () => {
    expect(reveal(at, 99)).toBe(100 + 60 * 99)
    expect(reveal(at, 110)).toBe(100 + 60 * 111 - 600)
  })

  it("doesn't scroll for a row that isn't there, or before a row is measured", () => {
    expect(reveal(at, -1)).toBeNull()
    expect(reveal(at, 10_000)).toBeNull()
    expect(reveal({ ...at, rowHeight: 0 }, 5)).toBeNull()
  })
})

describe('keepSame', () => {
  const key = (r: { id: string }) => r.id
  const row = (id: string, subject: string, from = ['A']) => ({ id, subject, from })

  it('gives the same list back when nothing changed', () => {
    const before = [row('a', 'One'), row('b', 'Two')]
    expect(keepSame(before, [row('a', 'One'), row('b', 'Two')], key)).toBe(before)
  })

  it('keeps each unchanged row, and takes the changed and the new', () => {
    const before = [row('a', 'One'), row('b', 'Two')]
    const fresh = [row('c', 'Three'), row('a', 'One'), row('b', 'Two, again')]
    const got = keepSame(before, fresh, key)
    expect(got).not.toBe(before)
    expect(got[0]).toBe(fresh[0])
    expect(got[1]).toBe(before[0])
    expect(got[2]).toBe(fresh[2])
  })

  it('sees a change inside a list, and a row gone', () => {
    const before = [row('a', 'One', ['A']), row('b', 'Two')]
    const got = keepSame(before, [row('a', 'One', ['A', 'B'])], key)
    expect(got).toHaveLength(1)
    expect(got[0].from).toEqual(['A', 'B'])
  })

  it('sees rows that changed places', () => {
    const before = [row('a', 'One'), row('b', 'Two')]
    const got = keepSame(before, [row('b', 'Two'), row('a', 'One')], key)
    expect(got).not.toBe(before)
    expect(got).toEqual([before[1], before[0]])
  })
})
