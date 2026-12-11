import { describe, expect, it } from 'vitest'
import { shortcut, typing } from './keys'

const press = (key: string, over: Partial<{ ctrlKey: boolean; altKey: boolean; metaKey: boolean; target: EventTarget | null; isComposing: boolean }> = {}) => ({
  key,
  ctrlKey: false,
  altKey: false,
  metaKey: false,
  target: { tagName: 'BODY' } as unknown as EventTarget,
  ...over,
})

describe('shortcut', () => {
  it('takes single keys', () => {
    expect(shortcut(press('j'))).toBe('j')
    expect(shortcut(press('#'))).toBe('#')
    expect(shortcut(press('U'))).toBe('U')
    expect(shortcut(press('Escape'))).toBe('Escape')
  })
  it('leaves the system and the browser theirs', () => {
    expect(shortcut(press('c', { ctrlKey: true }))).toBe('')
    expect(shortcut(press('c', { metaKey: true }))).toBe('')
    expect(shortcut(press('f', { altKey: true }))).toBe('')
    expect(shortcut(press('ArrowDown'))).toBe('')
    expect(shortcut(press('a', { isComposing: true }))).toBe('')
  })
  it("isn't taken while the user types", () => {
    const el = (o: object) => o as unknown as EventTarget
    for (const field of [el({ tagName: 'TEXTAREA' }), el({ tagName: 'SELECT' }), el({ tagName: 'INPUT', type: 'search' }), el({ tagName: 'INPUT' }), el({ tagName: 'DIV', isContentEditable: true })]) {
      expect(typing(field)).toBe(true)
      expect(shortcut(press('j', { target: field }))).toBe('')
    }
    expect(shortcut(press('j', { target: el({ tagName: 'INPUT', type: 'checkbox' }) }))).toBe('j')
    expect(shortcut(press('j', { target: el({ tagName: 'BUTTON' }) }))).toBe('j')
    expect(typing(null)).toBe(false)
  })
})
