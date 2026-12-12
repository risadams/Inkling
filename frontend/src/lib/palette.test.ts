import { describe, expect, it } from 'vitest'
import { matching, type Command } from './palette'

const run = () => {}
const commands: Command[] = [
  { label: 'Compose', keys: 'c', run },
  { label: 'Go to Inbox', run },
  { label: 'Go to Sent', run },
  { label: 'Switch to account', hint: 'you@example.org', run },
  { label: 'Shared inbox', run },
  { label: 'Archive chosen conversations', run },
]
const labels = (typed: string) => matching(commands, typed).map((c) => c.label)

describe('matching', () => {
  it('lists every command when nothing is typed', () => {
    expect(labels('')).toEqual(commands.map((c) => c.label))
    expect(labels('   ')).toHaveLength(commands.length)
  })

  it('needs every word typed to begin a word', () => {
    expect(labels('go in')).toEqual(['Go to Inbox'])
    expect(labels('inbox')).toEqual(['Go to Inbox', 'Shared inbox'])
    expect(labels('box')).toEqual([])
  })

  it('matches the hint too', () => {
    expect(labels('example')).toEqual(['Switch to account'])
    expect(labels('you')).toEqual(['Switch to account'])
  })

  it('ignores case', () => {
    expect(labels('SENT')).toEqual(['Go to Sent'])
  })

  it('puts commands whose label begins with what was typed first', () => {
    expect(labels('sh')).toEqual(['Shared inbox'])
    expect(labels('s')).toEqual(['Switch to account', 'Shared inbox', 'Go to Sent'])
  })
})
