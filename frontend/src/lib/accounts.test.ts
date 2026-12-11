import { describe, expect, it } from 'vitest'
import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
import { busy, count, fileSize, looksLikeClientID, quotaShare, reason, seconds, stageText, syncDone, when, writers } from './accounts'

const status = (over: Partial<Status>): Status => ({
  name: 'a1',
  email: 'user@example.com',
  stage: 'starting',
  headers: 0,
  headersKept: 0,
  bodies: 0,
  bodiesKept: 0,
  needsSignIn: false,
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
