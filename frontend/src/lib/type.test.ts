import { describe, expect, it } from 'vitest'
import { fontFamily, fontName, okFont, okMessageText, okZoom } from './type'

describe('fonts', () => {
  it("asks for none of its own for the theme's", () => {
    expect(fontFamily('theme')).toBeNull()
  })

  it('asks for one offered by its families', () => {
    expect(fontFamily('inter')).toContain("'Inter Variable'")
    expect(fontName('mono')).toBe('JetBrains Mono')
  })

  it('asks for another by its name, quoted', () => {
    expect(okFont('Comic Neue')).toBe(true)
    expect(fontFamily('Comic Neue')).toBe("'Comic Neue', system-ui, sans-serif")
    expect(fontName('Comic Neue')).toBe('Comic Neue')
  })

  it("won't take a name that would break out of its quotes", () => {
    for (const bad of ["x', serif; color: red", 'a"b', 'a;b', '', ' lead', 'a'.repeat(65), 'url(x)']) {
      expect(okFont(bad)).toBe(false)
      expect(fontFamily(bad)).toBeNull()
    }
  })
})

describe('sizes', () => {
  it('takes zoom in steps of five, from 80 to 150', () => {
    expect([80, 100, 135, 150].every(okZoom)).toBe(true)
    expect([75, 101, 155, Number.NaN].some(okZoom)).toBe(false)
  })

  it('takes message text from 12 to 24 pixels', () => {
    expect([12, 16, 24].every(okMessageText)).toBe(true)
    expect([11, 16.5, 25].some(okMessageText)).toBe(false)
  })
})
