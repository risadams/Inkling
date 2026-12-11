import { describe as suite, expect, test } from 'vitest'
import { describe } from './links'

suite('describe', () => {
  test('a web page by its host', () => {
    expect(describe('https://news.example.com/a?b=c')).toEqual({ kind: 'web', where: 'news.example.com', address: 'https://news.example.com/a?b=c', secure: true })
    expect(describe('http://example.com')).toMatchObject({ where: 'example.com', secure: false })
  })
  test('a host in another script in the form the browser reaches', () => {
    // "exаmple.com" with a Cyrillic а.
    expect(describe('https://ex\u0430mple.com/')?.where).toBe('xn--exmple-4nf.com')
  })
  test('mail by its address', () => {
    expect(describe('mailto:someone@example.com?subject=hi')).toMatchObject({ kind: 'mail', where: 'someone@example.com' })
  })
  test('nothing else', () => {
    for (const address of ['javascript:alert(1)', 'file:///C:/x', 'data:text/html,x', 'https://u:p@example.com/', 'mailto:', 'not a link', '']) {
      expect(describe(address)).toBeNull()
    }
  })
})
