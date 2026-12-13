import { describe, expect, it } from 'vitest'
import { ENTRIES, SECTIONS, find } from './sections'

describe('find', () => {
  it('finds nothing for nothing typed', () => {
    expect(find('')).toEqual([])
    expect(find('   ')).toEqual([])
  })

  it('finds a setting by a word of its name, whatever its case', () => {
    expect(find('TIME ZONE').map((e) => e.row)).toEqual(['set-zone'])
  })

  it('needs every word typed', () => {
    expect(find('zone filters')).toEqual([])
  })

  it('finds by the section and the hint too, after those found by name', () => {
    const found = find('undo')
    expect(found.map((e) => e.row)).toContain('set-hold')
    const sending = find('sending')
    expect(sending.length).toBeGreaterThan(0)
    expect(sending.every((e) => e.section === 'sending')).toBe(true)
  })

  it('puts a match by name before one by hint', () => {
    const found = find('templates')
    expect(found[0].name).toBe('Templates')
  })

  it('ignores accents', () => {
    expect(find('colour labels').length).toBe(1)
    expect(find('cólour LABELS').length).toBe(1)
  })
})

describe('the settings', () => {
  it('each sits in a section there is', () => {
    const ids = new Set(SECTIONS.map((s) => s.id))
    for (const e of ENTRIES) expect(ids.has(e.section)).toBe(true)
  })
})
