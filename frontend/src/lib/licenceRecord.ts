// Whether THIRD-PARTY-NOTICES.md, at the top of the repository, names each npm package whose
// code is in the built page (docs/PLAN.md, House rules). vite.config.ts stops a production
// build when the two disagree. The Go modules' half of the record, and the licences
// themselves, are checked by a Go test in internal/houserules.

/** The heading of the notices' table of what the page carries. */
const SECTION = 'Packages in the page'

const STYLESHEET = /\.(css|less|pcss|postcss|sass|scss|styl|stylus)(\?|$)/

/** One module of a built script: its id, and how many characters of it the build kept. */
export type BundledModule = readonly [id: string, kept: number]

/** The package a bundled module comes from, or null when it is Inkling's own. */
export function packageOf(id: string): string | null {
  // What Vite itself adds to a page, such as its preload polyfill, has an id of this kind.
  if (id.startsWith('\0vite/')) return 'vite'
  const path = id.replaceAll('\\', '/')
  const at = path.lastIndexOf('/node_modules/')
  if (at < 0) return null
  const [first, second] = path.slice(at + '/node_modules/'.length).split('/')
  return first.startsWith('@') ? `${first}/${second}` : first
}

/**
 * The packages a build put in the page, in order. A script that tree-shaking removed whole
 * left nothing behind, so it doesn't count. A stylesheet always counts: Vite moves its rules
 * into the page's CSS file and leaves an empty module where it was.
 */
export function carriedPackages(modules: Iterable<BundledModule>): string[] {
  const carried = new Set<string>()
  for (const [id, kept] of modules) {
    if (kept === 0 && !STYLESHEET.test(id)) continue
    const name = packageOf(id)
    if (name !== null) carried.add(name)
  }
  return [...carried].sort()
}

/** The packages the notices' table names, or null when the notices have no such table. */
export function recordedPackages(notices: string): string[] | null {
  const heading = `\n## ${SECTION}\n`
  const start = notices.indexOf(heading)
  if (start < 0) return null
  const section = notices.slice(start + heading.length).split('\n## ')[0]
  // A row begins with a link whose text is the package's name.
  return [...section.matchAll(/^\| \[([^\]]+)\]\([^)]+\) \|/gm)].map((row) => row[1])
}

/** What a build and the notices disagree about, a sentence each. Empty when they agree. */
export function recordProblems(carried: readonly string[], notices: string): string[] {
  const recorded = recordedPackages(notices)
  if (recorded === null) return [`THIRD-PARTY-NOTICES.md has no section headed "${SECTION}".`]
  const unrecorded = carried.filter((name) => !recorded.includes(name))
  const gone = recorded.filter((name) => !carried.includes(name))
  return [
    ...unrecorded.map(
      (name) =>
        `The page carries ${name}, and THIRD-PARTY-NOTICES.md has no row for it under "${SECTION}". Read its licence and add one.`,
    ),
    ...gone.map(
      (name) =>
        `THIRD-PARTY-NOTICES.md has a row for ${name} under "${SECTION}", and the page no longer carries it. Remove the row.`,
    ),
  ]
}
