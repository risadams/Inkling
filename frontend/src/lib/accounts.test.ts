import { describe, expect, it } from 'vitest'
import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
import { busy, count, fileSize, initial, looksLikeClientID, merged, union, quotaShare, reason, seconds, stageText, syncDone, when, writers } from './accounts'

const status = (over: Partial<Status>): Status => ({
  name: 'a1',
  email: 'user@example.com',
  stage: 'starting',
  headers: 0,
  headersKept: 0,
  bodies: 0,
  bodiesKept: 0,
  needsSignIn: false,
  people: false,
  tasks: false,
  labels: false,
  filters: false,
  kind: 'google',
  quota: { background: 0, foreground: 0, limit: 6000, average: 0 },
  ...over,
})

describe('a sync, in words and in parts', () => {
  it('says each stage', () => {
    expect(stageText(status({ stage: 'headers', headers: 12000, headersKept: 450 }))).toBe('Fetching headers: 450 of 12,000')
    expect(stageText(status({ stage: 'done' }))).toBe('Up to date')
    expect(stageText(status({ stage: 'bodies', problem: 'no network' }))).toBe('Stopped')
    expect(stageText(status({ stage: 'bodies', problem: 'x', needsSignIn: true }))).toBe('Needs you to sign in again')
  })

  it('counts headers as the first half and bodies as the second', () => {
    expect(syncDone(status({ stage: 'inbox' }))).toBe(0)
    expect(syncDone(status({ stage: 'headers', headers: 100, headersKept: 50 }))).toBe(0.25)
    expect(syncDone(status({ stage: 'bodies', bodies: 0 }))).toBe(0.5)
    expect(syncDone(status({ stage: 'bodies', bodies: 10, bodiesKept: 20 }))).toBe(1)
    expect(syncDone(status({ stage: 'done' }))).toBe(1)
  })

  it('stops asking once the sync is done or stopped', () => {
    expect(busy(status({ stage: 'headers' }))).toBe(true)
    expect(busy(status({ stage: 'done' }))).toBe(false)
    expect(busy(status({ stage: 'headers', problem: 'x' }))).toBe(false)
  })

  it('takes the quota as a share of the limit', () => {
    expect(quotaShare({ background: 5400, foreground: 0, limit: 6000, average: 0 })).toBe(90)
    expect(quotaShare({ background: 0, foreground: 0, limit: 0, average: 0 })).toBe(0)
  })
})

describe('what a list shows', () => {
  const now = new Date(2026, 11, 11, 15, 0)

  it('dates a message by how long ago it came', () => {
    expect(when(new Date(2026, 11, 11, 9, 42).toISOString(), now, 'en-GB')).toBe('09:42')
    expect(when(new Date(2026, 2, 12, 9, 0).toISOString(), now, 'en-GB')).toBe('12 Mar')
    expect(when(new Date(2025, 2, 12, 9, 0).toISOString(), now, 'en-GB')).toBe('12 Mar 2025')
    expect(when('not a date', now)).toBe('')
  })

  it('names the first two writers', () => {
    expect(writers(['Ada', 'Grace', 'Edsger', 'Barbara'])).toBe('Ada, Grace +2')
    expect(writers(['Ada'])).toBe('Ada')
    expect(writers(null)).toBe('(nobody)')
  })

  it('formats numbers and times', () => {
    expect(count(12345, 'en-GB')).toBe('12,345')
    expect(seconds(1449)).toBe('1.4 s')
  })
})

describe('talking to Go', () => {
  it('reads the reason out of whatever was thrown', () => {
    expect(reason(new Error('no network'))).toBe('no network')
    expect(reason({ message: 'refused' })).toBe('refused')
    expect(reason('plain')).toBe('plain')
  })

  it('knows a client ID when it sees one', () => {
    expect(looksLikeClientID(' 1234-test.apps.googleusercontent.com ')).toBe(true)
    expect(looksLikeClientID('1234-test.apps.example.com')).toBe(false)
  })
})

describe('fileSize', () => {
  it('reads as people say it', () => {
    expect(fileSize(1)).toBe('1 byte')
    expect(fileSize(512)).toBe('512 bytes')
    expect(fileSize(999)).toBe('999 bytes')
    expect(fileSize(1000)).toBe('1 KB')
    expect(fileSize(12_400)).toBe('12 KB')
    expect(fileSize(3_400_000)).toBe('3.4 MB')
    expect(fileSize(25_000_000)).toBe('25 MB')
  })
})

describe('merged', () => {
  const c = (id: string, newest: string) => ({ ThreadID: id, Newest: newest, Subject: id, Snippet: '', From: [], Messages: 1, Unread: false, Starred: false, Attachments: false, MessageID: '' })

  it('lists every account newest first, each with its account', () => {
    const list = merged([
      ['a', [c('a2', '2026-12-11T10:00:00Z'), c('a1', '2026-12-09T10:00:00Z')]],
      ['b', [c('b1', '2026-12-10T10:00:00Z')]],
    ])
    expect(list.map((x) => [x.account, x.ThreadID])).toEqual([
      ['a', 'a2'],
      ['b', 'b1'],
      ['a', 'a1'],
    ])
  })

  it('puts the account listed first first when two came at once', () => {
    const at = '2026-12-11T10:00:00Z'
    expect(merged([['b', [c('x', at)]], ['a', [c('x', at)]]]).map((x) => x.account)).toEqual(['b', 'a'])
    expect(merged([['a', [c('x', at)]], ['b', [c('x', at)]]]).map((x) => x.account)).toEqual(['a', 'b'])
  })

  it("keeps one account's list in its own order", () => {
    const list = merged([['a', [c('old', '2026-12-01T10:00:00Z'), c('new', '2026-12-11T10:00:00Z')]]])
    expect(list.map((x) => [x.account, x.ThreadID])).toEqual([
      ['a', 'old'],
      ['a', 'new'],
    ])
  })

  it('is empty with no accounts', () => {
    expect(merged([])).toEqual([])
  })
})

describe('initial', () => {
  it('is the first letter of the address, in capitals', () => {
    expect(initial('you@example.org')).toBe('Y')
    expect(initial('  ada@example.com')).toBe('A')
    expect(initial('')).toBe('?')
  })
})

describe('union', () => {
  const c = (id: string, newest: string, subject = id) => ({ ThreadID: id, Newest: newest, Subject: subject, Snippet: '', From: [], Messages: 1, Unread: false, Starred: false, Attachments: false, MessageID: '' })

  it("adds what Gmail found to the store's, each once, newest first", () => {
    const here = [c('a', '2026-12-10T10:00:00Z', 'kept'), c('b', '2026-12-01T10:00:00Z')]
    const gmail = [c('c', '2026-12-11T10:00:00Z'), c('a', '2026-12-10T10:00:00Z', 'from Gmail'), c('d', '2025-01-01T10:00:00Z'), c('c', '2026-12-11T10:00:00Z')]
    const all = union(here, gmail)
    expect(all.map((x) => x.ThreadID)).toEqual(['c', 'a', 'b', 'd'])
    expect(all[1].Subject).toBe('kept')
  })

  it('is either list when the other is empty', () => {
    expect(union([], [c('x', '2026-12-11T10:00:00Z')]).map((x) => x.ThreadID)).toEqual(['x'])
    expect(union([c('y', '2026-12-11T10:00:00Z')], []).map((x) => x.ThreadID)).toEqual(['y'])
  })
})
