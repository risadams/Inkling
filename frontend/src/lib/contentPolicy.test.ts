import { describe, expect, it } from 'vitest'
import { contentPolicy } from './contentPolicy'

/** Splits a policy into its directives: name → the sources it lists. */
function directives(policy: string): Map<string, string[]> {
  const parsed = new Map<string, string[]>()
  for (const directive of policy.split(';')) {
    const [name, ...sources] = directive.trim().split(/\s+/)
    parsed.set(name, sources)
  }
  return parsed
}

// Every source the shipped page may load from. The page reaches the app itself and nothing
// else (ADR 0008), so a new entry here is a decision, not a fix for a failing test.
const SHIPPED = ["'none'", "'self'", 'wails:', "'unsafe-inline'"]

// What development adds: Vite's hot-reload socket, on this machine.
const DEVELOPMENT = ['ws://127.0.0.1:*', 'ws://localhost:*']

describe('contentPolicy', () => {
  it('forbids everything it does not name', () => {
    expect(directives(contentPolicy()).get('default-src')).toEqual(["'none'"])
    expect(directives(contentPolicy(true)).get('default-src')).toEqual(["'none'"])
  })

  it('lets the shipped page load from the app and from nowhere else', () => {
    for (const [name, sources] of directives(contentPolicy())) {
      for (const source of sources) {
        expect(SHIPPED, `${name} ${source}`).toContain(source)
      }
    }
  })

  it('allows inline styles and no other inline or evaluated code', () => {
    for (const dev of [false, true]) {
      for (const [name, sources] of directives(contentPolicy(dev))) {
        if (name !== 'style-src') expect(sources, name).not.toContain("'unsafe-inline'")
        expect(sources, name).not.toContain("'unsafe-eval'")
      }
    }
  })

  it('adds only the hot-reload socket on this machine in development', () => {
    const shipped = directives(contentPolicy())
    for (const [name, sources] of directives(contentPolicy(true))) {
      const added = sources.filter((source) => !shipped.get(name)?.includes(source))
      if (name === 'connect-src') expect(added).toEqual(DEVELOPMENT)
      else expect(added, name).toEqual([])
    }
  })

  it('frames only what the app itself serves', () => {
    // Messages, which Go serves under /inkling/frame/ with their own policy.
    expect(directives(contentPolicy()).get('frame-src')).toEqual(["'self'", 'wails:'])
  })

  it('keeps the page from being re-based or posting a form anywhere', () => {
    const policy = directives(contentPolicy())
    expect(policy.get('base-uri')).toEqual(["'none'"])
    expect(policy.get('form-action')).toEqual(["'none'"])
  })
})
