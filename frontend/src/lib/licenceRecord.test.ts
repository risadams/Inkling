import { describe, expect, it } from 'vitest'
import { carriedPackages, packageOf, recordedPackages, recordProblems } from './licenceRecord'

// Notices of the same shape as THIRD-PARTY-NOTICES.md, about packages that don't exist.
const NOTICES = `# Third-party notices

## Go modules

| Module | Licence | Copyright |
| --- | --- | --- |
| [example.com/module](https://example.com/module) | MIT | Copyright (c) 2026 Somebody |

## Packages in the page

Some words come first.

| Package | Licence | Copyright |
| --- | --- | --- |
| [@scope/runtime](https://example.com/runtime) | MIT | Copyright (c) 2026 Somebody |
| [framework](https://example.com/framework) | MIT | Copyright (c) 2026 Somebody Else |

## Work inside those

| Work | Licence | Copyright | Where |
| --- | --- | --- | --- |
| [helper](https://example.com/helper) | MIT | Copyright (c) 2026 A Third | framework |
`

describe('packageOf', () => {
  it('names the package a module comes from', () => {
    expect(packageOf('/work/frontend/node_modules/framework/src/index.js')).toBe('framework')
    expect(packageOf('/work/frontend/node_modules/@scope/runtime/dist/calls.js')).toBe('@scope/runtime')
  })

  it('reads Windows paths too', () => {
    expect(packageOf('C:\\work\\frontend\\node_modules\\@scope\\runtime\\dist\\calls.js')).toBe('@scope/runtime')
  })

  it('names the innermost package when one is installed inside another', () => {
    expect(packageOf('/work/node_modules/framework/node_modules/helper/index.js')).toBe('helper')
  })

  it("counts what Vite adds to a page as Vite's", () => {
    expect(packageOf('\0vite/modulepreload-polyfill.js')).toBe('vite')
  })

  it("has no package for Inkling's own code, or for a plugin's helper", () => {
    expect(packageOf('/work/frontend/src/main.ts')).toBeNull()
    expect(packageOf('/work/frontend/src/App.svelte?svelte&type=style&lang.css')).toBeNull()
    expect(packageOf('\0some-plugin:helper')).toBeNull()
  })
})

describe('carriedPackages', () => {
  it('lists each package once, in order', () => {
    const modules = [
      ['/work/node_modules/framework/src/a.js', 120],
      ['/work/src/main.ts', 71],
      ['/work/node_modules/@scope/runtime/dist/calls.js', 300],
      ['/work/node_modules/framework/src/b.js', 45],
    ] as const
    expect(carriedPackages(modules)).toEqual(['@scope/runtime', 'framework'])
  })

  it('leaves out a package the build kept nothing of', () => {
    const modules = [
      ['/work/node_modules/framework/src/a.js', 120],
      ['/work/node_modules/helper/index.js', 0],
    ] as const
    expect(carriedPackages(modules)).toEqual(['framework'])
  })

  it('keeps a package that brings only a stylesheet', () => {
    const modules = [
      ['/work/node_modules/typeface/index.css', 0],
      ['/work/node_modules/theme/dark.scss?inline', 0],
    ] as const
    expect(carriedPackages(modules)).toEqual(['theme', 'typeface'])
  })
})

describe('recordedPackages', () => {
  it('reads the names from the table of what the page carries, and from no other', () => {
    expect(recordedPackages(NOTICES)).toEqual(['@scope/runtime', 'framework'])
  })

  it('reads the table when it ends the file', () => {
    const ending = NOTICES.slice(0, NOTICES.indexOf('\n## Work inside those'))
    expect(recordedPackages(ending)).toEqual(['@scope/runtime', 'framework'])
  })

  it('finds no table where there is none', () => {
    expect(recordedPackages(NOTICES.replace('## Packages in the page', '## Packages'))).toBeNull()
  })
})

describe('recordProblems', () => {
  it('finds none when the page and the notices agree', () => {
    expect(recordProblems(['@scope/runtime', 'framework'], NOTICES)).toEqual([])
  })

  it('names a package the page carries that has no row', () => {
    const problems = recordProblems(['@scope/runtime', 'framework', 'helper'], NOTICES)
    expect(problems).toHaveLength(1)
    expect(problems[0]).toContain('The page carries helper,')
    expect(problems[0]).toContain('add one')
  })

  it('names a row for a package the page no longer carries', () => {
    const problems = recordProblems(['framework'], NOTICES)
    expect(problems).toHaveLength(1)
    expect(problems[0]).toContain('a row for @scope/runtime')
    expect(problems[0]).toContain('Remove the row')
  })

  it('reports both kinds at once', () => {
    expect(recordProblems(['framework', 'helper'], NOTICES)).toHaveLength(2)
  })

  it('says so when the notices have no table to check against', () => {
    expect(recordProblems(['framework'], '# Third-party notices\n')).toEqual([
      'THIRD-PARTY-NOTICES.md has no section headed "Packages in the page".',
    ])
  })
})
