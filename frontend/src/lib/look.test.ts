import { describe, expect, it } from 'vitest'
import { lookClasses } from './look.svelte'

describe('lookClasses', () => {
  it('gives Ink no class of its own', () => {
    expect(lookClasses('ink', 'light', true)).toEqual([])
  })

  it('names any other theme', () => {
    expect(lookClasses('corporate', 'light', false)).toEqual(['t-corporate'])
    expect(lookClasses('contrast', 'light', false)).toEqual(['t-contrast'])
  })

  it('is dark when asked, whatever the computer', () => {
    expect(lookClasses('phosphor', 'dark', false)).toEqual(['t-phosphor', 'm-dark'])
  })

  it('follows the computer while set to system', () => {
    expect(lookClasses('ink', 'system', true)).toEqual(['m-dark'])
    expect(lookClasses('ink', 'system', false)).toEqual([])
  })
})
