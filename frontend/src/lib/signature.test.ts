import { describe, expect, it } from 'vitest'
import { block, resigned, signed } from './signature'

const quote = 'On Monday, Sam wrote:\n> Hello\n'

describe('signed', () => {
  it('puts the signature under an empty message', () => {
    expect(signed('', 'Sam\nWritten in tests')).toBe('\n\n-- \nSam\nWritten in tests')
  })
  it('puts it above what a reply quotes, under where the user writes', () => {
    expect(signed(`\n\n${quote}`, 'Sam')).toBe(`\n\n-- \nSam\n\n${quote}`)
  })
  it('puts it under text with no room left at the top', () => {
    expect(signed('Hello\n\n', 'Sam')).toBe('Hello\n\n-- \nSam')
  })
  it('adds nothing for no signature', () => {
    expect(signed(`\n\n${quote}`, '  ')).toBe(`\n\n${quote}`)
    expect(block('')).toBe('')
  })
})

describe('resigned', () => {
  it('swaps one signature for the other where it stands', () => {
    expect(resigned('Hi\n\n-- \nSam\n\n' + quote, 'Sam', 'Sam at work')).toBe('Hi\n\n-- \nSam at work\n\n' + quote)
  })
  it('takes it out for an address without one', () => {
    expect(resigned('Hi\n\n-- \nSam\n\n' + quote, 'Sam', '')).toBe('Hi\n\n' + quote)
    expect(resigned('Hi\n\n-- \nSam', 'Sam', '')).toBe('Hi')
  })
  it("leaves a signature the user changed, and signs a fresh draft that wasn't", () => {
    expect(resigned('Hi\n\n-- \nSam, edited', 'Sam', 'Other')).toBe('Hi\n\n-- \nSam, edited')
    expect(resigned(`\n\n${quote}`, '', 'Other', `\n\n${quote}`)).toBe(`\n\n-- \nOther\n\n${quote}`)
    expect(resigned(`Typed\n\n${quote}`, '', 'Other', `\n\n${quote}`)).toBe(`Typed\n\n${quote}`)
  })
})
