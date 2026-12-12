import { describe, expect, it } from 'vitest'
import { ownHTML, ownText, startedHTML, startedText, withTemplate } from './templates'

const t = (name: string) => ({ name, subject: '', text: name, html: '' })

describe('templates', () => {
  it('keeps one of each name, by name', () => {
    const list = withTemplate(withTemplate(withTemplate([], t('Thanks')), t('Agenda')), { ...t('thanks'), text: 'new' })
    expect(list.map((x) => [x.name, x.text])).toEqual([
      ['Agenda', 'Agenda'],
      ['thanks', 'new'],
    ])
  })

  it('keeps what the user wrote, not the signature or the quote', () => {
    expect(ownText('Hello\n\nSee you\n\n-- \nUser')).toBe('Hello\n\nSee you')
    expect(ownText('Hi\n\nOn Thursday, Sam wrote:\n> Noon?')).toBe('Hi')
    expect(ownText('\n\n-- \nUser')).toBe('')
    expect(ownText('Just this\n')).toBe('Just this')
    const sig = '<div data-signature=""><div>-- </div><div>User</div></div>'
    expect(ownHTML('<div>Hello</div><div><br></div>' + sig)).toBe('<div>Hello</div>')
    expect(ownHTML('<div>Hi</div><div><br></div>' + sig + '<div><br></div><div>On Thursday, Sam wrote:</div><blockquote><div>Noon?</div></blockquote>')).toBe('<div>Hi</div>')
    expect(ownHTML('<div>Hi</div><div><br></div><div>On Thursday, Sam wrote:</div><blockquote><div>Noon?</div></blockquote>')).toBe('<div>Hi</div>')
    expect(ownHTML('<div><b>All</b> mine</div>')).toBe('<div><b>All</b> mine</div>')
  })

  it('puts a template first, a blank line above what was there', () => {
    expect(startedText('', 'Hello')).toBe('Hello')
    expect(startedText('\n\n-- \nUser', 'Hello')).toBe('Hello\n\n-- \nUser')
    expect(startedText('Already here', 'Hello')).toBe('Hello\n\nAlready here')
    const E = '<div><br></div>'
    const sig = '<div data-signature=""><div>-- </div></div>'
    expect(startedHTML('', '<div>Hello</div>')).toBe('<div>Hello</div>')
    expect(startedHTML(E + E + sig, '<div>Hello</div>')).toBe('<div>Hello</div>' + E + sig)
    expect(startedHTML('<div>Already</div>', '<div>Hello</div>')).toBe('<div>Hello</div>' + E + '<div>Already</div>')
  })
})
