import { describe, expect, it } from 'vitest'
import type { Task } from '../../bindings/github.com/risadams/inkling/internal/tasks/models'
import { addDays, dueText, fromOf, groupOf, inSmart, isoDay, ordered, threadOf } from './tasks'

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

describe('days', () => {
  it('writes a day as Google does, in local time', () => {
    expect(isoDay(new Date(2026, 0, 5, 23, 30))).toBe('2026-01-05')
    expect(addDays('2026-12-30', 3)).toBe('2027-01-02')
  })
})

describe('the lists made of every list', () => {
  const today = '2026-12-10'
  const due = (d: string, done = false): Task => ({ ...task('x', '1'), due: d, done })
  it('sorts tasks by when they are due', () => {
    expect(inSmart(due('2026-12-10'), 'today', today)).toBe(true)
    expect(inSmart(due('2026-12-09'), 'late', today)).toBe(true)
    expect(inSmart(due('2026-12-09'), 'week', today)).toBe(true)
    expect(inSmart(due('2026-12-16'), 'week', today)).toBe(true)
    expect(inSmart(due('2026-12-17'), 'week', today)).toBe(false)
    expect(inSmart(due(''), 'week', today)).toBe(false)
    expect(inSmart(due(''), 'open', today)).toBe(true)
  })
  it('keeps what is done to Done', () => {
    expect(inSmart(due('2026-12-10', true), 'today', today)).toBe(false)
    expect(inSmart(due('', true), 'done', today)).toBe(true)
    expect(inSmart(due(''), 'done', today)).toBe(false)
  })
  it('heads them by their day', () => {
    expect(groupOf('2026-12-01', today)).toMatchObject({ name: 'Late', late: true })
    expect(groupOf('2026-12-10', today).name).toBe('Today')
    expect(groupOf('2026-12-11', today).name).toBe('Tomorrow')
    expect(groupOf('2026-12-30', today).name).toBe('Later')
    expect(groupOf('', today).name).toBe('No day')
    const order = ['', '2026-12-30', '2026-12-12', '2026-12-01', '2026-12-10'].map((d) => groupOf(d, today).key).sort()
    expect(order.map((k) => k[0])).toEqual(['0', '1', '1', '3', '4'])
  })
})

describe('a task made of mail', () => {
  it('finds its conversation by its link or its notes', () => {
    expect(threadOf({ ...task('x', '1'), link: 'https://mail.google.com/mail/#all/18c0ffee' })).toBe('18c0ffee')
    const notes = 'From Ada <ada@example.org>\nhttps://mail.google.com/mail/?authuser=you%40example.org#all/18c0ffee'
    expect(threadOf({ ...task('x', '1'), notes })).toBe('18c0ffee')
    expect(fromOf({ ...task('x', '1'), notes })).toBe('Ada <ada@example.org>')
    expect(threadOf({ ...task('x', '1'), notes: 'https://example.com/#all/abc' })).toBe('')
  })
})
