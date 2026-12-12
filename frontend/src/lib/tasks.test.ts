import { describe, expect, it } from 'vitest'
import type { Task } from '../../bindings/github.com/risadams/inkling/internal/tasks/models'
import { dueText, ordered } from './tasks'

const task = (id: string, position: string, parent = ''): Task => ({ id, title: id, notes: '', due: '', done: false, doneAt: '', parent, position, link: '' })

describe('ordered', () => {
  it('puts each task’s steps after it, all by position', () => {
    const got = ordered([task('b', '2'), task('a2', '2', 'a'), task('a', '1'), task('a1', '1', 'a'), task('lost', '0', 'gone')])
    expect(got.map((l) => `${l.step ? '  ' : ''}${l.task.id}`)).toEqual(['lost', 'a', '  a1', '  a2', 'b'])
  })
})

describe('dueText', () => {
  const now = new Date(2026, 11, 12, 15)
  it('says today, tomorrow and yesterday in words', () => {
    expect(dueText('2026-12-12', now)).toEqual({ text: 'Today', late: false })
    expect(dueText('2026-12-13', now)).toEqual({ text: 'Tomorrow', late: false })
    expect(dueText('2026-12-11', now)).toEqual({ text: 'Yesterday', late: true })
  })
  it('names other days, and says when they are gone by', () => {
    expect(dueText('2026-12-01', now).late).toBe(true)
    expect(dueText('2027-01-04', now).late).toBe(false)
    expect(dueText('2027-01-04', now).text).not.toBe('')
  })
  it('says nothing for no day', () => {
    expect(dueText('', now)).toEqual({ text: '', late: false })
  })
})
