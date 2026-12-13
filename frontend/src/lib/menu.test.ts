import { describe, expect, it } from 'vitest'
import { menuKey, tidy, type Entry } from './menu.svelte'

const item = (label: string): Entry => ({ label })

describe('tidy', () => {
  it('drops the lines a missing item leaves at either end, or two together', () => {
    expect(tidy([null, item('Open'), null, null, item('Star'), null])).toEqual([item('Open'), null, item('Star')])
  })
  it('keeps a menu with nothing in it empty, so none is shown', () => {
    expect(tidy([null, null])).toEqual([])
  })
})

describe('menuKey', () => {
  const key = (k: string, mods: Partial<KeyboardEvent> = {}) => ({ key: k, shiftKey: false, ctrlKey: false, altKey: false, metaKey: false, ...mods }) as KeyboardEvent
  it('is Shift+F10 or the Menu key', () => {
    expect(menuKey(key('F10', { shiftKey: true }))).toBe(true)
    expect(menuKey(key('ContextMenu'))).toBe(true)
  })
  it('is not F10 alone, or with Ctrl', () => {
    expect(menuKey(key('F10'))).toBe(false)
    expect(menuKey(key('F10', { shiftKey: true, ctrlKey: true }))).toBe(false)
  })
})
