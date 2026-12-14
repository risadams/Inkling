// Package bench is Inkling's benchmark. It is opt-in: it takes minutes and most of a
// processor core, so it runs before each milestone tag and not in CI (docs/PLAN.md).
//
//	wails3 task bench
//
// or, by hand:
//
//	INKLING_BENCH=1 go test -count=1 -timeout 60m -v ./internal/bench/
//
// TestStore times the store under each cipher; TestCleaning times internal/clean. The page has
// a benchmark of its own: frontend/e2e/perf.spec.ts. docs/research/performance.md has the
// figures.
//
// It measures against the reference set of internal/accounttest: three generated accounts of
// 100,000 headers and 10,000 bodies each. INKLING_BENCH_DIR names a folder for the databases
// it builds, about 350 MB for each cipher, if the system's temporary folder is short of room.
package bench
