// Package houserules holds tests about the repository as a whole: the rules in docs/PLAN.md
// and docs/adr that no single package owns, and that are easy to break without noticing.
//
// There is no code here to import. The tests read the repository's own files, so they need
// neither the Wails command nor a built frontend.
package houserules
