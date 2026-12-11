import { describe, expect, it } from 'vitest'
import { FRAME_PREFIX, MESSAGE_FRAME, isMessageAddress } from './messageFrame'

describe('the message frame', () => {
  it('is sandboxed with nothing allowed', () => {
    expect(MESSAGE_FRAME.sandbox).toBe('')
  })

  it('frames only an address Go serves a message from', () => {
    expect(isMessageAddress(`${FRAME_PREFIX}0123456789abcdef0123456789abcdef`)).toBe(true)
    for (const address of [
      'https://example.com/',
      '/inkling/frame/',
      `${FRAME_PREFIX}0123456789abcdef0123456789abcdef/link/0`,
      `${FRAME_PREFIX}0123456789ABCDEF0123456789ABCDEF`,
      `${FRAME_PREFIX}../../index.html`,
      `//example.com${FRAME_PREFIX}0123456789abcdef0123456789abcdef`,
      `javascript:alert(1)`,
    ]) {
      expect(isMessageAddress(address), address).toBe(false)
    }
  })
})
