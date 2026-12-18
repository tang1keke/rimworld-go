# internal/application/game/haul

## Purpose
Stockpile hauling's own rules. A consumer sub-package of `internal/application/game` (`.agents/specs/SOLID_GO.md` §10), created by HAUL-002 when the game package sat at its budget.

## Owns
- `Plan` (gather.go, HAUL-002): the load a stockpile haul gathers. A greedy chain from the first pile: each next pile is the nearest same-load candidate within `Radius` (8 tiles Chebyshev, original tuning) of the last one taken, ties to the lower id, up to the load's capacity; the last pile may be taken in part. `Pickups` encodes the picks into `job.Record.Pickups` (stack id, count pairs); `ClaimAll` claims each pile's planned count when the job starts (RES-1 count claims: another hauler may plan the rest of a pile; the game releases the first pile's claim once the load is split off it).
- `Gather` (step.go): the pickup walk. `Next` heads to the next pile left that still joins the load (skipping vanished, taken, forbidden, changed or unreachable piles); `Arrive` takes the pile into the carried stack (rot and poison averaged by quantity) and walks on. Interrupts need nothing here: the game drops the carried load and frees the hauler's claims. `TargetGone` (AL-3) is what a job does when a stack leaves the map under it: only a walk to the stack ends (State Goto), so a job fails at once rather than at the empty spot, a hauler on its way to a pile skips to the next, and a pawn using the stack up (State Do) or already carrying its load is left alone; `game.stackGone` calls it from `deleteItem`.
- Storage room (load.go): `Toppable` (a stack takes a load), `Cell.Room` and `Capacity` (a load never exceeds what the carrier, the stack limit and the destination cell allow), `SplitLoad` (the load split off a pile).
- `Ground` (ground.go, STO-1): the per-cell index of loose stacks, in item-list order, verified not trusted (rebuilt when the game's `Moved` generation moves or the store is replaced; every lookup re-checks the store; `looseIndexed`/`looseScan` compared under the game's index self-check). `First`, `Others`, `Room` and `Shelf` answer the game's `itemAt`, `cellFull`, `haulRoom` and the storage search's shelf loads. `Category` and `NearCategory` (kinds.go) answer per-category loose-stack lists, checked against the item-list scan under the game's self-check; `hasEdible` and `haulCands` still scan.
- `Sweep` (sweep.go, HAUL-003, HRV-001): pawns who just finished a harvest. `Next` runs from `game.assignWorkByPriority` before the priority loop, after only the pawn's own Firefight and Doctor work (those keep the mark; hunger, sleep and draft are decided earlier): it starts the nearest ripe marked plant its work types take within `Radius` (Chebyshev, as `pathing.Dist`) of the pawn; otherwise the mark goes until the next finished harvest (hysteresis). Marks are a sorted id slice, saved as `saveState.HarvestSweep`.
- `Harvest`, `WantsHarvest` and `Ripe` (harvest.go, HRV-003): the harvest start of the Grow slot (`RipeCrops`) and the Plant cut slot (`RipeWild`), behind the `Harvester`/`SweepHost` roles that the game's `haulHost` implements. The host decides what is wild (`game.wildPlant`: no zone sowed it or covers its cell) and skips plants outside the pawn's allowed area (HRV-002), so `startJob` never refuses one and ends a sweep.
- HAUL-001 delivery keys and shares (slots.go, route.go): `SlotKey`/`SlotFrame`/`SlotOpen`, `Supply*`, `RouteReach`, `RouteFrames`, `Share`, `Shares`, `Route`. The delivery planner itself stays in `game/haul_route.go`.

## Depends on
- `sim/entity`, `ai/job`, `ai/pathing`, `economy/item`, `building/construction`, `world/plant`, `pkg/mathx` (`Abs`).

## Must not depend on
- `internal/application/game`: the roles in `deps.go` are the only way in.

## Notes
- Choosing the first pile and its storage cell, and the candidate scan: `game/tick.go` (`haulToStockpile`, `planGather`, `haulCands`), `game/zones.go` (`storageCell`, `storeSearch` over `zone.Stores`) and `game/haul_priority.go`.
- Construction deliveries, bill product storing and trough feeding: they never gather. Deliveries (`game.assignDelivery`) are both Construct and Haul work (WRK-003).
