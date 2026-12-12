import { describe, expect, it } from 'vitest'
import { blockMarker, inlineMark, resignedHTML, signatureHTML, signedHTML, textToHTML } from './rich'

describe('rich text', () => {
  it('turns text into lines, and quotes into quotes', () => {
    expect(textToHTML('')).toBe('')
    expect(textToHTML('Hi <you>\n\nbye')).toBe('<div>Hi &lt;you&gt;</div><div><br></div><div>bye</div>')
    expect(textToHTML('\n\nOn Thursday, Sam wrote:\n> Noon?\n> > Earlier\n')).toBe(
      '<div><br></div><div><br></div><div>On Thursday, Sam wrote:</div><blockquote><div>Noon?</div><blockquote><div>Earlier</div></blockquote></blockquote><div><br></div>',
    )
  })

  it('puts the signature in, and swaps it while it stands', () => {
    const sig = signatureHTML('User\nWritten with care')
    expect(sig).toBe('<div data-signature=""><div>-- </div><div>User</div><div>Written with care</div></div>')
    const fresh = signedHTML('', 'User\nWritten with care')
    expect(fresh).toBe('<div><br></div><div><br></div>' + sig)
    const reply = textToHTML('\n\nOn Thursday, Sam wrote:\n> Noon?')
    const signedReply = signedHTML(reply, 'Me')
    expect(signedReply).toBe('<div><br></div><div><br></div>' + signatureHTML('Me') + '<div><br></div><div>On Thursday, Sam wrote:</div><blockquote><div>Noon?</div></blockquote>')

    expect(resignedHTML(fresh, 'User\nWritten with care', 'Team')).toBe('<div><br></div><div><br></div>' + signatureHTML('Team'))
    expect(resignedHTML(fresh, 'User\nWritten with care', '')).toBe('')
    expect(resignedHTML(signedReply, 'Me', '')).toBe(reply)
    // Changed by the user: left alone, unless the draft is fresh and untouched.
    const changed = fresh.replace('Written with care', 'Written in haste')
    expect(resignedHTML(changed, 'User\nWritten with care', 'Team')).toBe(changed)
    expect(resignedHTML('', '', 'Team', '')).toBe(signedHTML('', 'Team'))
  })

  it('knows a line marker', () => {
    expect(blockMarker('# ')).toBe('h1')
    expect(blockMarker('## ')).toBe('h2')
    expect(blockMarker('###\u00a0')).toBe('h3')
    expect(blockMarker('- ')).toBe('ul')
    expect(blockMarker('* ')).toBe('ul')
    expect(blockMarker('1. ')).toBe('ol')
    expect(blockMarker('> ')).toBe('quote')
    expect(blockMarker('#')).toBeNull()
    expect(blockMarker('a # ')).toBeNull()
  })

  it('knows a mark just closed', () => {
    expect(inlineMark('say **this**')).toEqual({ from: 4, tag: 'strong', text: 'this' })
    expect(inlineMark('say *this*')).toEqual({ from: 4, tag: 'em', text: 'this' })
    expect(inlineMark('_this_')).toEqual({ from: 0, tag: 'em', text: 'this' })
    expect(inlineMark('run `make test`')).toEqual({ from: 4, tag: 'code', text: 'make test' })
    expect(inlineMark('~~old~~')).toEqual({ from: 0, tag: 's', text: 'old' })
    expect(inlineMark('see [the plan](https://example.org/plan)')).toEqual({ from: 4, tag: 'a', text: 'the plan', href: 'https://example.org/plan' })
    expect(inlineMark('[x](javascript:alert(1))')).toBeNull()
    expect(inlineMark('2 * 3 * 4')).toBeNull()
    expect(inlineMark('snake_case_name')).toBeNull()
    expect(inlineMark('** not **')).toBeNull()
    expect(inlineMark('a**b')).toBeNull()
  })
})
