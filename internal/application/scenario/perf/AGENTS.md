# internal/application/scenario/perf

## Purpose
Performance acceptance tests for NG-1 §40.6: colony tick and frame budgets, long-run heap stability. Test-only package (`doc.go`, `*_test.go`).

## Depends on
`application/scenario` (`scenario.Build`, `scenario.BuildCrowded`), `application/game`, `internal/testkit/perfgate`.

## Contracts
- Budgets are fixed from a measured baseline before an assertion first runs. They live as consts in `colony_test.go` (tick and frame budgets, alloc ceilings) and `heap_test.go`; read them there, do not copy numbers into docs.
- Wall-clock tests call `perfgate.Timing` and skip unless `RIMWORLD_TIMING=1` (never under `-short` or `-race`). Heavy variants (500 and 1,000 colonists, long heap) also need `RIMWORLD_SCALE=1`.
- Time is observation only; nothing here feeds the simulation.
- The 1,000-colonist test asserts baseline guards, not the 16.67 ms frame target (PERF-018 `Open:`).

## Tests
- `TestColonyCI`: always-on allocation-count budgets at 50 and 100 colonists (counted, not timed, so it holds under `-race`).
- `TestColony100Budget`, `TestColony500FrameBudget`, `TestColony1000FrameBudget`, `BenchmarkColony`.
- `TestHeapStable`, `TestHeapStableLong`.
- Related, outside this package: `scenario/scale_accept_test.go` (100k items, 1024 map) and `game/scan_budget_test.go` (`TestNoFullScans`).

Run (from the repo root):
- `go test -race ./internal/application/scenario/perf/`
- `RIMWORLD_TIMING=1 go test -count=1 ./internal/application/scenario/perf/`
- `RIMWORLD_TIMING=1 RIMWORLD_SCALE=1 go test -count=1 -timeout 30m ./internal/application/scenario/perf/`
- `go test -run '^$' -bench Colony ./internal/application/scenario/perf/`
