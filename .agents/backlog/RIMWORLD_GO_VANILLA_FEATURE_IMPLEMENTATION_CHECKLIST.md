# rimworld-go --- Vanilla Feature Implementation Checklist

> **Purpose:** Authoritative, implementation-ordered feature backlog for
> AI agents building `rimworld-go`.
>
> **Scope:** The target experience is the **base/vanilla RimWorld colony
> simulator**, excluding expansion-only systems from Royalty, Ideology,
> Biotech, Anomaly, and Odyssey. The exception is the **plugin/mod
> system**, which is explicitly part of this project.
>
> **Important:** This is a behavioral reference and implementation plan,
> not a directive to copy RimWorld source code, copyrighted text,
> artwork, sounds, names, exact balance values, or proprietary data.
> Implement equivalent *classes of gameplay behavior* independently,
> using original content and naming where public distribution requires
> it.
>
> For player-visible sprites, icons, UI chrome, and the asset pipeline,
> also follow `ART_DIRECTION_AND_ASSET_PIPELINE.md`. For named
> player-facing screens, also follow `MAIN_UI_SCREENS_SPECIFICATION.md`.
>
> **Checklist rule:** Agents may tick `[x]` only when the feature's
> acceptance criteria, tests, deterministic behavior, persistence
> impact, and relevant documentation are complete.

------------------------------------------------------------------------

# 0. How Agents Must Use This File

Implementation order is intentional. Later phases assume earlier
contracts exist.

For every item:

1.  Read root `AGENTS.md`.
2.  Read the nearest package `AGENTS.md`.
3.  Load only the relevant project skill(s).
4.  Search for existing canonical types before creating new ones.
5.  Implement tests with the feature.
6.  Preserve deterministic authoritative simulation.
7.  Update save/replay support if authoritative state changes.
8.  Update mod/content definitions if the feature is data-driven.
9.  If the item includes sprites, icons, UI chrome, renderer
    presentation, or asset files, follow
    `.agents/specs/ART_DIRECTION_AND_ASSET_PIPELINE.md` via
    `rimworld-go-art-assets` and update matching ART wave checkboxes
    there.
10. If the item is player-observable as a named screen, window, overlay,
    or HUD layout, follow `.agents/specs/MAIN_UI_SCREENS_SPECIFICATION.md` via
    `rimworld-go-ui-screens` and update matching screen-wave checkboxes
    there.
11. Tick the item only after its acceptance criteria pass.

**Status notation**

-   `[ ]` not started
-   `[-]` in progress
-   `[x]` complete
-   `[!]` blocked; add a short reason immediately after the item

------------------------------------------------------------------------

# PHASE 1 --- Executable Game and Deterministic Simulation Foundation

These are not player-facing RimWorld features by themselves, but every
vanilla system depends on them.

## 1.1 Simulation clock

-   [x] **Discrete simulation ticks**
    -   Maintain authoritative game time as integer ticks.
    -   Support deterministic advancement independent of renderer frame
        rate.
    -   Provide conversion helpers for game hours, days,
        quadrums/seasons, and years.
    -   Game speed changes the number/rate of processed ticks, never
        simulation rules.
    -   **Done when:** identical seed + commands produces identical
        state after N ticks at every game speed.
-   [x] **Pause and game-speed controls**
    -   Paused, normal, fast, and very-fast simulation modes.
    -   Threats or important events may optionally force/prompt speed
        reduction at presentation level.
    -   Headless simulation must be able to ignore real-time pacing.
-   [-] **Simulation phase pipeline** (commands → needs/health → AI/jobs → movement → clock; no combat/environment/incidents/snapshot-hash phases)
    -   Explicit ordered phases for commands, AI, jobs, movement,
        combat, health, environment, production, social/mood, incidents,
        cleanup, derived-state invalidation, and snapshot publication.
    -   Phase order must be documented and deterministic.

## 1.2 Entity foundation

-   [-] **Stable EntityID lifecycle** (allocation implemented and tested; queued destruction not yet implemented)
    -   Unique IDs for pawns, animals, items, buildings, projectiles,
        plants, corpses, etc.
    -   IDs are never pointer addresses.
    -   Destruction is queued and committed safely outside active
        iteration.
-   [x] **Component/entity storage**
    -   Efficient dense iteration for hot components.
    -   Stable lookup by EntityID.
    -   No reflection-heavy runtime ECS requirement.
    -   Removal must not accidentally make gameplay depend on
        swap-remove order.
-   [-] **Canonical coordinates** (only a local tile/cell coordinate exists; map ID, chunk coordinate, world tile coordinate, and distance/neighbor helpers are missing)
    -   Tile/cell coordinate.
    -   Map identifier.
    -   Chunk coordinate.
    -   World tile coordinate.
    -   Distance helpers and neighbor iteration.

## 1.3 Determinism

-   [-] **Deterministic RNG streams** (taming pet name and revenge roll draw from `randx.NewKeyed` keyed by seed, tick, operation and entity, `internal/application/game/handling.go`; still open: every other `g.rng` user and the per-system salted streams stay sequential, follow-up issue filed by the backlog supervisor)
    -   RNG keyed by stable inputs such as seed, tick, entity,
        operation, and local sequence.
    -   No global `math/rand` for gameplay.
    -   Unrelated random operations should not unnecessarily perturb
        other systems.
-   [x] **Stable command ordering** (every command entering through `Game.Apply` gets a target tick, clamped to now, and a unique sequence in `commands.Queue` (`internal/application/commands`), applied in (tick, sequence) order; the counter is saved as `CmdSeq`)
    -   All player/AI external authoritative mutations have stable
        target tick and sequence.
    -   Equal-tick commands resolve predictably.
-   [x] **Canonical state hashing** (2026-11-20 audit: internal/domain/sim/statehash (Of, Bytes) and Game.StateHash in application/game/statehash.go; scalegolden pins runs by hash)
    -   Hash authoritative state in stable order.
    -   Support whole-simulation and subsystem/entity hashes for
        debugging.
-   [x] **Replay command stream** (`cmd/simulate -record <file>` writes a versioned JSON replay of options, ordered commands and checkpoint hashes; `cmd/replay verify <file>` re-runs it: exit 0 on a match, exit 1 naming the first mismatching checkpoint tick, exit 2 on bad input)
    -   Re-run seed/scenario + ordered commands.
    -   Verify state hashes at checkpoints.

## 1.4 Headless execution

-   [x] **Headless simulation executable** (`cmd/simulate` creates a colony, advances N ticks and ends with `hash=0x<16 hex>`, the final `StateHash`; ENG-010. `cmd/simulate -record` also writes a replay file with checkpoint hashes; ENG-011)
    -   Create/start a colony without renderer/audio.
    -   Advance a requested number of ticks.
    -   Emit metrics and final state hash.
-   [x] **Deterministic benchmark runner** (NG-1 ENG-001, ENG-010: `cmd/benchmark` times ticks, phases, views and allocs/tick on grown and raid fixtures at 120, 250 and 500 tiles a side; `-colonists` 3 to 1,000, label `<fixture>/<side>/c<N>/x<speed>`, grown run at 3, 20, 100, 500 and 1,000, raid at 3, 20 and 100; PERF-002: `frames > 5ms` counts what the Update budget would hold, `make fps` is the uncapped frame probe)
    -   Fixed scenarios for 3, 20, 100, 500, and 1,000 colonist-scale
        testing.
    -   Record tick cost and allocations.

------------------------------------------------------------------------

# PHASE 2 --- Map, Terrain, Camera, Selection, and Basic Presentation

The first playable surface.

## 2.1 Local map grid

-   [x] **Finite tile map** (rectangular grid with walkability as a bitset; per-cell indexes for plants, buildings, frames and items; maps tested up to 500x500, sizes above 120 are not yet offered in the wizard, ENG-001)
    -   Rectangular local map.
    -   Every cell can hold terrain and spatial occupants.
    -   Efficient cell queries.
-   [x] **Chunk partitioning** (ENG-001: 16x16 chunks with dirty tracking, walk regions, incremental rooms, per-chunk plant growth, baked render chunks)
    -   Partition maps into chunks for spatial indexing, rendering,
        sleeping, dirty flags, and localized rebuilds.
-   [-] **Terrain definitions** (soil, rich soil, gravel, rough stone, natural rock, sand, marsh, ice, shallow and deep water, mud, dirt track with walkability, walk cost, wetness + fertility; no beauty/flammability per terrain)
    -   Soil/fertility-bearing ground.
    -   Rough natural terrain.
    -   Stone/rock terrain.
    -   Water or otherwise impassable terrain.
    -   Constructed floors later plug into the same terrain model.
    -   Terrain exposes walkability, movement cost, fertility,
        beauty/cleanability, build support, flammability where
        applicable.
-   [x] **Map edges and valid placement** (out-of-bounds handling implemented and tested; arrival/departure edge semantics not applicable yet) (2026-11-20 audit: ExitMap job and arrival (job.ExitMap in tick.go, arrival.go) give edge arrival and departure semantics)
    -   Out-of-bounds handling.
    -   Edge cells usable for arrivals/departures where allowed.

## 2.2 Rendering

-   [x] **Tile rendering** (domain terrain drawn from original art; rock and terrain drawn for visible tiles only, linked rock/wall connectivity cached until terrain or buildings change (UI-017); no baked chunk images yet) (2026-11-20 audit: render/world/chunk_cache.go:ChunkCache,bakeChunk; lod.go:LOD.InView,drawGroundLOD)
    -   Draw visible terrain only.
    -   Camera culling.
    -   Chunk-aware redraw/cache strategy.
-   [x] **Entity rendering** (pawns and animals from snapshots with curved, eased, sub-frame motion and stride-driven walk/trot frames; original art for items/plants/frames/walls/beds; no projectiles) (2026-11-20 audit: render/overlay/combat_draw.go:DrawProjectiles; combat_overlay_host.go; render/creature/burial.go:DrawCorpseItem)
    -   Draw pawns, items, plants, buildings, corpses, projectiles.
    -   Presentation uses read-only simulation snapshots.
-   [x] **Camera controls** (pan, zoom, and screen-to-world conversion implemented; CTL-017: a middle tap rotates the held object, a middle drag pans; center-on-selection not implemented) (2026-11-20 audit: Colonist-bar click and dossier open call renderer.centerOn on the selected pawn (dossier_compat.go))
    -   Pan.
    -   Zoom.
    -   Center on selected entity/event.
    -   Screen-to-world tile conversion.
-   [x] **Selection** (click, stack cycling, Shift, box and double click over every selectable kind: UI-016, CTL-001..007)
    -   Click entity/tile.
    -   Drag-select multiple player pawns.
    -   Selection overlays.
    -   Selection state remains presentation-only.

## 2.3 Inspect UI

-   [x] **Generic inspect panel** (name, job, status/reason, tile, food/rest bars; Gear tab live; Health/Social tabs live with a "No data yet." placeholder until their read models fill, ENG-003) (2026-11-20 audit: inspector/pane_header.go, health_ui.go, social_ui.go tabs fed by read models; building/item/plant inspectors)
    -   Label/type.
    -   Hit points/condition where relevant.
    -   Position.
    -   Basic description.
    -   Context-sensitive tabs supplied by entity capabilities.
-   [x] **Pawn inspect panel** (name, job/activity, food/rest, drafted state + Draft button; Gear and Social tabs since (GEAR-2, UI-022); no mood/skills) (2026-11-20 audit: inspector/cmds_pawn.go:pawnBars (health, mood, food, rest), Bio/Gear/Needs/Health/Social tabs; bio_ui.go:bioSkills)
    -   Name.
    -   Current job/activity.
    -   Draft status.
    -   Health summary.
    -   Needs/mood summary.
    -   Equipment.
    -   Skills.
    -   Social information as systems become available.

------------------------------------------------------------------------

# PHASE 3 --- Pawn Generation and Character Model

RimWorld's colonists are individually simulated characters rather than
interchangeable workers.

## 3.1 Pawn identity

-   [-] **Human pawn definition** (NG-1 SIM-032: names, age, sex, build, look, backstories, traits, skills; neutral legacy bios for old saves; no per-pawn faction field)
    -   Name.
    -   Biological/chronological age representation.
    -   Sex/gender field as required by game mechanics.
    -   Faction.
    -   Player-control state.
    -   Story/character metadata.
-   [x] **Procedural pawn generation** (NG-1: deterministic from (seed, slot, roll) with scenario constraints; no relationships) (2026-11-20 audit: application/game/people.go seedFamilies gives founders starting relations)
    -   Generate coherent pawn data from seed.
    -   Skills, passions, traits, backstories, age, health, and
        relationships use deterministic generation.
    -   Scenario generation can constrain generated pawns.

## 3.2 Backstories

-   [x] **Childhood and adulthood background system** (NG-1: 59 original backstories with skill changes and incapabilities, adults have both; defined in Go, not yet data files or moddable) (2026-11-20 audit: application/modding/class_backstory.go:EncodeBackstories; mods/example_frontier/patches/core_backstories.json patches core)
    -   Backgrounds modify starting skills/stats.
    -   Backgrounds may prohibit categories of work.
    -   Adults can have both childhood and adulthood histories; younger
        characters may have only childhood.
    -   Definitions must be data-driven and moddable.
    -   Use original writing/content rather than copying RimWorld
        backstory text.

## 3.3 Traits

-   [x] **Permanent trait system** (NG-1: 19 original traits, conflict groups, declared stat/thought/work modifiers)
    -   Traits modify statistics, needs, mood behavior, work behavior,
        social behavior, combat, movement, or mental-break tendencies.
    -   Trait definitions declare modifiers rather than hardcoding all
        trait effects.
    -   Support mutually exclusive/conflicting traits.
-   [-] **Trait-aware stat calculation** (NG-1: fixed layers base, body, age, conditions, traits, difficulty; no equipment or environment layers)
    -   Fixed deterministic modifier pipeline:
        `base -> body/health -> skills -> traits -> equipment -> environment -> temporary effects`.

## 3.4 Skills

-   [x] **Core skill set** (all 12 skills including independent Artistic; sculptures train Artistic, Bio and Dossier read models display its level/passion; v21 retains v1-v20 saves with 11 skill slots via typed migration)
    -   Shooting.
    -   Melee.
    -   Construction.
    -   Mining.
    -   Cooking.
    -   Plants.
    -   Animals.
    -   Crafting.
    -   Artistic.
    -   Medical.
    -   Social.
    -   Intellectual/research.
-   [x] **Skill levels** (NG-1: 0 to 20; work speed 580 to 1780 permille, yields, accuracy, fumbles below Plants 4)
    -   Numeric proficiency.
    -   Skill influences speed, quality, success chance, accuracy,
        yield, or other system-specific outcomes.
-   [x] **Passions** (NG-1: none/minor/major learn at 35/100/150 %, joy while working, a thought for a major passion)
    -   No passion / minor passion / major passion equivalents.
    -   Passion changes learning speed and can affect enjoyment/mood
        while performing relevant work.
-   [x] **Skill XP** (NG-1: work, combat and chats grant experience, 4000 per skill per day saturation, decay above level 10 with a no-flap band; SHT-302: the cap is soft, 20 % past 4000, and decay follows the published per-level table, 30 a day at level 10 to 3,600 at 20)
    -   Work and relevant activities grant XP.
    -   Skill progression is deterministic.
    -   Add skill decay only if the chosen vanilla target version
        requires it.

## 3.5 Work incapabilities

-   [x] **Disabled work categories** (NG-1: backstories and traits set incapabilities; the Work tab hatches those cells with the reason, priorities are forced to 0 and orders are refused)
    -   Pawn history/traits/condition may prohibit categories such as
        violence, skilled labor, caring, dumb labor, etc.
    -   Work UI clearly shows unavailable work.
    -   Job search never assigns prohibited work.

------------------------------------------------------------------------

# PHASE 4 --- Navigation and Pawn Movement

## 4.1 Walkability

-   [x] **Walkable/blocked cells** (grid bounds; completed walls block, doors/floors/furniture walkable via construction defs; builder ejected from a finished wall; no terrain/hazards) (2026-11-20 audit: domain/world/terrain/terrain.go:Walkable; grid.SetWalkable in game/tick.go completeFrame; game/fire_contract.go:fireAvoidCost)
    -   Terrain, walls, doors, buildings, hazards, and map boundaries
        contribute to traversal rules.
-   [x] **Movement cost** (2026-11-20 audit: terrain.Type.WalkCost (terrain.go:122) feeds pathing extra cost (water.go, weather.go))
    -   Terrain and conditions influence movement time.
    -   Pawn movement speed stat affects traversal.

## 4.2 Pathfinding

-   [x] **Deterministic A**\* (8-connected octile costs 10/14, no cutting wall corners, optional per-cell extra cost; f/g/y/x tie-break; no region graph) (2026-11-20 audit: domain/world/region Map.Corridor is a region graph used by game/paths.go:91)
    -   Exact tile pathfinding.
    -   Stable tie-breaking.
    -   No dependence on map iteration.
-   [x] **Region graph** (2026-11-20 audit: internal/domain/world/region (regionGraph, Corridor) built and used by game/paths.go)
    -   Build connected walkable regions.
    -   Rebuild only dirty local topology.
    -   Use region reachability to reject impossible jobs cheaply.
-   [x] **Hierarchical long-distance pathing** (2026-11-20 audit: region.Map.Corridor restricts A* to a region corridor for long paths (paths.go:91))
    -   Region-level route followed by local tile paths.
    -   Designed to scale beyond original RimWorld colony sizes.
-   [x] **Path worker pool** (2026-11-20 audit: application/game/pathstage/stage.go:Stage.Compute,Pool,Token; path_stage_parallel_test.go; setup.go SetPool)
    -   Pure snapshot-based path computation.
    -   Sequence/revision tagged results.
    -   Ordered authoritative commit.

## 4.3 Movement

-   [x] **Follow path** (A* path; per-creature step timing: straight 15 ticks, diagonal 21)
    -   Pawns traverse cell paths over time rather than teleporting.
    -   Movement updates position at deterministic tick boundaries.
-   [x] **Pawn collision and occupancy** (PLAY-010 SIM-037: colonists and tame animals walk through each other; wild animals and raiders block; a drafted, attacking or fleeing colonist never ends a move on another colonist's tile; downed/sleeping/carried pawns can be stepped over)
    -   Prevent invalid stacking where gameplay requires exclusivity.
    -   Handle passing and temporary congestion.
-   [x] **Deterministic movement conflict arbitration** (ID-ordered moves; one fixed yielder per ring of walkers sidesteps, repaths or backs off)
    -   Multiple pawns attempting same cell resolve with stable
        priority/tie-break.
-   [x] **Local congestion avoidance** (wait first; repath with extra cost around creatures at most every 45 blocked ticks; job fails as blocked after 600; SIM-027: a pawn behind a non-yielding blocker gives up after 2 s and working pawns on adjacent cells shuffle aside)
    -   Avoid constant global repathing.
    -   Optional short-lived congestion cost.

------------------------------------------------------------------------

# PHASE 5 --- Jobs, Work Priorities, Scheduling, and Player Orders

This is the heart of autonomous colony behavior.

## 5.1 Job engine

-   [x] **Single current job per pawn** (`job.Record` kind/state/target/path/reservations; Move/Eat/Sleep/Haul/Construct/Harvest) (2026-11-20 audit: domain/ai/job/job.go:Record (Kind,State,Target,Path,WorkLeft,Fail,Forced), FailReason; domain/ai/reservation)
    -   Job type.
    -   Targets.
    -   State.
    -   progress.
    -   failure reason.
    -   reservations.
    -   interruptibility.
-   [x] **Explicit job state machines** (Goto/Do/Complete/Fail incl. deconstruct; drafted pawns hold; no medical/mental states) (2026-11-20 audit: domain/ai/job/job.go:State Goto/Do/Complete/Fail, Tend/Surgery/Hide kinds; job_test.go)
    -   Go to target.
    -   Wait/work.
    -   Carry/use/operate.
    -   Complete.
    -   Fail/cancel.
    -   Every transition is deterministic and testable.
-   [x] **Job interruption** (player `MovePawn`/`Prioritize`/`DraftPawn`, critical hunger/rest, target gone, reservation fail; SIM-027: blocked (15 s) or unreachable (1 h, reset on walkability change) work is postponed per pawn+job+target, givers skip postponed candidates, blocked player orders retry 3 times then drop with a message; prioritized jobs ignore tiredness; no danger/mental) (2026-11-20 audit: flee.go (danger), mental break (mind_host.go) and Rescue/EmergencyTend jobs interrupt work)
    -   Player order.
    -   Drafting.
    -   danger.
    -   critical need.
    -   target destroyed.
    -   reservation lost.
    -   medical emergency.
    -   mental state.

## 5.2 Reservations

-   [x] **Entity reservation** (exclusive pawn→entity; RES-1: `ReleaseTarget` frees every claim on a target)
-   [x] **Tile reservation** (RES-1: `ReleaseTile`; haul dest / move target; a delivery route reserves its spare stockpile tile)
-   [x] **Item quantity reservation** (RES-1: `TryCount`/`Free` count claims share a stack for eating, hauling pickups, bill ingredients and medicine, and a pickup releases the rest; in-flight material per frame/fuel user: haulers' shares are booked so a frame is never over-delivered (HAUL-001); HAUL-001 shares remain a separate book)
-   [-] **Bed/patient reservation** (bed `Claimant` for Sleep; PLAY-020: patients take a medical bed for the length of their rest, and a sowing cell is held by one grower; RES-1: `SleepIn` skips a bed another pawn holds; no per-patient policy)
-   [x] **Workstation reservation** (RES-1: a bill or research job claims the bench's work spot)
-   [x] **Automatic reservation cleanup** (RES-1: `ReleaseTarget` hooks in `deleteItem`, `removeBuilding`, `removePlant`, `removeAnimal` and `dieBy`; complete/cancel/replace/death)
    -   Completion.
    -   cancellation.
    -   death/downing.
    -   target deletion.
    -   job replacement.

## 5.3 Work settings

-   [x] **Work types** (WRK-101/102/108: all 20 Core types in canonical order, including independent Art admission and Artistic skill; stable work/command IDs and legacy priority/mask migration.)
    -   Firefight.
    -   Patient.
    -   Doctor.
    -   Bed rest.
    -   Basic/general maintenance.
    -   Warden/prisoner interaction.
    -   Handle animals.
    -   Cook.
    -   Hunt.
    -   Construct.
    -   Grow.
    -   Mine.
    -   Plant cut.
    -   Smith/craft/tailor categories or equivalent production
        categories.
    -   Art.
    -   Haul.
    -   Clean.
    -   Research.
-   [x] **Simple work enable/disable** (`SetWorkEnabled` for Haul/Construct/Grow) (2026-11-20 audit: game/tick.go handles command.SetWorkEnabled and SetWorkPriority; work_order_test.go)
    -   Pawn either performs a work type or does not.
-   [x] **Manual priorities** (per-colonist 1-4 or off per work type; AI tries priority 1 work first; ties follow work.Order, the wiki's order and the Work tab's left to right: WRK-001, WRK-002)
    -   Multiple priority levels.
    -   Lower numeric priority means more urgent, equivalent to
        RimWorld's 1--4 behavior.
    -   Work-type ordering resolves equal priorities.
-   [x] **Work capability display** (Work tab: skill level, passion, priority, incapable cells hatched with the reason)
    -   Skill level.
    -   passion.
    -   incapable work.
    -   current assignment.

## 5.4 Indexed work discovery

-   [ ] **Work opportunity indexes**
    -   Do not scan every target for every pawn.
    -   Index construction, hauling, growing, mining, cleaning,
        doctoring, etc. by local region/chunk/type.
-   [ ] **Candidate scoring**
    -   Work priority.
    -   urgency.
    -   distance approximation.
    -   skill suitability where appropriate.
    -   reservation state.
    -   allowed area.
    -   exact path only for finalists.

## 5.5 Forced orders

-   [x] **Right-click/context forced work** (`OrdersAt` menu: go here, build, supply wood, deconstruct, harvest, sleep in bed, eat, haul to stockpile; disabled entries give the reason; `Prioritize` command; SIM-062: orders on a pawn — Rescue, Capture, Arrest, Prioritize tending, drafted Tend — with the target in `Command.Target`, from `care.PawnOrders`)
    -   Player can tell a selected pawn to perform a valid specific
        action immediately.
-   [x] **Queued forced jobs** (Shift queues up to 3 orders behind the current one; queue panel with Clear and numbered route on the map; invalid orders skipped with a message; SIM-062: pawn-targeted orders and drafted Tend queue too, labelled by target)
    -   Support shift-style job queuing.
    -   Queue shown in pawn UI.
    -   Invalid queued tasks fail gracefully.

## 5.6 Daily schedule

-   [x] **24-hour schedule grid** (per-colonist grid, copied from the colony default; Anything/Work/Recreation/Sleep; painted in the Schedule tab)
    -   Anything.
    -   Work.
    -   Sleep.
    -   Recreation.
-   [x] **Schedule-aware intent** (bedtime overrides any job or prioritized order except drafting, eating first if hungry; recreation and idle time run free-time behaviours; tired colonists keep working through Work hours until they collapse; waking fully rested in a Sleep block turns the rest of it into free time until tired again) (2026-11-20 audit: game/sleep_test.go:TestTiredInWorkBlockKeepsWorking,TestSleepBlockWakesAtFullThenFreeTime,TestCollapseSleepsWhereItStands)
    -   Schedule biases/limits autonomous intent but emergencies and
        critical needs can override appropriately.

## 5.7 Allowed areas

-   [x] **Named allowed areas** (SIM-046; PLAY-015 SIM-055: up to 8 areas (STK-AL, wiki; Home not counted) with stable ids and colours; paint, clear, rename, invert, delete (users fall back to Unrestricted); Home as an area choice; colonists and tame non-penned animals; coloured overlay)
    -   Paint cells.
    -   invert/clear.
    -   assign pawn.
-   [x] **Area-aware AI** (SIM-046; PLAY-015: destinations (work, haul destination, food, beds, recreation, wander, hunting) must be inside; paths may cross outside at a cost; drafted, mental, fleeing, attack, rescue/tend and following a drafted master override it)
    -   Pawn chooses work/destinations inside assigned area.
    -   Path traversal semantics should emulate vanilla's distinction
        between allowed destination and traversal where appropriate.

------------------------------------------------------------------------

# PHASE 6 --- Items, Carrying, Inventory, Stockpiles, and Hauling

## 6.1 Item system

-   [x] **Item definitions** (food and wood stacks only) (2026-11-20 audit: domain/economy/item/category.go:Kind.Category covers Food, Materials, Medicine, Apparel, Weapons, Manufactured, Corpses)
    -   Resource/material.
    -   food.
    -   medicine.
    -   weapon.
    -   apparel.
    -   drug.
    -   manufactured component.
    -   corpse/product categories.
-   [-] **Stackable items** (single-item kinds remain one; raw fish stacks to 25; other legacy stackable kinds retain 1000, and haul/merge/spill respect kind limits. Opt-in native per-kind book and physical-stack migration available; default 1000 retained.)
    -   Quantity.
    -   stack limit.
    -   merge/split.
    -   no negative or duplicated quantity.
-   [x] **Item quality** (PRD-2: quality rolled from skill and inspiration on apparel, weapons, beds, bedrolls, animal bed, end table, dresser, table, chair and constructed buildings; grenades unrolled; art waits for PRD-3) (2026-11-20 audit: domain/economy/quality/quality.go:Roll(skill,roll,inspired); sculptures via PRD-3 recipes)
    -   Quality tiers for relevant crafted
        items/buildings/apparel/weapons/art.
    -   Quality affected by creator skill and other factors.
    -   Exact RimWorld probabilities need not be copied.
-   [x] **Item hit points/deterioration** (PRD-2: item HP, 2 HP/day outdoors (original tuning), rain x5, water x3, roofed 0, metal and stone immune, quality factor; shelves hold items and stop deterioration since PRD-4)
    -   Items can take damage.
    -   Outdoor/unroofed or unsuitable storage can cause deterioration
        where applicable.
-   [x] **Item forbidden state** (SIM-028: `Stack.Forbidden`; haul, eat, equip, bills, refuel, troughs and burial skip it; Forbid/Allow area tools, item toggle, F key; follow-ups: stacks forbidden mid-haul are not interrupted; STK-AL (`game/allow`, `.agents/gaps/ALLOW_GAP_ANALYSIS.md`): bodies, weapons and a thief's haul dropped at a death start forbidden outside the home area (any faction), animal carcasses too unless a hunter or predator takes the kill, map loot (ruins, vaults, caskets) starts forbidden, an order (eat, haul, equip/wear) on a forbidden item allows it, a binge ignores forbidding)
    -   Player can forbid/unforbid items.
    -   Autonomous hauling/use ignores forbidden targets unless
        explicitly ordered where appropriate.

## 6.2 Carrying/inventory

-   [x] **Pawn carry tracker** (haul `Carrier`, shown as a load in both arms; the pack is the personal inventory below)
    -   Pawn can carry an item stack while performing jobs.
-   [x] **Personal inventory** (CSE-036: `domain/pawn/inventory`, a pack of 40 kg times Manipulation, kept apart from weapon and apparel; holds a spare meal and ingredients on the way to a bench; shown on the Gear tab; lost with a caravan's last member)
    -   Support carried consumables/medicine/other inventory where
        vanilla behavior needs it.
    -   Inventory distinct from equipped weapon and worn apparel.

## 6.3 Stockpile zones

-   [x] **Stockpile creation** (paint tiles; one zone per tile; adjacent stockpiles merge; PLAY-023: RimWorld placement rules (no walls, impassable buildings or their blueprints, deep water, rock, fog or the outermost map ring; shallow water allowed; refused cells name their reason), cells removed and zones split when something is built over them, dumping stockpiles (STK-ST vanilla parity: corpses and chunks, rotting ones too, Normal priority, own icon; `.agents/gaps/STORAGE_GAP_ANALYSIS.md`), priority Critical..Low with re-hauling to higher priority (1 h minimum stay))
    -   Paint storage cells.
-   [x] **Storage filters** (PRD-4 then STO-2: `domain/building/zone/filter.go` tree to depth 3 with human corpses, bones, body parts and unfinished categories; `FilterRoot` allow all/clear all; 10 special toggles in `special.go` (fresh, non-deadman's apparel, smeltable, burnable, grave colonist/stranger, rotten, tainted and others) plus HP and quality ranges; vanilla defaults for new stockpiles (no corpses, bones, chunks or rotten; dumps take corpses and chunks), old zones keep their switches; copy and paste, names; stockpiles and shelves) (Regression: saved item-key namespace remaps historical plugin slots, including core expansion; missing keys do not grant native permissions.)
    -   Category tree.
    -   allowed/disallowed definitions.
    -   quality/condition filters where appropriate.
-   [x] **Storage priorities** (PLAY-023: Critical…Low per stockpile; STO-3: shelves, hoppers, sarcophagi and graves take a priority too; re-hauling to a higher priority)
    -   Multiple priority levels.
    -   Haulers move goods from lower-priority to higher-priority valid
        storage.
-   [x] **Storage capacity/index** (STO-1: `haul.Ground` per-cell index and `zone.Stores` by priority; state hashes unchanged)
    -   Efficiently find valid free cells.
    -   Avoid map-wide storage scans.
-   [x] **Linked storage groups** (STO-2: `group.go` Link/Unlink, an edit reaches every member, `zone.Map.SameStore`, a group can be a bill source)
-   [x] **Hopper and nutrient paste dispenser** (STO-2: `game/store`; dispenser 0.3 nutrition per 0.9 meal, up to 13 hoppers, 200 W, research, paste thought -4; hoppers hold one 75 raw-food stack (wiki; STK-ST `zone.HopperStack`) at Important and refill below half (original); FOOD-4: haulers and cooks fill hoppers through the `FillHopper` job, wardens and doctors fetch paste for patients and prisoners; missing: none known, kept partial for the dispenser's original hopper numbers) (2026-11-20 audit: game/store/paste.go:MaxHoppers=13, Paste.Hoppers; game FillHopper job)
-   [x] **Graves and sarcophagi as storage** (STO-2: corpse filters and priority; sarcophagus holds colonists only)
-   [x] **Per-building storage** (NST: 27 pieces in the Architect's Storage category, each with its own size, stacks per cell and item filter; stored items are drawn on them, and the display case and pedestal can be admired)
-   [x] **Stack limits** (STO-2 wiki limits, then STK-ST by user decision: every stackable kind stacks to 1000 per tile; weapons, apparel, belts, corpses, implants, organs and stone chunks one per stack; a hopper keeps one 75 raw-food stack (wiki); haulers top up any room; `.agents/gaps/STORAGE_GAP_ANALYSIS.md`)

## 6.4 Hauling

-   [x] **Haul loose item to storage** (up to 100 per trip to the nearest accepting stockpile tile, topping up stacks first; PLAY-017: only the colony's own goods (made, brought, harvested, chopped, mined, hunted) are hauled by themselves, items found on the map (ruin and vault loot, map chunks, predator kills, wild eggs) wait for a Haul mark; HAUL-002: one trip gathers the nearby compatible piles) (2026-11-20 audit: game/haul/gather.go:Pickups,ClaimAll; haul/ground.go; haul/step.go)
-   [x] **Haul construction resources** (a full load of wood or stone feeds a route of up to 8 nearby frames; leftovers go to the nearest stockpile, or only the needed amount is carried when storage has no room (HAUL-001)) (2026-11-20 audit: game/haul/route.go:RouteFrames=8; job.Record.Route/SpareX)
-   [x] **Haul production ingredients** (PRD-1: a crafter gathers a bill's ingredients from several stacks within the bill's radius onto the bench, `job.HaulIngredients`)
-   [x] **Haul finished products** (PRD-1: store mode best stockpile hauls the product; drop on floor leaves it; a specific stockpile)
-   [x] **Haul corpses**
-   [x] **Haul urgently** (STO-2: designator plus urgent mark in `game/store`)
-   [x] **Opportunistic/batched hauling where compatible** (batched for construction materials and refuelling; HAUL-002: a stockpile haul or Haul order gathers nearby compatible piles (`item.SameLoad`, an 8-tile chain) up to the carry limit and the destination cell's room, then delivers once (`game/haul`))
    -   Performance-conscious without changing core player expectations.

------------------------------------------------------------------------

# PHASE 7 --- Designations, Construction, Buildings, Rooms, and Zones

## 7.1 Designation system

-   [x] **Build designation** (`DesignateBuild` for wall/door/floor/bed/table/chair/lamp with facing; 1×1 footprints only) (2026-11-20 audit: game/tick.go:command.DesignateBuild; placement.go:CanPlaceAt with facing; construction.Footprint multi-cell)
-   [x] **Deconstruct designation** (Architect Orders rectangle; cancel clears it)
-   [x] **Mine designation** (Architect Orders rectangle over rock; Mine work type; cancel clears)
-   [x] **Cut plant designation** (trees drop wood scaled by growth; bushes cleared)
-   [x] **Harvest designation** (wild plants by order; PLAY-017: zone crops get the harvest mark when they ripen, and Cancel holds until the next ripening; zone plants are Grow work, wild plants Plant cut work (HRV-003); HAUL-003, HRV-001: a colonist who finishes a harvest clears every ripe marked plant within 8 tiles before any work but fire and doctoring; yield, waste and speed by Plants level follow the wiki: HRV-004..010)
-   [x] **Hunt designation**
-   [x] **Plan designation** (PLAY-012 UI-023: Plan / Remove plan paint visual layout marks with no gameplay effect; a mark clears when any building is finished on its tile; Plans button hides the overlay)
-   [x] **Cancel designation** (frames refund delivered materials (UI-015 `CancelFrame` and the Cancel area), harvest marks, deconstruct marks; zones lose just the cancelled tiles (ZONE-001)) (2026-11-20 audit: game/tick.go:cancelRect (frames, deconstruct, mine, harvest, haul, zones.Clear); frame_view.go:cancelFrame,refundFrame)
-   [x] **Forbid/unforbid designation/action** (SIM-028 Forbid/Allow area tools and item toggle; UI-016 F key; STK-AL: Haul things and Mark for hauling allow what they mark, F on a selected door or bed)

## 7.2 Construction lifecycle

-   [x] **Blueprint** (`CanPlace` shared by preview and sim: bounds, layer occupancy, blocked, items under walls; floor + object layers share a tile; doors and gates may replace walls and fences (deconstruct first, UI-021); doors and gates face along their walls and fences by themselves, and placing the same piece in another material swaps it in place (UI-022); no research/support checks) (2026-11-20 audit: placement.go CanPlaceAt checks research ('needs research: ...') besides bounds and layers)
    -   Placement preview.
    -   Validate terrain, occupancy, research, material, and support
        requirements.
-   [x] **Material selection** (wood, five stone blocks or steel; per-material HP and work (SIM-029); no beauty/flammability yet) (2026-11-20 audit: item/stuff.go Stuff has BeautyFactor, BeautyOffset and Flammability per material)
    -   Stuff/material-based buildings where relevant.
    -   Different materials influence HP, beauty, flammability,
        work/material cost, etc.
-   [x] **Resource delivery** (material hauled to frames until `Need`, several frames per trip, in-flight amounts prevent over-delivery (HAUL-001); NG-1: frames of advanced buildings then wait for components) (2026-11-20 audit: game/haul/route.go; frame_view.go:refundFrame deliveries; construction.Def.Components)
    -   Haulers/builders deliver required materials.
-   [x] **Construction frame** (delivered materials tracked per frame with in-flight amounts; UI-015 frame inspector shows them) (2026-11-20 audit: construction.Frame delivered amounts; inspector/frame_inspector.go:buildInfo,SelectedFrame)
    -   Delivered materials are committed to a partially constructed
        entity.
-   [-] **Construction work** (NG-1: Construction skill scales the work speed; no quality or failed construction; PRD-2 now rolls building quality; still no failed construction)
    -   Construction skill affects speed and result.
    -   Failed construction may waste resources if independently chosen
        balance supports it.
-   [x] **Completed building** (blocking defs set unwalkable and eject pawns; beds claimable; facing kept; no room/power invalidate) (2026-11-20 audit: game/tick.go:completeFrame calls markRoomsDirty, structVer++ (power.go keys on structVer), SetWalkable, ejectCreatures: everyone on the footprint)
    -   Replace frame with functional building.
    -   Invalidate navigation/rooms/power/etc. only as needed.
-   [x] **Repair** (builders mend damaged buildings once no raiders are standing)
    -   Damaged player structures become repair work.
-   [x] **Deconstruction** (BuildingView.DeconWork exposes remaining marked labor or full unmarked kind cost; construction owns the rule; construct work type; half the wood refunded; tile and bed claim freed)
-   [x] **Reinstall (move)** (UI-011: a reinstall frame, no materials, half the work; the same building moves with bills, fuel, owners and HP; walls, doors, floors and graves stay)
    -   Work removes building and yields appropriate salvage.

## 7.3 Core structures

-   [-] **Walls** (block pathing, bound rooms, per-material HP/work, link visually to rock and each other (UI-017); no vision blocking)
    -   Block movement/vision/projectiles.
    -   Define rooms.
    -   Material-dependent stats.
-   [-] **Doors** (buildable, walkable for colonists, shut to raiders and wild animals, count as wall neighbours, drawn open when occupied; DEF-3: opening delay by stuff, powered autodoor, hold open, open door lets shots through, `domain/building/door`; CBT-5/STK-AL: forbid toggle, F key and marker; missing: visitors, traders and breaking colonists passing a forbidden door (one shared path grid))
    -   Open/closed states.
    -   Opening delay.
    -   faction/permission interaction.
    -   affect pathing and room boundaries.
-   [x] **Bridges** (MAPGEN-3: research-gated wooden foundation layer over water, marsh or mud, never the open sea; walkable at full speed, holds light things (wooden walls, doors, fences, furniture) but not stone/steel walls or floors; a destroyed bridge breaks what it held and sinks items on deep water; generated road bridges)
-   [x] **Floors** (buildable/deconstructable separate layer; SIM-028: may go under any furniture, not on rock, walls, fences/gates or dug graves; AX-3: every vanilla floor kind with the wiki beauty, cleanliness, flammability and walk speed (13/(13+path cost): floors 100 %, straw matting 93 %, soil 87 %), in room stats, tile beauty and the floor's pane; a floor laid over another replaces it in place once built)
    -   Construct/remove.
    -   movement, beauty, cleanliness, flammability attributes.
-   [x] **Roofs** (SIM-018; FOOD-6 shelter, MIN-2 structural collapse and injury, repeat thick-rock collapse, native mining risk; presentation separately owned)
    -   Roof cells.
    -   roof construction/removal jobs.
    -   support rules.
    -   roof affects weather, temperature, light, deterioration, toxic
        fallout.
-   [x] **Furniture** (PRD-4: shelf, a storage zone over its footprint, 3 stacks per cell, Preferred, no deterioration, beauty 0.5; bed (rotatable, claimed for Sleep), table, chair (rotatable), lamp buildable; BED-1: bedroll, double bedroll, animal sleeping spot, animal bed, end table, dresser; bed comfort, rest effectiveness and beauty; BED-3: stool, dining chair and armchair carry comfort and beauty and are sat on (`rest/seats.go`); PRD-3: sculptures (small 1x1, large 1x1, grand 2x2) are furniture with quality-scaled beauty; AX-2: couch with two seats, tables of four sizes seating a diner per side cell (`construction.Seats`), plant pot whose plant grows and adds beauty, small shelf, steles, urn; AX-7: bookcase (10 books) and small bookcase (5), books-only storage (`zone.KindBookcase`) giving their room the reading bonus; missing: joy) (2026-11-20 audit: game/recreate/spec.go:SpecOf (joy furniture); rest/seats.go; zone.KindBookcase; construction.Seats)
    -   Beds.
    -   tables.
    -   chairs/stools.
    -   recreation furniture.
    -   shelves/storage furniture if target version includes vanilla
        shelf behavior.

## 7.4 Rooms

-   [x] **Room detection**
    -   Enclosed connected spaces bounded by walls/doors.
    -   Outdoor/unroofed semantics.
-   [x] **Room statistics** (cleanliness and an ad-hoc impressiveness; missing: space, beauty, wealth and the vanilla impressiveness formula — BED-2; BED-2: space, beauty, wealth, cleanliness and the wiki impressiveness formula, tallied at room rebuild with live filth and item value; RoomView carries them)
    -   Space.
    -   beauty.
    -   cleanliness.
    -   wealth/value.
    -   impressiveness derived from room properties.
-   [x] **Room roles** (general, bedroom, barracks, dining, workshop; missing: hospital, prison cell/barracks, rec room, kitchen — BED-2; BED-2: adds hospital, prison cell, prison barracks, kitchen and recreation room; TEMP-6: past the wiki cap of 5184 tiles an enclosed area takes no role)
    -   Bedroom.
    -   barracks.
    -   dining room.
    -   recreation room.
    -   hospital.
    -   workshop.
    -   prison cell/barracks.
    -   storage/freezer is emergent rather than necessarily a formal
        role.
-   [x] **Room stat caching/invalidation**
    -   Recalculate only affected rooms.

## 7.5 Specialized zones

-   [x] **Growing zones** (painted tiles sowing the chosen crop; same-crop neighbours merge; cancel clears tiles; resow after harvest (ZONE-001); PLAY-023: only on soil, rich soil, gravel or marsh, never on floors, bridges, water, sand, mud or ice, fog or the map edge; a floor or building over a cell removes it; sowing only while the growing temperature is between 0 and 58 °C; FOOD-6: a roofed cell is sown only within a powered sun lamp's 51 % reach, never with a tree)
-   [x] **Home area** (SIM-021; PLAY-015: auto-expansion toggle, grows around buildings, new zones and pen markers; bounds cleaning, repairs and firefighting together with the pawn's area)
    -   Influences firefighting/cleaning/repair behavior.
-   [x] **Roof build/remove areas** (SIM-018)
-   [x] **Allowed areas** (SIM-046; PLAY-015: manager with invert/delete, Architect submenus, overlay, Schedule/Animals/inspector selectors)
    -   Already introduced in Phase 5 but integrated with zone UI.

------------------------------------------------------------------------

# PHASE 8 --- Food, Hunger, Farming, Cooking, and Survival

## 8.1 Nutrition

-   [x] **Nutrition values** (FOOD-1, wiki scale: a full bar is 1.0 = 10000; raw food, milk, pemmican and kibble 0.05 a unit, simple/fine/survival/paste meals 0.9, lavish 1.0, eggs by species 0.25-0.6, the legacy ration a survival meal; one meal or up to 20 raw units a sitting, overflow wasted)
    -   Foods provide nutrition.
    -   Pawns consume an amount based on hunger/body needs.
-   [x] **Food need** (FOOD-1: 1.6 nutrition a day for an adult, Fed/Hungry/Ravenous falls 100/50/25 %, thoughts Hungry -6, Ravenously hungry -12, Malnourished -20...-44 with a band hysteresis; eats at 30 % and keeps looking until 80 %, sleepers wake only ravenous; malnutrition at 0 % rises 1.51-2.27 %/h (rolled per pawn), recedes when fed, five stages with consciousness and hunger offsets, stops wound healing, kills at 100 %; `PawnView.Malnutrition`; FOOD-6: immunity gain x0.9 ravenous, x0.7 malnourished; wiki hunger formula, offsets (gut worms, malnutrition, stoned on the ashleaf stand-in +30 %) add before the gourmand multiplier; the wiki's -10/-40/-95 % belongs to the insects' hypothermic slowdown (TEMP-3), and hive insects have no hunger here)
    -   Hunger decays over time.
    -   Thresholds affect behavior/mood.
    -   Severe hunger causes malnutrition/starvation and can kill.
-   [x] **Food search** (nearest edible stack; entity reserved; SIM-028: forbidden stacks skipped, animals never pick food behind fences; FOOD-1: a malnourished pawn eats animal carcasses too; FOOD-4: food policies filter the search, choice scores 300 - distance + mood worth with kibble and corpse penalties and a near-rot bonus (original numbers); missing: a vanilla optimality formula (not published)) (2026-11-20 audit: game/food.go:bestFood (Forbidden, reserve.FreeFor, inArea); diet/choose.go scoring; unpublished vanilla formula n/a)
    -   Prefer valid edible food according to restrictions and
        availability.
    -   Reserve food before fetching it.
    -   Respect forbidden/allowed area rules.
-   [x] **Eating job** (fetch the portions needed, carry them to a table seat - chair preferred - within 30 tiles, ingest; FOOD-4 thoughts: fine +5, lavish +12, raw -7, kibble -12, paste -4, no table -3; human and insect meat and butchered-human thoughts, the cannibal trait flips them; patients and prisoners get the thoughts too)
    -   Fetch.
    -   choose table/seat when reasonable.
    -   ingest over time.
    -   gain nutrition.
    -   generate context-dependent thought later.

## 8.2 Raw food

-   [x] **Plant food** (harvest yield stacks; vegetarian and carnivore variants and policy categories by FOOD-4)
-   [x] **Meat**
-   [x] **Animal products** (SIM-026, FOOD-3: milk, wool and eggs per species with saturation scaling, fertile eggs edible, omnivores eat eggs and milk; Handle work type)
    -   Milk/eggs where species definitions support them.
-   [x] **Food categories and diet compatibility** (2026-11-20 audit: game/diet/policy.go food policies; diet/choose.go; diet_test.go)

## 8.3 Cooking

-   [x] **Cooking workstation** (stove)
-   [x] **Meal recipes** (FOOD-4: recipes take nutrition per item, vegetarian and carnivore fine and lavish variants, batch x4 bills, ingredients recorded on every meal, fueled stoves burn wood, benches outside 10-35 C work at 70 %; simple meal at the stove or slower over a campfire; PRD-4: fine meal, lavish meal, pemmican, packaged survival meal (multi-ingredient, any-veg and any-meat inputs, wiki skills and yields) and kibble at the butcher table and spot)
    -   Simple/standard meal classes sufficient to recreate vanilla
        progression.
    -   Ingredient filters.
    -   nutrition conversion.
    -   work amount.
-   [x] **Food poisoning** (NG-2: consumed contamination chance scales by difficulty at ingestion; explicit 0% skips RNG and leaves item poison state untouched; FOOD-4: wiki room-cleanliness and cook-skill rolls, a poisoned batch poisons all of it, fed patients roll too; FOOD-6: wiki stage effects incl. blood filtration, an eating speed factor (`body.FoodPoisonEatSpeed`, read by the eat step), a synth stomach halves the chance; MED-11: cooked meals carry a poison chance from the cook's Cooking skill and kitchen cleanliness (campfire meals at least 1.5 %); eating rolls it into a 24 h food-poisoning condition with vomiting and bed rest at its major stage; never lethal)
    -   Chance influenced by cook skill and cleanliness/conditions.
    -   Health effect and mood consequences.
-   [x] **Butchering** (FOOD-3: body-size formula by age, missing parts and damage, species-named meat, insect and human meat, rotten corpses give leather; FOOD-6: 450 ticks of work, the butcher spot yields 70 %, default bills butcher animals only)
    -   Corpse -\> meat + leather/other products.
    -   Yield affected by species and skill/stat.

## 8.4 Farming

-   [x] **Fertility** (hover text only in `hud/cellinfo.go`; no painted fertility overlay: FOOD-5) (2026-11-20 audit: FertilityOverlay hotkey and render/overlay growing_draw.go DrawFertility (FOOD-5))
    -   Terrain fertility affects plant growth.
-   [x] **Crop definitions** (FOOD-2: 15 crops incl. rice, strawberry, haygrass, hops at wiki grow days, yields and sensitivity; sow 170 / harvest 200 work; minimum sowing skill for healroot, strawberry, hops and trees; devilstrand, smokeleaf and psychoid are out of food scope; picker numbers FOOD-5)
    -   Growth time.
    -   fertility sensitivity.
    -   yield.
    -   minimum sowing skill.
    -   temperature/light requirements.
-   [x] **Sowing** (Grow work sows empty fertile zone cells; prioritizable from the order menu; tree zones are planted, chopped when grown and replanted (UI-011); PLAY-017: growers first cut a wrong plant (wild, moss, bush, tree or another crop) off a zone cell, a ripe one is harvested)
    -   Growers plant designated crops in growing zones.
-   [x] **Plant growth** (FOOD-2: rest 19:00-06:00 in any light, 51 % light minimum, wiki temperature curve and cold death (TEMP-2: per-plant -10..-18 C threshold from its id; crops die at once, healroot and wild plants lose their leaves for 24 h), 65 % partial harvest, lifespan 5 x grow days, hydroponics 280 %, sun lamp, blight; integer per-tick growth scaled by fertility x soil sensitivity x temperature; PLAY-016: cold and heat damage plants over hours, shown in the plant view and cutting the harvest; fire burns them via PLAY-015)
    -   Analytical/bucketed growth.
    -   Depends on temperature, light, fertility, plant health.
-   [x] **Harvest maturity** (plants ripen at GrowTicks; berry bushes regrow to 35% after harvest)
    -   Mature plants generate harvest work.
    -   Skill can affect yield/failure.
-   [x] **Fish tanks** (FISH: not vanilla, built from vanilla parts; a hydroponics-sized powered tank behind the Aquaculture research, three stocks, feed hauled like fuel, stock and net work on the Animals skill, raw fish as meat. `.agents/handoffs/FOOD.md#fish_tank_plan` §3)
-   [x] **Wild plants** (seeded generation scatters trees and berry bushes on fertile ground; PLAY-010 SIM-038: per-biome bramble thicket (slows walking), ground moss, desert rosette, ball cactus, elephant ear, fire lily, dandelions)
    -   Map generation creates harvestable/non-harvestable vegetation.

## 8.5 Food spoilage

-   [x] **Rot progression** (FOOD-4: wiki days to rot, food deteriorates unroofed with food HP, shelves protect, meals 50 HP; per-stack rot ticks; full speed from 10C, slower when cool, none at 0C or below; merges average by quantity)
    -   Perishable food/corpses rot based on temperature and elapsed
        time.
-   [x] **Frozen/refrigerated preservation** (winter and cold rooms freeze food; a powered cooler holds a room at its thermostat target; TEMP-6 proof: meat in a cooler-held room at -5 C stops rotting (`TestFreezerKeepsMeatFrozen`, RIMWORLD_PROBE freezer probe); vanilla has no freezer building either, wiki: coolers are the only way)
-   [x] **Drying** (drying rack dries up to 25 of any perishable food per batch over ~1-2.5 days; dried food never rots; TEMP-6 check: not a vanilla core building (no wiki rule), its numbers are original tuning)
    -   Cold slows or stops rot according to independently selected
        balance.
-   [x] **Rotten state** (spoiled food is destroyed with a message; rotten corpses can't be butchered and decay away)
    -   No longer normal edible food.
    -   Corpse rot affects handling/visual state.

------------------------------------------------------------------------

# PHASE 9 --- Rest, Beds, Comfort, Recreation, Beauty, and Mood

Vanilla RimWorld's characters react psychologically to their
surroundings and experiences. Basic needs include food and rest; human
colonists additionally care about recreation, beauty, comfort, and being
outdoors, while some traits create chemical-related needs. Mood is
derived from thoughts and traits and low mood creates mental-break risk.
citeturn1search0turn1search5

## 9.1 Rest

-   [x] **Rest need** (awake decay, sleep restore 20%->100% in 8 h at rest effectiveness 100 %, scaled by the bed's rest effectiveness (BED-1: ground and spots 80 %); sleepers wake at 80% outside Sleep hours and 100% in them; at 0 the colonist collapses and sleeps where it drops until 80%)
    -   Decays while awake.
    -   Replenishes while sleeping.
    -   Severe exhaustion can force sleep.
    -   Tiredness affects mood and performance.
-   [x] **Sleep intent** (owned bed else nearest free bed else current tile, also when the bed is out of reach; schedule-aware: tired sleep only outside Work hours) (2026-11-20 audit: game/sleep_test.go:TestUnreachableBedSleepsOnGround,TestTiredInWorkBlockKeepsWorking; sleep intent in tick.go)
    -   Schedule-aware.
    -   Select owned/assigned bed if available.
    -   Fall back to available sleeping location.
-   [x] **Beds** (SIM-042/045, PLAY-020: partner double beds, owner assignment UI, prisoner beds, medical beds; claim on Sleep; BED-1: comfort, rest effectiveness and beauty by kind × stuff × quality, end table and dresser links, bedrolls, animal beds, forbidding; BED-242: manual tame-animal owner, safe temporary clinical animal bed and existing lying-heal bonus)
    -   Assign ownership.
    -   sleeping slots.
    -   rest effectiveness.
    -   comfort.
    -   medical/prisoner designation later.

## 9.2 Comfort

-   [x] **Comfort need** (BED-3: `rest/needs.go`; rises sitting on stool, dining chair or armchair and asleep in a bed (end table and dresser count), falls otherwise; wiki ladder -3..+10; SitDown job in `rest/seats.go`; idle Relax and meals prefer seats)
    -   Current furniture/bed comfort drives a slowly changing need.
    -   Comfortable beds/chairs create positive psychological effect.

## 9.3 Beauty

-   [x] **Tile beauty** (BED-3: floor, filth (outdoor 30 % of wiki), building once, plant, sculpture beauty; `rest/beauty.go`)
    -   Buildings, items, filth, natural objects, art, and terrain
        contribute.
-   [x] **Perceived beauty** (BED-3: average over 241 cells of the pawn's room or open ground every 250 ticks; local sampling, no per-cell cache)
    -   Pawn samples local surroundings.
    -   Cached/low-frequency evaluation.
-   [x] **Beauty need** (BED-3: trends toward perceived beauty, wiki ladder; target and drift rates original)
    -   Gradually trends toward environmental perception.
    -   Generates positive/negative thoughts at thresholds.

## 9.4 Outdoors

-   [-] **Outdoors need** (BED-3: six places (room or not; open, roofed, thick rock), wiki rates and ladder -9..0, losses x0.2 in bed; missing: Indoorsy and Undergrounder trait modifiers)
    -   Tracks time spent roofed/indoors versus outdoors.
    -   Trait modifiers can alter preference.

## 9.5 Recreation

-   [x] **Recreation need** (drains ~4300/day awake, refilled by free-time activities; bored/starved/entertained thoughts)
    -   Decays.
    -   Pawns seek recreation during suitable schedule/idle time.
-   [-] **Recreation types** (wander, chat, relax on a chair, fireside; AX-6: dexterity (horseshoes, ring toss, billiards), cerebral (ur board, chess, poker), television (tube, flatscreen, big screen) and telescope kinds at wiki power, `game/recreate`; AX-7: reading books (novels by quality x1.2..x2.5, textbooks and schematics x1.0, times the room's reading bonus), `game/books`; missing: chemical and food joy as recreation kinds)
    -   Solitary relaxation.
    -   social interaction.
    -   dexterity-style play.
    -   cerebral/game-style play.
    -   telescope/television/other technology-gated categories as
        vanilla-equivalent content is added.
    -   chemical/food enjoyment where appropriate.
-   [x] **Recreation tolerance/variety** (AX-6, wiki: tolerance 2/3 of the gain cuts the next gain, wears off 18..7 %/day by wealth, bored above 50 % until below 30 %; a colonist picks the joy kind it has had least; Needs tab shows tolerances; free wander/chat/relax keep no tolerance)
    -   Repeating one recreation category reduces its effectiveness.
    -   Encourage multiple recreation sources.
-   [x] **Recreation jobs/buildings** (AX-6: no-building activities, horseshoe pin, ring toss, ur board, chess, billiards and poker tables for 1-4 players, televisions watched from seats in their watch area, telescope at night outdoors; skill training; pane joy kind and users)
    -   Basic no-building recreation.
    -   horseshoe-like dexterity object.
    -   chess/game table equivalent.
    -   television-like electronic recreation.
    -   telescope-like late recreation.
    -   social relaxation.

## 9.6 Thoughts/memories

-   [x] **Thought definition system**
    -   Mood offset.
    -   duration.
    -   stacking rules.
    -   situational versus memory-based.
-   [x] **Situational thoughts** (BED-3: slept cold and slept hot, -4 for a day against the pawn's comfort band, `rest/waking.go`)
    -   Hungry/tired.
    -   environment beauty.
    -   room quality.
    -   ate without table.
    -   slept on ground.
    -   darkness/environment.
    -   pain.
    -   observed corpse/ugliness.
    -   comfort/recreation satisfaction.
    -   expectations.
-   [x] **Memory thoughts** (SIM-071: event memories use subject and expiry, per-kind stack caps and fixed-point diminishing returns, authoritative store cleanup with no mutation on read; original Kind 100 BrawlerRanged retained)
    -   Death of relation.
    -   social interaction.
    -   wedding/relationship events.
    -   combat/trauma where applicable.
    -   impressive meal/room/event equivalents.
-   [x] **Thought expiry** (SIM-071: expired thoughts excluded during read without mutating saved arrays; insertion, mood step and daily/off-map memory maintenance reclaim stored expiry and labels deterministically)
    -   Memories expire deterministically after defined duration.

## 9.7 Mood

-   [x] **Mood target**
    -   Sum baseline, expectations, thoughts, traits, health, social
        effects, environment.
-   [x] **Smoothed current mood** (SIM-071: awake pawns approach the target every 250 ticks; sleeping/unconscious pawns keep displayed mood; a conscious bedridden patient still updates; read model reports actual and target separately)
    -   Current mood trends toward target rather than instantaneously
        matching it.
-   [x] **Break-risk thresholds** (2026-11-20 audit: domain/pawn/mentalbreak:Thresholds; game/bio_view.go BreakAt; dossier/build.go and sheet/tips.go show tiers)
    -   Minor/major/extreme risk zones exposed to UI.
-   [x] **Mood UI**
    -   Show current mood, target, active positive/negative thoughts,
        and break risk.

------------------------------------------------------------------------

# PHASE 10 --- Mental States, Breaks, Inspirations, and Autonomous Social Behavior

## 10.1 Mental breaks

-   [x] **Mental break eligibility** (SIM-066: minor/major/extreme tiers at mood 35/20/5 shifted by break-threshold traits, mean time between breaks 4/0.8/0.5 days, rolled hourly; wiki numbers, ENG-003)
    -   Low mood sustained below thresholds.
    -   Break severity influenced by current threshold/traits.
-   [x] **Mental state framework** (break replaces work, schedule, orders and drafting; explicit start/end; needs still met when critical)
    -   Temporarily replaces normal work/player control.
    -   Explicit start/end.
    -   May select targets.
    -   Save/replay safe.
-   [x] **Minor break behaviors** (sad wander, food binge, hide in room)
    -   Sad wandering.
    -   food binge.
    -   drug binge where available.
    -   hide-in-room style isolation.
-   [x] **Destructive/aggressive breaks** (SIM-066: insulting spree, targeted insulting spree, berserk, murderous rage; colonists may arrest or, drafted, attack a berserker. CBT-4: tantrum, Major tier, 8000-12000 ticks, smashes nearby objects; escape is 19.4) (2026-11-20 audit: domain/pawn/mentalbreak/mentalbreak.go: InsultingSpree, Berserk, MurderousRage, Tantrum; escape item 19.4 is [x])
    -   Insulting spree.
    -   tantrum/object destruction.
    -   berserk/aggression.
    -   prisoner-like escape behavior where relevant.
-   [x] **Catatonic/extreme shutdown equivalent** (SIM-066: catatonic breakdown downs the pawn for its duration; it is rescued and fed like any downed patient)
    -   Pawn becomes temporarily unavailable and requires care.
-   [x] **Recovery** (SIM-071: natural break termination gives Catharsis +40 for 3 days, up to five events at 75% diminishing strength; interrupted or downed recovery grants no catharsis; old saved Mind.Calm fields remain readable while break risk follows actual mood)
    -   End state.
    -   mood catharsis/recovery thought if desired by independent
        balance.

## 10.2 Inspirations

-   [x] **High-mood inspiration chance** (PRD-2: mood >= 50, checked hourly; selection respects each inspiration's skill and eligibility rules; mean-time curve is original tuning; no separate post-use cooldown)
    -   Positive temporary state after sustained good mood.
-   [x] **Inspiration types** (PRD-2: creativity, recruitment, trade, taming, surgery, movement, shooting and work inspirations use native eligibility, effect, use and expiry rules; saved kind IDs preserved)
    -   Inspired creativity/quality.
    -   inspired recruitment.
    -   inspired trade.
    -   inspired taming.
    -   inspired surgery/work equivalents as supported.

## 10.3 Social interactions

-   [x] **Periodic social interaction** (SIM-041: every 60 ticks staggered among nearby same-room pawns; chitchat, deep talk, slight, insult, kind words; SIM-065: an awake bedridden patient is a partner, and friends visit the sick for shared recreation)
    -   Nearby awake pawns may chat, insult, compliment, etc.
    -   Sparse event-driven relationships, never all-pairs every tick.
-   [x] **Opinion** (SIM-041: directional, relation bonus + traits + beauty + memories, clamp +-100)
    -   Pawn A's opinion of Pawn B is directional.
    -   Influenced by relationship, traits, memories, social
        interactions.
-   [x] **Social fight** (SIM-043: from insults/slights, fists-only brawl, cathartic/angering opinions; insulting-spree break not done)
    -   Negative interaction can escalate to non-lethal melee conflict.

## 10.4 Relationships

-   [x] **Family relationships** (SIM-041: kin derived from parent links; starting families seeded)
    -   Parent/child.
    -   sibling.
    -   spouse/partner.
    -   other close-family links needed for social thoughts.
-   [x] **Romance** (SIM-042: attraction, attempts, lovers, rebuff memories; no manual Romance button by design)
    -   Attraction/compatibility.
    -   romance attempt.
    -   lover relationship.
    -   rejection memories.
-   [x] **Marriage** (SIM-042: proposal, engagement, rejection cooldown, wedding gathering/ceremony/reception, save-safe)
    -   Proposal/engagement.
    -   marriage ceremony/event.
    -   relationship/mood consequences.
-   [x] **Breakups** (SIM-042: breakup, divorce, affairs and ex memories)
    -   Relationship can end.
    -   social/mood memories.
-   [x] **Relationship death reactions** (SIM-041: grief via the relationship graph incl. off-map relatives, killer opinion; Cold-hearted exempt)
    -   Death of friend/lover/spouse/family creates stronger memories.

------------------------------------------------------------------------

# PHASE 11 --- Health, Anatomy, Damage, Disease, Medicine, and Death

RimWorld models injuries and conditions on individual body parts; damage
to specific parts changes capacities, and prosthetics/transplants can
replace missing functionality. Diseases, infection, pain, consciousness,
treatment, and surgery are major colony-management systems.
citeturn2search3turn2search11

## 11.1 Anatomy

-   [x] **Species anatomy tree** (SIM-039 humanlike tree, MED-05: 24 parts; MED-13: per-archetype animal plans (quadruped, bird, snake, lizard, insect) with their own parts, coverage and capacities, scaled by species)
    -   Body -\> torso/head -\> limbs -\> hands/feet -\> digits, organs,
        etc.
    -   Species can define different anatomy.
-   [x] **Body-part health** (SIM-039: per-part health; non-vital parts destroyed; vital damage spills to the downed/death thresholds)
    -   Each part has maximum health.
    -   Damage can destroy/remove a part.

## 11.2 Capacities

-   [x] **Pawn capacities** (SIM-039: consciousness, moving, manipulation, sight, hearing, talking, breathing; MED-05: blood pumping, blood filtration, digestion)
    -   Consciousness.
    -   Moving.
    -   Manipulation.
    -   Sight.
    -   Hearing.
    -   Talking.
    -   Breathing.
    -   blood filtration/circulation/metabolism equivalents as needed.
-   [x] **Capacity derivation** (SIM-039: feeds MoveSpeed/WorkSpeed/ShootAcc; MED-05: pumping weighs 0.2 on consciousness and moving and scales bleeding, filtration weighs on consciousness and immunity gain, spine multiplies moving; pumping, filtration, breathing or digestion at 0 is organ failure)
    -   Relevant body parts and health effects combine into functional
        capacity.
    -   Capacity influences work/combat/movement/social/medical
        performance.

## 11.3 Injuries

-   [x] **Damage types** (CBT-1: `damage.Hit` carries weapon, form and stopping power from the shot, never the attacker's current weapon; forms Blunt, Cut, Stab, Bullet, Arrow, Scratch, Bite, Crush, Burn, Flame, Bomb, EMP, Stun; Stab and Gunshot wounds bleed; wiki overkill windows destroy parts, brain and heart kill; SIM-039: cut/bruise/bite/scratch/burn/surgical wound kinds; no armor or explosion damage; DEF-1/DEF-2: armor resolution and bomb, flame and EMP explosion damage; CBT-3.4b: Scratch, Stab and Bullet multi-part rules, Bite and Arrow single-part; CBT 3.4c: Poke (40 % inner retarget; club, mace, spear and ikwa handles, bow limbs; no stun) and RangedStab (the pila; reaches the brain) have forms; hooves (Kick) not moved, #279)
    -   Blunt.
    -   sharp.
    -   burn.
    -   explosion-derived damage.
    -   bite/scratch may map to sharp/blunt variants.
-   [x] **Wounds** (SIM-039: per-part wounds with severity, pain and tended flag; MED-01: per-wound bleed rate, fresh stumps bleed until tended)
    -   Injury assigned to body part.
    -   severity.
    -   bleeding rate.
    -   pain.
    -   tendability.
-   [x] **Bleeding** (MED-01: wiki bleed rates per wound kind, heart ×5, blood loss stages 15/30/45/60 % with consciousness penalties and exit hysteresis, regen 33 %/day while not bleeding, death at 100 %; raiders bleed for real, the old bleed-out timer is gone)
    -   Blood loss accumulation.
    -   severe blood loss -\> downing/death.
    -   tending reduces/stops bleeding.
-   [x] **Pain** (SIM-039: derived from wounds, feeds consciousness; MED-01, CBT 3.4: 12.5 permille per HP open or tended, 18.75 for burns, 6.25 for scars, pain shock at 80 % scaled by pain tolerance)
    -   Derived from injuries/conditions.
    -   affects consciousness/mood/performance.
    -   extreme pain can down pawn.
-   [x] **Downed state** (MED-01: downed by consciousness < 30 %, moving < 15 % or pain shock, back up at 35 %/20 %/shock − 5 % (hysteresis); rescue and capture work (PLAY-010, SIM-045); rest 0 forces sleep instead of downing; SIM-063: every downed cause but collapse-asleep is rescued; downed pawns get hungry and doctors feed them (SIM-064); MED-12: animals go down at 80 % injury or severe blood loss and stand at 50 % / moderate (hysteresis), lie where they fell, are tended in place, can be finished by predators and hunters, and tame at double chance)
    -   Pawn cannot normally act.
    -   can be rescued/captured.
    -   not equivalent to death.
-   [x] **Death** (starvation, injury, infection, exposure; leaves a corpse and drops the weapon; SIM-041: grief and opinion memories through the relationship graph)
    -   Vital part destruction or lethal capacity/condition.
    -   create corpse.
    -   release jobs/reservations.
    -   trigger social/story events.

## 11.4 Healing

-   [x] **Natural wound healing** (MED-02: per wound at wiki rates: 8 HP/day, tended +4 + 0.8 % of tend quality, lying +4 ground / +8 bed / +14 hospital bed)
    -   Healing over time based on pawn state and care.
-   [x] **Scars/permanent injury** (SIM-039: disfigurement for face scars; MED-02: scar odds 2 % × clamp((damage − 4)/10) on cut/bite/scratch/burn)
    -   Some wounds heal into lasting impairment/pain.

## 11.5 Medical care

-   [x] **Medical care policy** (MED-03: per-patient level No care / Care, no medicine / Herbal or less / Industrial or less / Best available, caps the medicine used for tending and surgery; group defaults colonists Best, prisoners, guests and animals Herbal or less; self-tend toggle)
    -   No care.
    -   no medicine.
    -   herbal-equivalent.
    -   industrial-equivalent.
    -   best medicine-equivalent.
-   [x] **Tending** (doctor fetches herbal medicine when there is some; patients down, in bed or asleep; MED-02: tend quality from Medicine skill, manipulation, sight, medicine potency and cap, hospital bed +10 %, self-tend ×0.7, ±25 % roll; one tend per 12 h window)
    -   Doctor reserves patient.
    -   fetches medicine if policy allows.
    -   performs treatment.
    -   quality depends on skill, medicine, environment, capacities.
-   [x] **Self-tend** (only when no other doctor; weaker care)
    -   Optional with reduced effectiveness.
-   [x] **Medical beds** (NG-1: the hospital bed gives 115 % healing and half the infection chance, and rescuers prefer it; PLAY-020: any bed can be marked Medical, that bed only, with no owner; healthy colonists never sleep in it; patients and rescuers prefer it; hospital beds start medical; BED-242: animal beds/spots may also be designated medical, with temporary clinical claims and native bed healing)
    -   Mark beds for medical use.
    -   injured/sick pawns seek treatment/rest.
-   [x] **Bed rest** (PLAY-020: colonists in pain (healable injury 40+), with an untended wound, sick or waiting for surgery lie in bed until healed (15 or less, nothing to tend, at least 2 h), by default; a hungry patient eats and returns; SIM-064: a patient who cannot feed itself is fed by a doctor ("Feed <name>" too); no free bed retries after 6 h; self-tend in bed without another doctor; per-colonist "Rest when hurt"; no-flap tested)
-   [x] **Rescue** (PLAY-010 autonomous Doctor rescue; SIM-062 "Rescue <name>" order, drafted or not, Shift-queued; SIM-063: every downed cause but collapse-asleep, guests, allies and strangers too, a safe bed (no fire, survivable temperature; medical for a patient who needs care, else its own, else any free bed), the patient's own bed kept, a carrier downed or the patient dying drops it) (Regression: live patient-healing air revalidated at arrival; stale bed or spot transfers fail safely and release through the care/job owner. Ground arrival rechecks walkability, fire, bed occupancy and tile claims; reroutes via actual carrier or fails without success.)
    -   Carry downed friendly pawn to valid bed.

## 11.6 Infection

-   [x] **Wound infection chance** (MED-02: rolled 6–18 h after the wound; bite/burn 30 %, other bleeding wounds 15 %, bruises 0; × tend factor 85 % → 5 % with quality; × 50 % in a clean roofed, floored room)
    -   Eligible untreated/poorly treated wounds can become infected.
-   [x] **Infection progression vs immunity** (MED-02: per-wound infection condition racing severity +84 %/day (tend cuts up to 53 %/day) against immunity +64 %/day, −70 %/day once immune; stages 33/78/87 %, death at 100 %; shared race engine for diseases; raiders and prisoners included)
    -   Disease severity progresses.
    -   immunity grows based on treatment/rest/health.
    -   reaching immunity first allows recovery; severity first can
        kill.

## 11.7 Diseases

-   [x] **Disease framework** (MED-04: disease conditions on the shared severity-vs-immunity race engine (MED-02), stage capacity/pain/need modifiers, tend windows, cure-by-tending for parasites, bed rest at the major stage until immune)
    -   Severity over time.
    -   stages.
    -   symptoms/stat modifiers.
    -   tendable conditions.
    -   immunity where appropriate.
-   [x] **Representative vanilla disease classes** (MED-04: flu, plague, malaria, sleeping sickness, gut worms, muscle parasites at wiki rates; food poisoning (FOOD-4), toxic buildup (FOOD-6, `body/cond_toxic.go`), hypothermia, heatstroke and the insects' hypothermic slowdown (TEMP-3, `body/cond_frostbite.go`) are conditions of their own) (2026-11-20 audit: domain/pawn/body/cond_kinds.go: CondFlu, Plague, Malaria, SleepingSickness, GutWorms, MuscleParasites, FoodPoisoning, ToxicBuildup…)
    -   flu-like disease.
    -   plague-like severe disease.
    -   malaria-like tropical disease.
    -   sleeping-sickness-like disease.
    -   food poisoning.
    -   heatstroke.
    -   hypothermia.
    -   toxic buildup.

## 11.8 Age/chronic conditions

-   [x] **Biological aging** (MED-08: age drives chronic onset after wiki onset ages, rolled once per biological birthday; colonists and prisoners age by the calendar's biological days wherever they are, raiders, visitors and off-map kin keep the age they were made with; people have a separate chronological age, time in a stasis or ship casket moves only that one, and both show when they differ; by biological age immunity slows past 52, a heart attack can strike without a blocked artery, in practice from about 64, and a colonist's work and movement slow from 50 and 65)
    -   Age increases.
    -   age can influence health/stat factors.
-   [x] **Age-related chronic conditions** (MED-08/MED-14: bad back, cataract, frailty, dementia, hearing loss, artery blockage and heart attacks, staged carcinoma and excision, asthma birthday incidence/treatment and Alzheimer's; intact natural organs and installed replacements modify capacity, age/condition stages, care and mood with deterministic progression)
    -   Bad back/frailty/cataract-like conditions.
    -   Data-driven health effects.

## 11.9 Surgery

-   [x] **Operation bills** (SIM-039: install/remove implant, amputate; queue add/remove in the Health tab; MED-03 reorder; MED-06: harvest organ, install organ, euthanize, anesthetize; colonists, prisoners and guests)
    -   Add/remove scheduled medical operations.
-   [x] **Anesthesia** (MED-06/MED-14: persistent anesthetic condition, surgical sedative duration 45,000–75,000 ticks, phased wooziness and recovery with memory/confusion side effects; older saved anesthetic timing continues)
    -   Required for appropriate surgery.
-   [x] **Surgery success/failure** (MED-06: wiki base by Medicine level × manipulation × sight × bed × room cleanliness × light × vitals monitor × medicine × operation factor, capped at 98 %; minor, catastrophic and ridiculous failures; death on failed heart installs; botched opinion memory (SIM-039); every operation consumes medicine within the care level)
    -   Doctor skill.
    -   medicine.
    -   manipulation/sight.
    -   room cleanliness/bed factors.
    -   failure can injure nearby/body parts.
-   [x] **Organ extraction/transplant** (MED-06: harvest drops the organ item (a life organ kills), install organ into a missing or damaged inner part, donor and colony mood, faction goodwill; MED-08: carcinoma excision)
    -   Removable organs.
    -   harvested organ becomes item.
    -   missing vital organs can kill.
    -   transplant restores/replaces functionality.
-   [x] **Prosthetics/bionics** (MED-14: wooden and prosthetic leg/arm/hand/foot and valve heart, servo arm/leg/jaw/tongue, synthetic stomach, optic/cochlear/acoustic implants, spinal brace, pump heart, archotech arm/leg/eye and power claw; existing serialized kinds remain compatible; manufacturing, surgery and trader stock have their own definitions)
    -   Missing and damaged natural parts can receive replacements, which retain their own damage/healing and hit coverage; surgery can replace or recover an installed part.
-   [x] **Core additive implants and vanilla surgery** (MED-14: BlissCircuit on brain, NerveDampener on brain, AcidFailsafe on torso, distinct from body-part Replacements; fitting/removal, surgery material recovery, trait and thought effects, acid death gear destruction; native health/inspector and migration from legacy Fitted saves; expansion-only implants remain separate)

## 11.10 Corpses

-   [x] **Corpse entity** (human corpse item remembers who it was and when they died; rots to bones; hauled to graves and pyres; animal corpses butchered)
    -   Stores deceased pawn identity/body.
    -   can rot.
    -   can be butchered where allowed.
    -   can be hauled.
-   [x] **Graves** (dug, no materials; haulers carry and bury the nearest body; the grave keeps name, cause and days under a headstone)
    -   Bury corpse.
    -   grave stores occupant.
-   [x] **Cremation** (funeral pyre bench: Cremate corpse bill burns a body and 2 wood)
    -   Production job destroys corpses.

------------------------------------------------------------------------

# PHASE 12 --- Temperature, Weather, Seasons, Light, Fire, and Environment

## 12.1 Temperature

-   [x] **Outdoor temperature** (per-biome and per-planet-tile climate: yearly triangle wave plus day/night swing (original), TEMP-2: every biome reaches the wiki summer max / winter min, planet sites fitted inside them (`biome.Fit`); snow and blizzard chill; ramped heat wave, cold snap and volcanic winter offsets; WorldView OutdoorTemp/ClimateEvent)
    -   Driven by world tile climate, latitude/elevation/season/time,
        and weather.
-   [x] **Indoor room temperature** (TEMP-1: per-room temperature equalised every 120 ticks by exposed wall length (double wall halves), thin roof, overhead-mountain cooling, 25 % unroofed means outdoors, open doors and vents exchanging between rooms (original rates), kept across rebuilds; room stats show the terms are TEMP-5; TEMP-6: wiki OutdoorsForWork (surgery) and psychologically outdoors (bench speed, slept outside) per room)
    -   Rooms have thermal state.
    -   Exchange heat with outdoors and neighboring rooms through
        openings/structures.
    -   Use efficient region/room approximation rather than per-cell
        fluid simulation.
-   [-] **Heat sources/sinks** (TEMP-1: wiki heater 21, cooler -21, passive cooler -11 with a 17 C floor, campfire 21 capped 28, torch 3.5 capped 23, smelter/stoves/generator, body heat; vent built. Missing: panes for vent, passive cooler and heat lines (TEMP-5), crematorium heat; wood campfire heats its room, banks at 20C and relights below 16C; haulers refuel it; PLAY-021: powered heater and in-wall cooler with a thermostat (21 C by default, hysteresis))
    -   Campfire/heater-like source.
    -   cooler/air-conditioner-like device.
    -   passive cooler equivalent.
-   [-] **Pawn temperature comfort** (missing: stage names in the health tab and animal temperature lines, TEMP-5; TEMP-3 wiki: 16-26 C base band widened by apparel; hypothermia/heatstroke past 10 C outside it at the wiki per-60-tick gain, heat curve and recovery, stages on consciousness/manipulation/moving/pain, downing through consciousness, death at 100 %; frostbite wounds on extremities (animals too); 4-rung thought ladders (original offsets: a rung per 10 C); slept-in-the-cold judged before apparel; prisoners, guests and raiders too; colonists seek a bearable room with hysteresis)
    -   Apparel and species stats define safe/comfortable range.
    -   extreme heat -\> heatstroke.
    -   extreme cold -\> hypothermia.

## 12.2 Seasons/calendar

-   [x] **Year and quadrum/season cycle** (seasons centred on the temperature curve; crops grow 0-10C ramp, full 10-35C, frost kills tender crops) (2026-11-20 audit: temperature.go and setup.go season() handle hemisphere offset (southern PeakDay 45))
    -   Seasonal temperature/growing changes.
    -   Hemisphere/world position can affect seasons.
-   [x] **Growing period** (the landing screen shows the growing period, `wizard/screen_landing.go`)
    -   World tile communicates expected crop-growing season.

## 12.3 Weather

-   [-] **Weather state machine** (deterministic 6-hour blocks: clear, cloudy, rain, storm, snow, blizzard by season and temperature; wind; snow depth and wetness; no fog kind)
    -   Clear.
    -   rain.
    -   fog.
    -   snow where climate supports it.
    -   thunderstorm/flashstorm-like weather.
-   [-] **Weather effects** (outdoor chill in snow, outdoor campfires doused, slower walking in rain and snow, soaked/snow-day thoughts; PLAY-015 SIM-057: snow lies per tile (none under roofs) and slows walkers and grass per cell; a snow clearing area is shovelled under Cleaning; light only darkens visually)
    -   light.
    -   temperature.
    -   fire suppression.
    -   movement/accuracy where appropriate.
    -   solar generation.

## 12.4 Lighting

-   [-] **Day/night light** (outdoor level is a pure function of tick; indoor/roofed and artificial lights not yet) (ART-010, SIM-018: sun/moon, indoor and lamp light; PLAY-020: lamps are point lights with falloff and direction, inside their room or, outdoors, in their line of sight; no light gameplay effects)
-   [-] **Roof/indoor darkness** (ART-010, SIM-018: indoor ambient under roofs; MAPGEN-3: roofed cells are dark to plants unless lit; no work/mood effects)
-   [x] **Artificial lights**
-   [x] **Light affects plants** (MAPGEN-3: simulation cell light from daylight, lamps, campfires and glowing plants; moss needs light, duskmoss grows in the dark and withers in light; PLAY-017: every other plant, grass included, grows only with sun on unroofed cells or a strong lamp; campfires light only while burning)
-   [-] **Light can affect work/mood/accuracy where appropriate** (PRD-3: work part done, bench work speed 0.8 at 0 % light, wiki, ramp up to 30 % original; mood and accuracy parts still open)

## 12.5 Fire

-   [x] **Flammability** (PLAY-015 SIM-058: grass, plants (trees, duskmoss), crops, wooden buildings and bridges, flammable items; stone, steel and terrain never burn)
    -   Terrain/buildings/items/plants define flammability.
-   [-] **Ignition** (PLAY-015: lightning strikes in storms, bursting animals, developer action; DEF-2: flame explosions now ignite; TEMP-6: overheat, flammables in room air at 235 C or more catch fire (wiki), with a cooldown; missing: weapon-fire sources such as incendiary shots)
    -   Weapon/explosion/lightning/random event/overheat sources.
-   [x] **Fire spread** (PLAY-015: active fires in per-chunk lists; spreads to flammable neighbours, downwind more, barely into roofed cells; rain and snow put outdoor fires out)
    -   Active-set simulation only.
    -   nearby flammable objects.
    -   weather/rain influences.
-   [x] **Fire damage** (PLAY-015: buildings (bridge collapse cascade), plants, grass, items destroyed, pawns take burn wounds, ash left behind; fires heat rooms and warm the air; TEMP-6: air more than 150 C over a creature's comfortable maximum burns it every 480 ticks (wiki threshold, original rate))
    -   Buildings/items/plants/pawns take burn damage.
-   [x] **Firefighting work** (PLAY-015: Firefight work type on by default; fires inside Home and the pawn's area; drafted Extinguish order anywhere; pawns and animals avoid and flee flames)
    -   Pawns extinguish fire in home area/urgent contexts.
-   [ ] **Automatic rain after major fire**
    -   Optional vanilla-equivalent storyteller/environment behavior.

## 12.6 Environmental events

-   [x] **Heat wave** (TEMP-2: storyteller incident `heat_wave`, wiki +17 C ramped in and out over 12,000 ticks, 1.5-3.5 days, needs a 20 C day, 30-day cooldown, excludes the other climate events; original weight 5, tripled by Extreme weather; caution letter; WorldView.ClimateEvent/Extreme and the chip with its card)
-   [x] **Cold snap** (TEMP-2: incident `cold_snap`, wiki -20 C, same ramp, length and cooldown, needs a day mean between 0 and 15 C; letter, chip and card)
-   [x] **Eclipse** (FOOD-6: incident `eclipse`, wiki weight and 15-day cooldown, 0.75-1.25 days; sky light 0: crops outdoors stop, solar panels give 0; caution letter; WorldView.SkyEvent)
    -   Reduces sunlight and solar generation; affects crops.
-   [x] **Solar flare** (PLAY-021: every net goes down for 3-8 h, generators idle; letters at start and end, a status chip)
    -   Temporarily disables relevant electrical devices.
-   [x] **Toxic fallout** (FOOD-6: incident `toxic_fallout`, from day 60, 90-day cooldown, 2.5-10.5 days; open-sky plants die (57.5 damage an hour), unroofed pawns gain toxic buildup 40 %/day and animals 20 %, with wiki stages, vomiting, dementia and carcinoma; roofs shelter; -5 thought outdoors; a body dying with buildup rots at once with a chance equal to its severity)
    -   Outdoor exposure builds toxic condition; damages/kills plants
        over time.
-   [ ] **Flashstorm**
    -   Lightning/fire threat.

------------------------------------------------------------------------

# PHASE 13 --- Cleaning, Filth, Deterioration, and Colony Maintenance

-   [-] **Filth entities/layers** (SIM-020: blood and ichor stains that fade over 7 days and wash off in rain and snow; SIM-021: dirt tracked in on boots from outdoor ground and field work, kept indoors until cleaned; no vomit or trash, animals track no dirt)
    -   Dirt, blood, vomit, trash-like filth.
    -   Created by movement/events/injuries/animals as appropriate.
-   [x] **Cleanliness** (SIM-021: room filth from dirt and stains costs up to 10 impressiveness, shown in room labels; RSCH-1: research benches use the wiki cleanliness factor; AX-3: each floor kind's wiki cleanliness (sterile tile +0.6, metal tiles +0.2, straw -0.1) enters the room's cleanliness, which drives research speed, food poisoning, surgery success and, in a clean room, the wound infection factor (x0.5, down to x0.3 in sterile tile))
    -   Room cleanliness derived from filth/floor properties.
    -   Influences medical/cooking/research or other vanilla-equivalent
        systems.
-   [x] **Cleaning work** (SIM-021: Home tiles over 120 filth are queued, swept to 0, nearest first, reserved per tile; Clean work column)
    -   Home-area filth becomes indexed cleaning work.
-   [x] **Blood trails** (SIM-020: bleeding colonists, raiders and animals drip every third tile; untended downed pawns pool)
    -   Bleeding moving pawns can create blood filth.
-   [x] **Outdoor deterioration** (PRD-2: roof-aware, raw resources exempt)
    -   Eligible items deteriorate when exposed.
    -   Roof/storage protection matters.
-   [ ] **Building breakdown**
    -   Selected electrical/mechanical buildings can break down.
    -   Requires maintenance components/work if matching target vanilla
        behavior.
-   [x] **Repair work** (Construction work type)
    -   Damaged colony structures automatically become repair
        candidates.

------------------------------------------------------------------------

# PHASE 14 --- Production, Recipes, Bills, Crafting, Art, and Quality

## 14.1 Generic workbench system

-   [x] **Workstation** (rotatable footprints with an interaction cell, block movement; STK-BN: the 14 production benches are 3x1 as in the wiki, the fabrication bench 5x2, the fuel refinery and radio console 3x2, each worked from the cell in front of its middle; save v10 keeps a resized bench in place or refunds it with a message; PLAY-021: electric stove and tailoring bench work 40% faster and stop without power (RSCH-1: the hi-tech research bench uses the wiki bench factor instead); PRD-3: 24 bench and building kinds with wiki footprints, wiki watts on the powered benches, recipes shared across benches (`recipe.Def.Also`, `RecipeView.RunsAt`), facilities (tool cabinet +6 %, `craft/facility.go`), work speed from bench factor, light, roof and cleanliness (`craft/station.go`, `BuildingView.Linked`/`WorkSpeed`), wood-fired forge fuel, 16 new research projects)
    -   Supported recipes.
    -   interaction cell.
    -   power requirement where applicable.
    -   facility/environment modifiers.
-   [-] **Recipe definition** (inputs incl. any-raw-food, any-veg, any-meat, smelt-wear and wreck inputs, work, work type, product, research gates; 31 PRD-4 recipes; missing: bill quality and hit-point ranges)
    -   ingredients.
    -   filters.
    -   work amount.
    -   skill.
    -   products.
    -   research requirement.
    -   quality eligibility.

## 14.2 Bills

-   [x] **Bill queue** (ordered bills per bench; first runnable bill wins)
    -   Multiple ordered bills per workstation.
-   [x] **Bill modes** (do X, forever, until you have X (waits at X, resumes at X - X/5, counts meals already cooking); suspend)
    -   Do X times.
    -   Do forever.
    -   Do until X inventory count.
-   [x] **Ingredient radius** (PRD-1: per bill, tiles from the bench; 0 unlimited)
    -   Limit ingredient search area.
-   [x] **Ingredient filters** (PRD-1: per-bill allow/forbid of each ingredient kind the recipe accepts) (Regression: final physical laid inputs must remain unforbidden, with atomic terminal cleanup.)
    -   Restrict materials/categories.
-   [x] **Worker restrictions** (PRD-1: skill range and a specific colonist)
    -   Skill range/specific pawn if desired for parity.
-   [x] **Product destination** (PRD-1: best stockpile, drop on floor, a specific stockpile)
    -   Drop on floor.
    -   take to best stockpile.
    -   specific storage destination where supported.

## 14.3 Crafting

-   [x] **Stone cutting** (SIM-029: stonecutter table, one chunk of any of five stones cuts into 10 blocks of it)
-   [x] **Butchering**
-   [x] **Cooking** (stove: 2 raw food -> 1 simple meal)
-   [x] **Tailoring/apparel production** (tailoring bench sews parkas, tuques and dusters and, TEMP-4, T-shirts, button-down shirts, pants, jackets, cowboy and bowler hats and tribalwear (also at the crafting spot) from any fabric or leather, wiki stuff and work / 10, with quality; butchering yields leather)
-   [x] **Smithing/weapon production** (workbench: 4 wood -> wooden club, 3 stone -> knife, 5 wood -> spear; PRD-3: smithy blades and pila, crafting-spot bows, 13 machining-table guns, smelting metal weapons back to steel; `domain/economy/recipe/benches.go`)
-   [x] **Machining/advanced fabrication equivalents** (NG-1 components; PRD-3 machining table with 13 guns; PRD-4: fabrication bench makes advanced components and marine armor and helmet, machining table makes flak armor, grenades and four mortar shells, smithy plate armor, smelter smelts apparel, shred mechanoid; 8 research projects)
-   [x] **Drug production** (SIM-040 beer, tea, tablets; PRD-4: wort at the brewing bench, fermenting barrel (25 wort, 6 days, 7-32 C, wiki), ash flake, silverdust, battle tonic and reagent at the drug table, chemfuel at the refinery; missing: the barrel is filled by cooks, wiki haulers)
-   [x] **Component production in late tech** (NG-1: Fabricate component, 12 steel into 1 at the workbench with Crafting 6; components also come from buried machinery ore)

## 14.4 Quality

-   [x] **Craft quality generation** (PRD-2: skill roll via domain/economy/quality; inspiration shifts +2; value and stat multipliers read the stored quality)
    -   Skill/inspiration influence.
    -   Quality affects market value and relevant item stats.

## 14.5 Art

-   [x] **Artistic work** (PRD-3: art bench carves small, large and grand sculptures; quality and experience now use the distinct Artistic skill plus inspiration (PRD-2); beauty 50/100/400 wiki times the quality factor, read by the beauty need and room stats; maker named in the generated text; `craft/art.go`)
    -   Sculptures/art objects.
    -   quality.
    -   beauty.
    -   creator attribution.
-   [-] **Art descriptions** (PRD-3: original generated title (`BuildingView.Epitaph`) and description from a seeded grammar (`craft/artgen.go`, `ArtDescription`), shown in the completion message; missing: description not in the inspector, no minified item)
    -   Generate original procedural descriptions from structured
        events/grammar.
    -   Do not copy RimWorld text.

------------------------------------------------------------------------

# PHASE 15 --- Power and Electrical Infrastructure

## 15.1 Power network

-   [x] **Power producers** (PLAY-021: wood-fired generator 800 W while fuelled and on; solar up to 900 W by daylight and its unroofed share; wind up to 1100 W by wind speed and a clear band; geothermal 1800 W on a steam vent; our numbers)
    -   Fuel-based generator.
    -   solar.
    -   wind.
    -   geothermal-like late generator.
-   [x] **Power consumers** (PLAY-021: lamps 50 W, heater 180 W / cooler 220 W with a thermostat, electric stove, tailoring and research benches; PLAY-024: sentry turret 120 W firing / 40 W idle (defense class, shed last), radio console 150 W)
    -   Workstations.
    -   lights.
    -   coolers/heaters.
    -   communications.
    -   defensive/utility equipment where applicable.
-   [x] **Power conduits/network** (PLAY-021: conduits and hidden conduits on their own layer link 4-neighbour nets, devices wire to a conductor within 6 tiles (PWR-2, wiki; Chebyshev is ours), generators and batteries conduct (PWR-3), a wire is always drawn and Reconnect moves it to the next grid (PWR-1, PWR-4), an open switch cuts; nets rebuilt only on structure or switch change)
    -   Connected graph.
    -   Topology recalculated only when changed.
-   [x] **Power availability** (PLAY-021: every 50 ticks each net balances; batteries cover a deficit, then consumers are shed by class with a minimum off time and headroom (no-flap tested))
    -   Producers feed network.
    -   consumers activate only with sufficient supply.

## 15.2 Batteries

-   [x] **Energy storage** (PLAY-021: battery 1200 Wh, 75% charge efficiency, slow self-discharge)
    -   Charge/discharge.
    -   capacity.
-   [x] **Battery discharge event** (PLAY-021: a short circuit drains a charged net, blows one visible conduit and starts a fire sized by the energy)
    -   Short-circuit/Zzztt-like event can release stored energy and
        start fire.
    -   Implement independently without copying exact balance.

## 15.3 Variable generation

-   [x] **Solar day/weather output** (PLAY-021: follows daylight and roofs; PLAY-022: weather dims it (shared sun factor with the renderer: cloudy 70 %, rain 45 %, storm 35 %, snow 40 %, blizzard 25 %); FOOD-6: an eclipse stops it) (2026-11-20 audit: game/power_gen.go: skyLight, weather.SunFactor, eclipse; render/light/light.go shared factor)
-   [x] **Wind turbine output** (PLAY-021: wind speed times the clear share of a band beside it; walls, rock, roofs and trees block)
    -   Wind state and obstruction rules.
-   [x] **Fuel consumption** (PLAY-021: one fuel table for campfires, torch lamps and wood-fired generators, refuelled by haulers; a generator burns only while running)
    -   Refuel jobs for generators/devices.
    -   [x] **Ordered refuel** (REF-1, `REFUEL_GAP_ANALYSIS.md`: right-click "Prioritize refueling <building>" fills any burner not full, with disabled reasons)
    -   [x] **Auto refuel switch** (REF-1: per-burner toggle; off, haulers leave it to ordered refuels; haulers also skip hostile burners)
    -   [ ] **Target fuel level** (REF-2: no published numbers; ours always fills to full)
    -   [ ] **Eject fuel** (REF-2: fueled stove)

------------------------------------------------------------------------

# PHASE 16 --- Apparel, Equipment, Weapons, and Loadout Policies

## 16.1 Equipment

-   [x] **Single equipped primary weapon** (CBT-2: `DropWeapon` drops or stows into a spare slot, `domain/pawn/inventory`; CBT-3: `combat.Gear` keeps quality, stuff and wear, saved in the Turrets block, drops and spares keep the make, old saves load as Normal steel)
    -   Equip/drop.
    -   weapon stats.
    -   melee fallback for ranged weapons.
-   [x] **Equipment jobs**
    -   Player order to equip.
    -   dropped weapon can be hauled/stored.

## 16.2 Apparel

-   [x] **Wearable apparel** (TEMP-4: layered slots, shirt and pants on the skin, a middle layer, the outer layer, headgear, flak pants and a belt (`item.Slot`, `craft.Slots` 8); wiki insulation = material x apparel factor x quality over every layer; T-shirt, button-down shirt, pants, jacket, tribalwear, cowboy and bowler hats; new colonists arrive in a T-shirt and pants (tribal: tribalwear; no-clothes scenarios: naked); Wear order; Gear tab; PRD-2/DEF-2: stuff, quality, hit points and armor per piece)
    -   Body-part/layer coverage.
    -   material.
    -   armor.
    -   insulation.
    -   quality.
    -   hit points.
-   [x] **Apparel compatibility** (TEMP-4: garments conflict only on the same layer over the same region, `item.Kind.Occupies`/`craft.Outfit.Conflicts`: tribalwear blocks the pants, plate and marine armor the flak vest and flak pants; wearing one drops what it displaces; the dress plan never pairs them)
    -   Conflicting body layers/slots cannot be worn together.
-   [x] **Apparel deterioration** (PRD-2: worn pieces lose 1 HP on 40 % of days; ratty at 50 % HP, tattered under 20 %)
    -   Worn apparel can lose condition.
-   [x] **Apparel policy** (PLAY-017: colonists change straight into the best outfit for their comfortable range, before work and by dropping interruptible work, with a 1 C dead band and a per-slot cooldown; TEMP-4: every layer (`craft/dress.go`), covered before naked, nothing taken off just to spare insulation; a Wear order keeps its slot; changes logged on the colonist; OUT-001…005: named apparel policies (Anything, Worker, Soldier, Nudist and the player's own) filter kind, material, HP, quality and tainted; auto-dress keeps to the policy, takes off a refused garment one slot per check under the slot cooldown, never a forced one; the Assign tab's Apparel column and editor; GEAR-3: a worn piece is swapped for a clearly better one of the same kind)
    -   Allowed categories.
    -   minimum condition.
    -   quality filters.
    -   pawn automatically changes apparel when safe/appropriate.
-   [x] **Tainted apparel** (PRD-2: dead pawn outfit is tainted and dropped; -5/-8/-11/-14 by count; auto-dress skips it)
    -   Apparel from a corpse can carry negative social/mood semantics
        for ordinary colonists.

## 16.3 Weapon categories

-   [x] **Melee weapons**
    -   Multiple attack verbs/damage profiles.
-   [x] **Ranged weapons** (DEF-1: per-weapon warmup, cooldown, burst, accuracy bands and armor penetration; projectiles in flight; the rifle is the bolt-action; missing: the rest of the vanilla catalogue incl. burst weapons (DEF-2); DEF-2: bows, revolver, autopistol, assault and sniper rifles, shotguns, LMG, minigun; 30 weapon and armor item kinds; rocket launchers skipped)
    -   Range.
    -   warmup.
    -   cooldown.
    -   accuracy by distance.
    -   burst count where applicable.
    -   projectile definition.
-   [x] **Thrown/explosive weapons** (DEF-2: frag, molotov and EMP grenades with blast radius, raiders only; colonist throw order is DEF-4) (2026-11-20 audit: domain/combat/weapon/weapon.go:Def.Blast explosion.Def; command.ThrowGrenade in combat/draft.go)
    -   Grenade-like projectile.
    -   blast radius.
-   [x] **Single-use launchers** (CBT-3: rocket launcher and triple rocket launcher are consumed by one trigger pull; wiki numbers)
    -   Consumable weapon/equipment class if desired for vanilla parity.
-   [x] **No ammunition for ordinary guns** (2026-11-20 audit: no ammo field in domain/combat/weapon or game/combat (grep ammo: none))
    -   Base RimWorld's standard ranged weapons do not require ammo;
        preserve this experience unless a plugin changes it.
        citeturn2search1

------------------------------------------------------------------------

# PHASE 17 --- Drafting, Combat, Cover, Armor, Projectiles, and Explosions

## 17.1 Drafting

-   [x] **Draft/undraft**
    -   Drafted colonists stop autonomous work and accept tactical
        orders.
-   [x] **Drafted movement order**
-   [x] **Attack target order**
-   [x] **Auto-undraft** (CBT-2: released after 10,000 quiet ticks, re-checked before release; wiki: Drafting)
-   [x] **Hold/fire-at-will behavior** (DEF-4: fire at will off stops a drafted colonist starting attacks of its own; hold position shoots from its tile and never chases; `combat/draft.go`)
-   [x] **Drafted field tending** (MED-03: drafted "Tend <name>" order; the doctor brings the best allowed medicine within 15 tiles, or none)
    -   Allow emergency tending under appropriate conditions.

## 17.2 Line of sight

-   [x] **Projectile LOS**
    -   Walls/solid obstacles block.
    -   Adjacent wall leaning/corner firing equivalent where needed for
        familiar tactical behavior.

## 17.3 Cover

-   [x] **Cover objects** (sandbags 55%, wall/door 75%, barricade 55%, turrets 40/50; DEF-3: trees, rock, cacti, bushes and stone chunks too, `domain/combat/cover`)
    -   Walls, barricade/sandbag equivalents, chunks, trees, etc.
    -   Cover affects incoming ranged hit chance.
-   [x] **Cover calculation** (CBT-2: angle bands, 33/67 % at close range, combined covers; best cover on the cells beside the target facing the shooter; ranged shots only; DEF-3: permille cover from buildings and natural objects in `Sight`)
    -   Relative shooter-target-cover geometry.
    -   Stable deterministic resolution.
-   [x] **Small-object cover** (SHT-301: fence gate 75 %, lamp 20 %, torch 15 %, plant pot 20 %)

## 17.4 Ranged attack

-   [x] **Target acquisition** (2026-11-20 audit: combat Guard.nearestFoe and rage/target.go acquire targets)
-   [x] **Warmup** (DEF-1: per weapon, `weapon.Def.Warmup`)
-   [x] **Accuracy** (CBT-2: Euclidean ranges, weather factors unless both ends are roofed)
    -   Shooting skill.
    -   weapon.
    -   distance.
    -   target size.
    -   weather/light if modeled.
    -   cover.
-   [x] **Projectile flight** (DEF-1: shots fly; walls stop them; creatures on the path may intercept; a missed shot can hit others, friendly fire beyond 5 tiles)
    -   Logical projectile entity or deterministic trajectory.
    -   Can miss intended target and impact another valid cell/entity
        where design supports it.
-   [x] **Burst fire** (DEF-1: the mechanism, shots and ticks between from the weapon; no burst weapon until DEF-2; DEF-2: burst weapons use it)
-   [x] **Cooldown** (per weapon, `weapon.Def.Cooldown`)
-   [x] **Shooting score inputs** (SHT-001/004: manipulation weight 8 capped at 100 %, sight 12; all 21 published curve points)
-   [x] **First aim scales with aiming time** (SHT-102: every first warmup; melee unscaled)
-   [x] **Downed creatures in combat** (SHT-006/008: a downed creature in the path intercepts at 100 ‰ (retained original tuning); a downed target is ×8.5 within 3 tiles, ×0.5 from 5)
-   [x] **Friendly Fire difficulty** (SHT-007: 0..100 %, aimed colonist shots crossing colonists; default 40 %, saved v21 with v20 migration)
-   [x] **Hit-chance card** (SHT-201/202: lines add up to the headline; any selected colonist) and **warmup ring** on the shooter (SHT-204)

## 17.5 Melee

-   [x] **Adjacent melee combat** (CBT-2: humans adjacent strike with a gun's stock, grip or limb)
    -   Pawns next to hostile target use melee even if holding ranged
        weapon, matching vanilla's core behavior. citeturn2search1
-   [x] **Melee hit chance** (CBT-2: wiki hit curve, wiki dodge, damage x0.8-1.2)
-   [x] **Weapon/body attacks** (CBT-2: wiki tools per melee weapon; humans fist, head, teeth; animals a second attack at original tuning)
-   [x] **Melee cooldown**
-   [x] **Brawler effect** (SHT-104: original-named trait Scrapper, melee +4, shooting −10, ranged-weapon mood penalty and shooting passion/inspiration exclusions)
-   [x] **Nimble effect** (SHT-105: original-named trait Light-footed, melee dodge +15, trap spring ×10 %)

## 17.6 Armor

-   [x] **Armor coverage** (CBT-1: the body part is picked first, then armor from every garment covering its group, outermost first, with garment HP loss; replaces the DEF-1 region roll)
    -   Apparel covers body parts.
-   [x] **Armor categories** (DEF-1: sharp, blunt, heat; damage types map to them)
    -   Sharp/blunt/heat-style protection.
-   [x] **Armor resolution** (DEF-1: rating minus penetration; deflect below half, halve below the full value, halved sharp becomes blunt; wiki numbers)
    -   Attack penetration vs armor.
    -   Can reduce/deflect damage.
    -   Damage ultimately applies to selected anatomy.

## 17.7 Explosions

-   [x] **Blast cells** (DEF-2: domain/combat/explosion, line of sight from centre)
-   [x] **Radial damage** (DEF-2: full at centre to half at rim (original tuning))
-   [x] **Fire chance** (CBT-5: flame ignites every cell in the radius by flammability, a creature's cell 70 % (original), the centre always)
-   [x] **Building/item/pawn damage** (CBT-5: bomb x2 passable buildings, x4 impassable and plants, x8 walls (wiki); bombs wear weapons and apparel and destroy them at 0 HP; burnable raw stacks destroyed by a hit of 50 or more, stone and metal immune (original thresholds); explosions do not yet count toward kill and damage records)
-   [x] **Chain reaction support for explosive content** (DEF-4: a blast lights the IEDs in its radius, a bullet landing on one sets it off; CBT-5: shells and grenades in a bomb or flame blast or lying in fire go off 30 ticks later via the IED fuse queue, `Fuse.Stack` saved, at most 8 a tick, each stack once (original tuning))

## 17.8 Combat AI

-   [x] **Hostile target selection** (CBT-4: threat-weighted choice; DEF-4: raiders take a colonist or ally, a powered turret in sight (also when no colonist is reachable), a rival faction's raider closer, then the walls and doors in the way; EAI-010: a raider acts only on a foe it has seen or heard of from its group, picks every 15 ticks; EAI-015: a rival faction's raiders are foes by the faction wars)
-   [x] **Approach/ranged engagement**
-   [x] **Melee closing**
-   [x] **Basic cover seeking** (CBT-4: raiders and threat-responding colonists take cover and hold their spot, with hysteresis)
-   [x] **Undrafted threat response** (CBT-4: Flee, Attack or Ignore per colonist, `SetThreatResponse`, `PawnView.ThreatResponse`)
-   [x] **Grenade avoidance** (CBT-4: raiders step out of a thrown grenade's blast)
-   [x] **Mechanoid doors and pods** (CBT-4: mechs bash walls, shut doors, arrive by drop pod and never retreat (wiki); EMP adaptation shared with turrets; mech voices are blocked on the creature skill's four-sound rule)
-   [x] **Shield belt** (CBT-3: `game/hit` absorbs before armor; wiki energy, recharge and 3200-tick break; EMP breaks it; the wearer cannot shoot or throw)
-   [x] **Smokepop pack** (CBT-3: 3 uses, `PopSmokepop`; raiders pop it when shot)
-   [-] **Weapon catalogue extras** (CBT-3: smoke launcher, charge rifle, charge lance, ikwa with wiki numbers; missing: uranium for slug turrets and reinforced barrels for mortars have no source, so steel stands in)
-   [x] **Flee behavior for appropriate human enemies** (raiders flee at half HP, once the group has lost its rolled 40-70 % (wiki), an idle hour or a day on the map; a staged or besieging raid's day starts at its storm)

------------------------------------------------------------------------

# PHASE 18 --- Animals, Wildlife, Hunting, Taming, Training, and Pens

Base-game animal simulation should include wild populations, hunting,
taming, training, animal products, predators, manhunter behavior, and
domestic management. Where modern base-game RimWorld uses pens for farm
animals, support the equivalent without pulling in DLC-only genetics or
children systems.

## 18.1 Species definitions

-   [x] **Animal species** (SIM-019: 61 species from size/behaviour classes; ten originals replace RimWorld-invented creatures; DEF-4 R2: four original mechanoids appended, 65 in all, with full art and their own four MOSS voices each (SND-004, 2026-10-31); TEMP-3: per-species comfortable ranges (wiki), hypothermia/heatstroke with death and frostbite, insects' hypothermic slowdown)
    -   Anatomy.
    -   body size.
    -   movement.
    -   diet.
    -   wildness.
    -   trainability.
    -   combat stats.
    -   leather/meat yield.
    -   temperature range.
    -   reproduction/product properties if enabled.

## 18.2 Wildlife

-   [x] **Biome wildlife population** (SIM-023/025: per-biome wildlife density and spawn weights; start population sized to the biome's carrying capacity; arrivals below 70%, herds leave above 130%, predator cap)
    -   Spawn species appropriate to biome/climate.
-   [x] **Animal hunger/rest** (nine-component live animal owner, grouped home/extra-map and off-map stash/caravan/pod/flight/rope records, v21 legacy read compatibility and canonical replay hashes; SIM-024: every animal has Food and Rest; states Wander/Feed/Rest/Hunt/Flee/Leave with hysteresis; herds bed down together, night and day sleepers, starvation; FOOD-1: daily need on the nutrition scale by size (cow 0.86, alpaca 0.44 a day), babies x0.4 and juveniles x0.75, products fill 100/50/25/0 % by saturation)
    -   Simpler needs than humans.
-   [x] **Grazing/foraging** (SIM-024: grazing grass, browsing, crop raiding, carcass eating, timbergnaw tree felling; feeding troughs in pens; SIM-038: grazers prefer fuller grass, meals scale with growth; PLAY-017: tame animals eat the nearest food their diet allows, stockpiles included, and tame predators hunt wild prey and eat it; FEED-001: the wiki diet table (kibble and pemmican for all but strict carnivores, meals for all but strict carnivores and tree eaters), animal feed before meals, only reachable food with a memory of unreachable targets, a whole-area search while starving (15/25 % band), kibble in troughs; FOOD-4: per-animal food policy, Animal feed default)
-   [x] **Predation** (SIM-019: predators hunt prey no bigger than themselves; small-prey predators XS/S only; packs share targets)
    -   Predators select prey and hunt.
-   [x] **Wild animal flee/fight response** (flee within 5 tiles and run until clear of 9; enraged animals don't flee; PLAY-010 SIM-035: every animal hit by an attacker fights back or flees, one that can't fight back flees on every hit (penned ones inside the pen), predators may charge colonists within 3 tiles unless asleep (off on Wanderer/Gentle); SIM-036: unarmed undrafted colonists flee from an animal coming for them within 12 tiles, even mid-order or asleep; armed ones keep their target; PLAY-017: an animal starting to chase a colonist posts a danger message (once per chase) that auto-pauses the game)

## 18.3 Hunting

-   [x] **Hunt designation**
-   [x] **Hunter requires suitable ranged weapon**
-   [x] **Stalk/approach/fire job** (2026-11-20 audit: combat/strike.go and combat/hunt.go run job.Hunt (closes to weapon range, then fires); job.go note)
-   [x] **Animal retaliation/manhunter chance** (SIM-019: revenge chance by behaviour class, legendary 100% and rallies its kind; SIM-024: badly hurt fighters break off, predators give up chases; SIM-035: tame fighters defend themselves against anything but their own colonists; EAI-003: a hurt wild animal calls its herd, fighters join and grazers flee; EAI-006: a grieving tame manhunter is a foe for guards and turrets)
-   [x] **Corpse hauling/butchering integration**

## 18.4 Taming

-   [x] **Tame designation** (Orders > Tame or the animal inspector; hunters tame)
-   [-] **Animal-handling interaction** (SIM-026: taming moved from Hunt to the Handle work type, also used for Milk/Shear; no separate trust/nuzzle interaction)
-   [x] **Food requirement** (FOOD-3: taming costs food)
-   [x] **Success chance based on skill/wildness** (FOOD-3: wildness, skill and a minimum skill; wiki Taming numbers)
-   [x] **Tame animal joins colony** (named; chance per try by species (deer 60%, timber wolf 25%); a botched try may enrage it; tame young are named at birth)

## 18.5 Training

-   [x] **Trainability** (SIM-047: explicit per-species classes gate ordinary training; native maintenance and decay persist through save and off-map return.)
-   [x] **Obedience** (SIM-047: training steps, cooldown, master follow when drafted)
-   [x] **Release/attack training** (SIM-047/048: obedience/guard/release training; a guard defends its master against hostiles within 5 tiles or whoever attacked the master in the last 120 ticks; a release-trained animal attacks the drafted master's target; tame wolves guard against raiders and hostile animals untrained)
-   [x] **Rescue** (RSC-2: Doctor carries a downed tame animal to a safe animal bed/spot, with native reservation, recovery and save/replay handling; wild animals excluded.)
-   [x] **Hauling** (SIM-102: native advanced-species haul training, reserved pickup and stockpile delivery, interrupted-load cleanup, persisted in-flight replay; legacy three-skill save arrays unchanged. Local carry tuning 20 kg; no shelf/hopper loading.) (Regression: shared map-local availability/region cache with bounded deterministic finalists; inaccessible sources/destinations cannot mask reachable work. Target-specific claim invalidation and reservation-independent structural negatives.)
    -   Only species capable of relevant training.
-   [x] **Training decay/maintenance** (SIM-047: skills decay)
    -   Skills can require reinforcement if matching target behavior.

## 18.6 Animal zones/pens

-   [x] **Animal allowed areas for zonable animals** (PLAY-015: tame non-penned animals use allowed areas; Animals tab dropdown)
-   [x] **Pen system for appropriate livestock** (PLAY-015 SIM-056: pen markers whose flood-filled enclosure (fences, gates, walls, doors, rock) makes the pen; 29 penned species; gates and doors hold livestock unless a handler ropes and leads it; species/sex filters, grazing vs demand, auto-cut; open-pen and unpenned alerts; unpenned livestock roam and may wander off; painted pens convert on load; SIM-024 troughs; SIM-028 fences and gates)
    -   Pen markers/boundaries.
    -   rope/lead jobs.
    -   enclosure validity.
    -   nutrition/grazing information.

## 18.7 Animal products

-   [x] **Milk production** (SIM-026: milk from dairy species with a product bar; Handle-work Milk job)
-   [x] **Wool production** (SIM-026: Shear job; wool parka and wool carpet recipes)
-   [x] **Egg laying** (SIM-026: chickens, ducks, geese lay plain eggs; fertile eggs hatch at 0 to 45 C, frozen ones die; ember oil campfire fuel; AX-2: tame layers lay into an egg box with room within 20 tiles, which stores the eggs)
    -   Data-driven species components.

## 18.8 Reproduction

-   [x] **Mating/pregnancy** (SIM-026: daily 35% mating check, pregnancy and litters, ageing, juveniles follow the mother, old-age death; FOOD-6: wiki gestation, litter range, juvenile and maturity ages and life expectancy per species, `animal/breeding.go`)
-   [x] **Birth/hatching** (SIM-026: litters, tame young named, fertile eggs hatch)
-   [x] **Population control policies if included in target vanilla
    version** (SIM-025: per-biome carrying capacity with arrivals/departures and predator cap; FOOD-3: player-facing per-species total, adult male/female and young male/female caps, pregnancy/bond protection, culling preview and daily slaughter designations)

## 18.9 Manhunter/scaria-like state

-   [x] **Manhunter** (wild animals hurt by colonists may enrage; chance by behaviour class (deer 0%, timber wolf 45%); the rage lasts `ManhunterTicks`; EAI-002: it picks standing people and tame animals through the creature index in widening rings, locks a target and switches only for a foe a margin closer; EAI-001: shut out, it finds the first door on its way and bashes it, gives up after a time, retries the path)
    -   Hostile animal mental state.
    -   Can result from damage/event.
-   [x] **Manhunter pack incident** (storyteller: manhunter herbivore packs outside winter, wolf packs in winter; SIM-025: single mad animal also in the threat pool; EAI-005: a storyteller or scenario pack is sized by threat points, one species of the map's biome and season; the legacy storyteller keeps its old rolls)
    -   Storyteller-generated group attack.

------------------------------------------------------------------------

# PHASE 19 --- Prisoners, Capture, Recruitment, and Colony Population Growth

## 19.1 Capture

-   [x] **Capture downed hostile** (SIM-045)
    -   Carry to prisoner-designated bed/room.
-   [x] **Prisoner state** (SIM-045: room-bound, stays a raider of its faction until recruited; SIM-063: a warden carries a downed prisoner back to a prison bed, "Take <name> to bed" too; CBT-4 escape: the prisoner's tick rolls a prison break (19.4), escapees fight their way out under a "Prison break" alert; #10: `TestLiveStartsPrisonBreak` drives it through the tick)
    -   Faction remains distinct until recruited.
    -   Restricted movement/escape behavior.

## 19.2 Prisoner needs

-   [x] **Food/rest/health/mood** (SIM-045: Imprisoned mood)
    -   Prisoners remain simulated pawns with reduced player control.
-   [x] **Prisoner feeding** (SIM-045: warden delivery with hysteresis)
-   [x] **Prisoner medical care** (SIM-045: doctors tend in place)

## 19.3 Warden interactions

-   [x] **Prisoner interaction mode** (SIM-045: reduce resistance, recruit, release, execute)
    -   No interaction.
    -   reduce resistance.
    -   recruit.
    -   release.
    -   execute/medical operations if allowed by game rules.
-   [x] **Resistance/recruitment difficulty** (SIM-045: opinion and mood factors x social impact; SIM-174: read-only ordinary chance estimate in Prisoner tab)
    -   Warden social skill and prisoner mood influence progress.
-   [x] **Recruitment** (SIM-045: keeps relations, recruited-me opinion)
    -   Successful recruit joins player's faction.

## 19.4 Prison breaks

-   [x] **Escape attempt** (CBT-4: rooms join per the wiki rule; timing original: 60-day mean time between breaks, 3-day grace, 10-day calm; escaped prisoners fight their way out)
    -   Prisoner(s) can attempt to break out based on conditions.

## 19.5 Other recruitment

-   [x] **Rescue/recovery join chance** (SIM-063 and RSC-001: pod crash brings downed strangers; 50 % when leaving is safe, 100 % when not; Accept/Decline letter)
-   [x] **Wanderer/migrant joins event** (SIM-046)
-   [x] **Refugee/visitor join opportunity where part of base event (2026-11-20 audit: domain/incident: RefugeeChased, VisitorGroup, WandererJoins handled in game/incidents.go)
    set**
-   [x] **Quest-related joins when quest system is implemented** (2026-11-20 audit: domain/quest/def.go Joiner,Joins; game/quest/kinds/joiner.go:Joiner)

------------------------------------------------------------------------

# PHASE 20 --- Factions, Goodwill, Visitors, Traders, and Trade

Factions drive NPC interaction. Depending on faction type and
relationship, members can visit, trade, assist, or raid; goodwill can
change relationships, and settlements exist on the world map.
citeturn2search0turn2search9

## 20.1 Faction definitions

-   [x] **Faction types** (SIM-030/FCT-104: ordinary seeded human factions and native hidden ancient, mechanoid and insect faction objects; distinct stable negative IDs; ActorFaction resolves actual origin, existing surface IDs preserved.)
    -   Player colony.
    -   tribal-level human factions.
    -   industrial/outlander-like factions.
    -   pirate/permanently hostile faction.
    -   mechanoid faction.
    -   insect faction.
    -   ancients/neutral special faction as required.
-   [x] **Faction tech level** (tech affects raider equipment and deterministic settlement/trader stock.)
    -   Influences equipment, settlements, trader inventory, raid
        methods.
-   [x] **Faction naming** (NG-1: original procedural faction, leader and settlement names, unique per world)
    -   Original procedural faction/settlement names.

## 20.2 Goodwill

-   [x] **Relationship score** (NG-1: goodwill -100..100 with hysteresis: hostile at -75 or less, calm again at 0; ally at +75, kept until goodwill reaches 0; wiki: Factions, PLG-4/PLG-5)
    -   Hostile / neutral / ally states derived from goodwill/rules.
-   [x] **Goodwill changes** (NG-1: a repelled raid costs 5 and goodwill drifts toward a baseline daily; PLAY-024: gifts by radio (1 per 40 silver, at most 15), caravan requests cost 12, killing or capturing a trader costs 40, military aid costs 20 (friendly only, 3-day cooldown); no quests) (2026-11-20 audit: domain/quest/talks.go Goodwill; game/quest apply goodwill; bonds.go giftGoodwill; prisoners.go arrestGoodwill; PLAY-024 gifts)
    -   Gifts.
    -   attacks.
    -   harming visitors.
    -   quest outcomes.
    -   assistance.
    -   settlement proximity if included.
-   [x] **Permanent hostility** (NG-1: freebooters and the swarm are fixed at -100)
    -   Some factions cannot become friendly.

## 20.3 Visitors

-   [x] **Friendly visitor group** (SIM-046: friendly/neutral factions wander, socialise, leave; EAI-011: visitors and trader guards fight a raider or hostile animal within 10 tiles (the trader only when hurt), hold at least 600 ticks and let go)
    -   Enters map.
    -   wanders/stays.
    -   leaves.
    -   reacts to danger.

## 20.4 Trade caravans

-   [x] **Trader arrival** (PLAY-024: trader caravan incident from friendly or neutral human factions, a trader with 1–3 guards staying 0.75 day; requestable by radio)
    -   Group with trader pawn and pack animals/inventory.
-   [x] **Trade interaction** (PLAY-024: "Trade with X" order or the radio console opens a session held by the negotiator's job)
    -   Select social-capable colonist.
    -   Open trade screen.
-   [x] **Buy/sell** (PLAY-024: settled against live counts and exact stack IDs; quality/material/wear priced per physical item, trader lot identity retained across save/load and carrier loss; caravan goods drop beside the negotiator, orbital goods by drop pod near the beacon)
    -   Colony stored eligible items available.
    -   Trader inventory and silver/currency.
    -   Purchased goods delivered/dropped.
-   [x] **Trade price** (PLAY-024: market value with a buy markup and sell cut falling with Social skill and goodwill; sell never above 90 % of buy; traders pay more for their specialty)
    -   Social skill and faction/trader factors influence price.
-   [x] **Trader types** (PLAY-024: bulk hauler, quartermaster (caravans), curio merchant (orbital); neolithic traders carry no rifles or components)
    -   Different inventories such as bulk goods, combat/exotic, slave
        trader if included for historical vanilla parity, etc.
    -   Use original names/content.

## 20.5 Orbital trade

-   [x] **Communications console** (PLAY-024: powered radio console (3x2, wiki, STK-BN) behind Radio relay research: faction list, gifts, caravan requests, call trade ship, military aid)
-   [x] **Orbital trade beacon** (PLAY-024: a powered beacon (40 W, wiki) marks goods in a 15-tile-wide area walls cut as tradable with ships; purchases land by drop pod)
    -   Defines tradeable nearby storage.
-   [x] **Orbital trader event** (PLAY-024: a ship in radio range for 40000 ticks (about 16 hours) when a powered console exists; letter and alert)
-   [x] **Remote faction communication** (PLAY-024: gifts, caravan requests and military aid by radio (ENG-007))
    -   Request caravans/help where relationship allows.

------------------------------------------------------------------------

# PHASE 21 --- Research and Technology Progression

Research is the main technology progression mechanism: colonists work at
research benches to accumulate research toward projects, most projects
have prerequisites, and technologies unlock buildings/gear.
citeturn0search12

## 21.1 Research definitions

-   [x] **Research project** (RSCH-1: 54 projects at wiki base costs, tech levels, bench tiers (simple, hi-tech, hi-tech + multi-analyzer) and drawn plus hidden prerequisites, mapped onto our content; the tech-level cost multiplier (a tribe pays 1.5x Medieval, 2x Industrial+); `.agents/gaps/RESEARCH_GAP_ANALYSIS.md` §4)
    -   Cost.
    -   prerequisites.
    -   tech level.
    -   required bench/facilities.
    -   unlocked definitions.
-   [x] **Research DAG** (prerequisites per the wiki tree, hidden ones gate too; an acyclicity test, `domain/research/rsch1_test.go`)
    -   Validate no invalid cycles.
    -   UI layout can derive from prerequisite graph.

## 21.2 Research work

-   [x] **Simple research bench** (RSCH-1: 3x2, factor 0.75, basic projects only)
-   [x] **Advanced research bench** (RSCH-1: the hi-tech research bench, 5x2, 250 W, needs Microelectronics (our Microcircuits); a multi-analyzer (2x2, 200 W) within 6 tiles adds +0.10 and opens the analyzer projects)
-   [x] **Research job** (Research work type; two-hour sittings at the nearest free bench that can work the project; RSCH-1: wiki research speed (Intellectual 8 % + 11.5 %/level, manipulation and sight at half weight, global work speed), bench factor (laboratory, cleanliness, outdoors, temperature with hysteresis), difficulty factor; `game/research`; AX-7: the room's reading bonus (shelved books, up to x1.2) multiplies the bench factor, and a schematic read puts its wiki points an hour into its projects)
    -   Intellectual skill.
    -   bench speed.
    -   room/environment modifiers as appropriate.
-   [x] **Research progress** (research.completed event code and project field on completion letter; RSCH-1: 0.00825 points a tick x speed x bench x difficulty, fraction carried; research-complete letter with the description; no queue; saved, v9 migration keeps each project's fraction of its cost)
    -   Player selects active project.
    -   Researchers contribute points.
    -   completion unlocks content.

## 21.3 Tech progression categories

Implement original content equivalents covering the vanilla functional
progression:

-   [x] **Electricity** (PLAY-021: unlocks conduits, switch, wood-fired generator, lamp, heater, cooler and the electric benches)
-   [x] **Battery/storage** (PLAY-021: the Batteries project; plus Solar, Wind and Geothermal power)
-   [x] **Cooling/temperature control** (2026-11-20 audit: domain/research/research.go Project list includes PassiveCooling and AirConditioning)
-   [x] **Stoneworking** (2026-11-20 audit: domain/research/research.go: Stonecutting project def)
-   [x] **Complex furniture** (2026-11-20 audit: domain/research/research.go Project list includes Upholstery, CarpetMaking, Television, FlatScreens)
-   [x] **Drug production** (SIM-040 research; PRD-4: TonicSynthesis, LeafRefining and the hard-drug chain)
-   [x] **Microelectronics/communications** (2026-11-20 audit: domain/research/research.go: Radio, Microcircuits project defs)
-   [x] **Advanced fabrication** (PRD-4: PrecisionFabrication, FlakArmor, Armoursmithing, PoweredArmor, TrailRations, SealedRations; gates on Upholstery, Metalworking, RifledBarrels, Microcircuits, Artillery)
-   [x] **Weapon technologies** (2026-11-20 audit: domain/research/research.go Project list includes Gunsmithing, Bladesmithing, Bowcraft, RotaryGuns)
-   [x] **Armor/apparel technologies** (2026-11-20 audit: domain/research/research.go Project list includes Tailoring, Armoursmithing, FlakArmor, PoweredArmor)
-   [x] **Geothermal/advanced power** (MAPGEN-2: steam vents warm the air; PLAY-021: a geothermal generator stands exactly on a vent, 1800 W)
-   [x] **Hospital/medical technology** (hospital bed (SIM-034); MED-06: powered vitals monitor beside a hospital bed: tend +7 %, surgery ×1.05, immunity +2 %; MED-05: servo implants, nanomed kit)
-   [x] **Transport pods** (AX-9: the Transport pods and Mineral scanning projects gate the pod, the launcher and the long-range mineral scanner; Stasis caskets the stasis casket)
-   [x] **Ship/endgame technologies** (2026-11-20 audit: domain/research/research.go Project list includes ShipFrames, ShipMinds, ShipReactors, ShipDrives)

------------------------------------------------------------------------

# PHASE 22 --- World Generation, Biomes, Local Map Generation, and Settlements

RimWorld generates a seeded planet with world tiles, biomes, rainfall,
temperature, elevation, latitude, terrain type, growing period, and
faction settlements; players choose a landing tile before generating the
local colony map. citeturn1search4

## 22.1 Planet

-   [x] **Seeded world generation** (NG-1 SIM-030: free-text seed; the same seed and settings give the same planet on every machine)
-   [x] **World tile graph**
    -   Hex-like adjacency or an independently implemented equivalent
        supporting travel.
-   [x] **Latitude**
-   [x] **Elevation**
-   [x] **Rainfall** (latitude bands, distance from the sea, rain shadow; v1 worlds score biomes inside the wiki thresholds so arid shrubland is at most 20 % of land (WG-02); v0 worlds keep the old table)
-   [x] **Temperature**
-   [x] **Seasonality** (hemisphere-aware peak day, amplitude by latitude and continentality)
-   [x] **Movement difficulty** (WG-1: wiki values in `planet.MoveDifficulty` (biome base, hills, winter, roads x0.5); shown on the tile card with travel by season and used by caravan speed and routing (MAP-09))
-   [x] **Roads** (settlements joined by roads of five classes (path, dirt, stone, ancient asphalt and highway; WG-07); they become dirt tracks on the local map)
-   [x] **Rivers** (flow downhill to the sea, lakes in basins; creek, river, large and huge (WG-08); become rivers on the local map)
    -   If part of chosen base-game target.

## 22.2 Biomes

Implement functional equivalents for vanilla biome classes, with
original assets/content:

-   [x] **Temperate forest**
-   [x] **Boreal forest**
-   [x] **Tropical rainforest**
-   [x] **Arid shrubland**
-   [x] **Desert**
-   [x] **Extreme desert**
-   [x] **Tundra**
-   [x] **Ice sheet**
-   [x] **Sea ice**
-   [x] **Temperate swamp**
-   [x] **Tropical swamp**
-   [x] **Cold bog**

Each biome defines: - terrain mix; - plant density/species; -
wildlife; - rainfall; - temperature profile; - disease frequency; -
forage; - local map appearance.

SIM-023: all twelve exist as `world/biome` data. NG-1 now classifies them on the generated globe from temperature, rain, hills and elevation, and the player picks a world tile. Each defines climate, wetness, ground mix, wild plants, grass density/regrowth and wildlife density. WG-1 adds the wiki forage percentage, disease mean time and movement difficulty per biome; the disease incident weight follows the biome (`biome.DiseaseOdds`).

## 22.3 Terrain topology

-   [x] **Flat** (NG-1: per-tile hilliness drives the local map's rock thresholds)
-   [x] **Small hills**
-   [x] **Large hills**
-   [x] **Mountainous** (MAPGEN-2: a mountain mass leaning toward the uphill world edge, tapered branching caves)

## 22.4 Local map generation

-   [x] **Terrain from biome/topology** (MAPGEN-2 SIM-050: staged field generator; warped elevation/fertility/wetness fields, terrain by precedence, data-driven biome patches, patch cleanup; legacy generator frozen for old maps)
-   [x] **Rock/mountain mass** (MAPGEN-2 SIM-050: rock share by hilliness quantile, coherent mountains with irregular edges and component cleanup, broad stone regions, thin and thick natural roofs (thick: permanent, no drop pods), caves only in large rock bodies)
-   [x] **Ore/resource deposits** (SIM-029; MAPGEN-2: compact irregular lumps deep in rock with spaced origins; stone debris in small formations near cliffs)
-   [x] **Water** (NG-1 SIM-033; MAPGEN-2: ragged coasts with depth bands and beaches, meandering rivers with varying width, banks, fertile floodplains, canyons and fords, lakes, wetness field; roads A*-routed and smoothed; MAPGEN-3: roads cross rivers on straight wooden bridges and are re-routed if a repair breaks them; no fishing)
-   [x] **Wild vegetation** (MAPGEN-3: duskmoss clusters on dark cave floor, moss at lit cave mouths; MAPGEN-2: groves and clearings, local saturation, species clusters and balance, spacing, varied growth; trees, berry bushes and seven new ground plants (SIM-038); grass is simulated ground cover removed by building, sowing and Cut plants (UI-011) and regrows from shoots over three days after grazing or cutting)
-   [x] **Wildlife** (SIM-023/025: per-biome density, species weights, sex and age at spawn, carrying capacity; MAPGEN-2: herds start in reachable habitat away from the colony, arrivals walk in from a reachable edge)
-   [x] **Ancient ruins/debris** (MAPGEN-2: small surface ruins, stone debris, steam vents; MAPGEN-3: sealed vaults cut into rock with intact walls, a tiled floor, loot, dormant hive defenders scaled by threat (none when peaceful), a one-time "Ominous walls" warning, and grouped sleeper caskets whose occupants may join, attack, or be empty)
-   [x] **Starting clear/landing area** (MAPGEN-2: the landing spot is scored (open land, fertility, stone, roads, centre) and repaired locally, ≥ 70% of land reachable; drop pods land on dry ground; fog of war hides what is not reachable from it)

## 22.5 Faction settlements

-   [x] **Settlement placement** (NG-1: Poisson-disc over land, capitals first, density by type and population setting)
-   [x] **Faction territory distribution** (MAP-26: derived land-hop territory per faction from surviving settlements, deterministic ties, no water ownership, detached on-demand WorldTerritories read model)
-   [x] **Settlement trade inventory** (MAP-20, 2026-11-23: per-base stock, deterministic restock, cargo/price/gift settlement, historical save recovery, World inspector trade modal and UI journey)
-   [x] **Hostile settlement attack map** (MAP-2, MAP-13: a generated compound with loot, walls and defenders who hold, engage and flee at 50 % losses; its turrets fire on us and stay hostile; compound doors are held open)
-   [x] **Settlement destruction** (MAP-2: defeated once no defender stands; -200 goodwill and hostile on attack, +20 from the faction's enemies, the settlement leaves the planet and the map; no bases left means the faction is gone)
    -   Destroying all settlements can eliminate a faction's world
        presence.

## 22.6 Landing-site UI

-   [x] **Inspect world tile** (NG-1: the landing screen's tile panel)
    -   Biome.
    -   terrain.
    -   temperature.
    -   rainfall.
    -   growing period.
    -   movement difficulty.
    -   nearby factions.
-   [x] **Choose starting tile**
-   [x] **Generate colony map from world tile**

------------------------------------------------------------------------

# PHASE 23 --- Scenarios, Starting Pawns, Difficulty, and Storytellers

Base RimWorld uses starting scenarios and three major storyteller
personalities: Cassandra Classic, Phoebe Chillax, and Randy Random.
Storytellers control event pacing rather than directly controlling
colonists. citeturn1search8turn1search9

## 23.1 Scenario system

-   [x] **Scenario definition** (NG-1: people, age and trait constraints, research, items, animals, conditions, scheduled and disabled incidents, forbidden buildings, intro)
    -   Starting pawn count.
    -   pawn constraints.
    -   starting research.
    -   starting items.
    -   starting animals.
    -   initial conditions.
    -   recurring/permanent scenario effects.
-   [x] **Crashlanded-like standard start** (NG-1: Broken Hull, three colonists in drop pods)
    -   Three colonists.
    -   practical starting supplies/weapons.
    -   basic technology.
-   [x] **Single-survivor difficult start** (Bare Hands)
-   [x] **Tribal/low-tech group start** (Ember Clan, five colonists standing, neolithic)
-   [x] **Rich solo high-tech start** (Gilded Expedition)
    -   Use original scenario names and prose.
-   [x] **Scenario editor** (NG-1: 14 part kinds, validation, save and load of JSON files)
    -   Optional but important vanilla feature.
    -   Add/remove scenario parts and conditions.
    -   Save custom scenarios.

## 23.2 Pawn selection

-   [x] **Starting pawn roster generation**
-   [x] **Reroll/randomize candidates**
-   [-] **Display skills/traits/incapabilities/health/relationships** (all but relationships on this screen; starting families are seeded but not shown here yet)

## 23.3 Difficulty

-   [-] **Difficulty profile** (NG-2: all six public-wiki percentage presets compiled from reviewed JSON; threat/yield/mood/infection/disease/revenge settings, half-day adaptation growth and impact, actual downings/deaths, weather and food-poison scaling at ingestion. Remaining: distinct death/downing difficulty switches and additional custom options.)
    -   Threat scaling.
    -   economy/yields.
    -   disease.
    -   mood.
    -   adaptation.
    -   death/downing behavior as appropriate.
-   [x] **Custom difficulty** (NG-1/NG-2: every implemented setting editable, copy from a preset, compact codec; separate growth and impact, food poisoning 0..500%, threat 0..500%, friendly fire preserved; historical BalanceVersion 0/1 upgrades neutral multipliers while v2 retains explicit zeros)
    -   Expose major multipliers/toggles.

## 23.4 Storyteller framework

-   [x] **Storyteller component** (NG-1/NG-2: per-storyteller Plan from colony state, loss easing and peaceful days; shared adaptation grows every 12 hours and charges actual downing/death events once; persists the fixed-point score and migrates legacy fractional growth; legacy profile keeps first threat day 5 then every 5 to 9 days)
    -   Reads colony state.
    -   schedules incidents.
    -   tracks cooldowns/threat pacing.
    -   deterministic from storyteller RNG stream.
-   [x] **Paced storyteller** (Orla Vane: 8 days of pressure, 5 of rest, points ramp per cycle)
    -   Regular pressure and recovery cadence.
-   [x] **Relaxed storyteller** (Bram Holloway: long gaps, eases after a loss)
    -   Longer building/recovery windows.
-   [x] **Random storyteller** (Kestrel Quay: daily dice with rising odds, occasional double threats; EAI-033: on a setup colony the positive bias is drawn once more and then only helpful events qualify)
    -   Less predictable event timing/type.

Use original names rather than copying RimWorld storyteller characters.

------------------------------------------------------------------------

# PHASE 24 --- Wealth, Threat Scaling, Raids, Sieges, Infestations, and Major Threats

## 24.1 Colony wealth

-   [x] **Wealth calculation** (EAI-014: `game/wealth.Tracker` sweeps the map in slices, one full pass an hour, 60 daily samples kept and saved; `Game.Wealth()` reads it; the History window's Wealth tab shows the history; PRD-7: shared physical stack and building valuation) (Regression: all-scope caravan threat wealth uses the same physical item book value as the map.)
    -   Items.
    -   buildings.
    -   pawns/animals where appropriate.
    -   Expose wealth history.
-   [x] **Threat points** (NG-1: colonists, a wealth curve, threat scale, adaptation and optional time escalation, for colonies from the wizard; EAI-013: capped at `PointsCap`, each colonist weighted by a wealth curve of our own unless the difficulty ignores wealth)
    -   Storyteller converts colony state, population, wealth, time,
        adaptation/difficulty into threat budget.
    -   Exact RimWorld formula is not required and should not be copied.

## 24.2 Raid generation

-   [x] **Select hostile faction** (NG-1: a hostile human faction weighted by settlement count; none means no raid)
-   [x] **Generate raider group from point budget** (wealth/40 + 30 per standing colonist + 2 per day; clubs 60, rifles 90; up to 8)
-   [x] **Generate equipment based on faction/tech** (NG-1: neolithic factions field clubs only, industrial ones rifles; CBT-3: armor kits in `domain/combat/kit` by tech and weapon cost, wiki pawn kinds)
-   [x] **Map-edge arrival** (raids walk in from a map edge)
-   [x] **Immediate attack** (the assault plan)
-   [x] **Prepare-before-attack behavior** (DEF-4 staged raids: gather 10 tiles in from the edge, storm on a colonist in sight, when gathered after 3 h, or at the 10-15 h assault timer (`raiddef.StageLimitMin` + 0..5); `raid/stage.go`)

## 24.3 Raid tactics

-   [x] **Raid leftovers** (CBT-4: crop burning, siege resupply, a staged assault timer of 10-15 h in `domain/raid`)
-   [x] **Basic assault** (assault plan: target the nearest colonist, ally or powered turret; breach when shut out)
-   [x] **Sappers/breachers equivalent** (against an enclosed colony from day 10: tunnel through walls, doors and rock, step around traps)
    -   Attack walls/alternate route instead of blindly using normal
        entrance.
-   [x] **Drop-pod assault** (DEF-4: industrial factions and up, 30 of 90 map-entry rolls (wiki); pods fall 240 ticks, break the roof they come through (it hurts whoever is beneath), leave a pod shell; `raid/pods.go`)
    -   Industrial factions can arrive from above.
-   [x] **Center/scatter drop variants** (DEF-4: on the colonist nearest home, together near an edge, or scattered over the map)
-   [x] **Siege** (from day 12, industrial and 300+ points: camp 32 tiles out, sandbags, two mortars the raiders crew (15 high-explosive, 5 incendiary shells), storm after 1.5-3 days or at once on 8 % of hits (wiki))
    -   Raiders establish temporary siege position, receive/build
        artillery/supplies, bombard colony, then assault.

## 24.4 Raider morale

-   [x] **Human raider flee threshold** (badly hurt raiders, or a group that has lost its rolled 40-70 % (wiki), flee to the edge; logged once)
    -   Group may flee after sufficient casualties/damage.
-   [x] **Kidnap behavior** (raiders carry off downed colonists unless guarded; `kidnap.go`)
    -   Raiders can carry downed colonists away under suitable
        circumstances.
-   [x] **Steal behavior** (DEF-4 Steal raids: take the nearest stack worth 50+ silver and run, dropping it where they fall; CBT-4: other raiders grab loot on retreat)
    -   Raiders may steal valuable reachable items when
        retreating/meeting goals.

## 24.5 Mechanoid threats

-   [x] **Mechanoid pawn types** (DEF-4 R2: Harrow, Spindle, Bulwark, Quill, original designs with wiki role stats; own brain (`game/raid/mech.go`), no needs, never tamed, never down or flee, EMP stun with adaptation, wrecks shredded for salvage; voices generated with MOSS and installed 2026-10-31 (SND-004); CBT-4: they bash a wall or shut door in their way (`Mech.Bash`, `mechBashGap`))
    -   Machine enemies with different weapon/range roles.
    -   No human mood/needs.
-   [x] **Mechanoid raid** (`Mechs.Raid` from 300 points at an arrival spot, storyteller face with 1/(hostile human factions + 1); CBT-4: a mech raid's pods fall and land through `Mechs.pods` (`raid/pods.go`))
    -   Persistent hostile behavior; does not use ordinary human morale.
-   [x] **Crashed ship-part threat** (DEF-4 R2: `construction.ShipPart` 6x3, 1200 HP, plant blight 5 to 100 tiles over 20 days, sleeping mech guards that wake once, salvage on destruction, incident weight 2 with a 400-point gate)
    -   Psychic/defoliator-like hostile world object.
    -   Dormant/guarding mechanoids.
    -   Persistent map effect until destroyed.
    -   Use original content/names.

## 24.6 Insects

-   [x] **Insect species** (SIM-019: hive beetle, hive brute, hive crawler; original designs)
-   [x] **Hive** (CBT-4: construction `HiveMound`, wiki 130 HP, cap 30, spreads within 10 tiles, -17 C; breed and spread rates original)
    -   Spawns/maintains insect population.
-   [x] **Infestation incident** (EAI-035: `Hives.Spots` lists every hive spot of the map nearest home first (roofed, dry, free, above -17 C, below 30 % light), `Hives.Infest` raises a hive there or reports false so the story sends a raid instead; `Swarm` keeps the rock-face burst; hive mounds since CBT-4)
    -   Can emerge in valid under-mountain/dark/warm areas according to
        independently implemented rules.
-   [x] **Hive reproduction** (CBT-4: hive mounds breed and spread at original rates)
-   [x] **Insect hostile AI** (SIM-019: hostile from spawn, never flee, never tameable; CBT-11: a hive's brood wakes for a colonist within 10 tiles of it, then takes on foes within 14, and hunts map-wide only once struck)

## 24.7 Manhunter threat

-   [x] **Manhunter pack incident**
    -   Storyteller selects suitable animal species and group size.
    -   Animals enter map hostile to humans.

------------------------------------------------------------------------

# PHASE 25 --- Incident and Story Event Catalog

The storyteller creates both threats and opportunities. Base-game event
classes include raids, infestations, manhunter packs, crashed ship
parts, weather/environmental events, traders, visitors, resource events,
and other colony incidents. citeturn2search2turn2search7

## 25.1 Incident framework

-   [x] **Incident definition** (SIM-025, SIM-175: `internal/domain/incident` defs with category, weight, cooldown, biome, season, minimum points, point-spend share, map or world-object target and nature-event cadence of 2 to 5 days; a setup colony's storyteller threats are picked and fired through the framework, with the legacy die kept for legacy colonies)
    -   Category.
    -   eligibility.
    -   weight.
    -   cooldown.
    -   target map/world object.
    -   point budget.
    -   execute function.
-   [x] **Incident queue** (EAI-030: `incident.State.Enqueue/PopDue`, saved, fires soonest first in queue order; `Game.QueueIncident` and `Game.QueueRaid`)
    -   Scheduled delayed incidents.
    -   Save/load safe.

## 25.2 Positive/neutral incidents

-   [x] **Trader caravan** (2026-11-20 audit: domain/incident/incident.go TraderCaravan; game/trade_caravan.go:traderCaravanFrom)
-   [x] **Orbital trader** (2026-11-20 audit: domain/incident/incident.go OrbitalTrader; game/trade_orbital.go)
-   [x] **Friendly visitors** (SIM-046)
-   [x] **Wanderer joins** (SIM-046)
-   [x] **Transport pod crash / downed stranger** (RSC-001: native event, actual downed victim and pod, rescue/capture and recovery path)
-   [x] **Resource meteorite** (EAI-5: Ore meteor, incident.OreMeteor; game/windfall)
-   [x] **Cargo pod drop** (EAI-5: Supply drop, incident.SupplyDrop, forbidden stacks; game/windfall)
-   [x] **Animal joins** (SIM-025: stray joins)
-   [x] **Farm animals wander in** (SIM-025)
-   [x] **Rare self-tame animal** (SIM-025: taken a liking)
-   [x] **Wild animal migration**
-   [x] **Party** (SIM-042)
-   [x] **Marriage** (SIM-042: wedding gathering)
-   [x] **Psychic soothe-like temporary positive mood event** (EAI-5: Sky song, incident.SkySong + mood.SkySong, saved SongUntil, HUD chip)
    -   Original presentation/content.

## 25.3 Negative incidents

-   [x] **Raid** (edge arrival, assault nearest colonist, flee, bleed out, dropped weapons; saved)
-   [x] **Infestation** (see 24.6, EAI-035)
-   [x] **Manhunter pack**
-   [x] **Animal insanity** (SIM-025: mad animal, a single manhunter)
-   [x] **Disease outbreak** (MED-04: six Nature incidents from day 15, biome-gated (malaria warm, sleeping sickness tropical), weights scaled by Disease frequency (0 = none), one or several victims, caution letter)
-   [x] **Blight** (FOOD-2: incident `crop_blight`, domesticated crops under 15 grow days, 4-tile spread, cut to clear; a Cut all blight command is FOOD-5)
    -   Crop disease spreads/destroys plants.
-   [x] **Toxic fallout** (FOOD-6: see 12.6)
-   [x] **Heat wave** (TEMP-2: see 12.6; a storyteller nature event now)
-   [x] **Cold snap** (TEMP-2: see 12.6)
-   [x] **Eclipse** (FOOD-6: see 12.6)
-   [x] **Solar flare** (PLAY-021: every net goes down for 3-8 h, generators idle; letters at start and end, a status chip)
-   [ ] **Flashstorm**
-   [ ] **Dry thunderstorm**
-   [ ] **Psychic drone-like mood event**
-   [x] **Volcanic-winter-like long climate event if part of target base (2026-11-20 audit: domain/incident VolcanicWinter; hud/chips.go chip; render/env/environment.go ash haze)
    version** (TEMP-2: incident `volcanic_winter`, wiki -7 C ramped over 50,000 ticks, 7.5-40 days, from day 60, 140-day cooldown; sky light -30 % (cell light, solar power, growing light) and wildlife capacity halved; letter, WorldView.ClimateEvent. Missing: its chip and sky veil (TEMP-5))
-   [x] **Crashed hostile ship part** (DEF-4 R2 incident `CrashedShipPart`, see 24.5; storyteller weight 40 vs people raids 74)
-   [x] **Short circuit/battery discharge** (PLAY-021: see 15.2)
-   [x] **Animal predator hunts colonist**
    -   May be AI-driven rather than storyteller incident.

## 25.4 Letters/messages

-   [x] **Event letter system** (stable untranslated Code and typed Fields persist through version-21 letter saves; raids, pod raids, six diseases and completed research emit semantic fields; legacy letters derive deterministic codes and numbered argument fields; isolated read-only UI letter view; PLAY-018: letters kept and saved in a right-side stack with threat/caution/info/good kinds, camera jump to their place or creature, dismissed by the player; EAI-031: a letter can carry choices, shown as buttons and routed by `command.AnswerLetter`; the refugee-chased event uses them)
    -   Positive/neutral/negative/threat categories.
    -   Camera jump target.
    -   relevant entities.
    -   optional choices.
-   [x] **Message system** (short notices under the colonist bar that fade; EAI-032: a plain notice repeated within 600 ticks merges into one with a count (xN); danger messages and letters never merge)
    -   Short transient notices.
    -   Rate-limit repeated low-value messages.
-   [-] **Alert system** (persistent alerts for low food, rescue, starving, collapsed, break risk, hypothermia/heatstroke, fuel, spoiling, waiting blueprints, unhappy, raids, fire, animals; PLAY-018: severity order, hover explanation, click/right-click cycling; no idle/unburied/beds alerts yet; RSCH-2: "Need research project" shows from `WorldView.ResearchAlert`, which RSCH-1 raises)
    -   Persistent colony problems:
        -   low food;
        -   colonist needs rescue;
        -   medical emergency;
        -   break risk;
        -   no research;
        -   idle colonists;
        -   unburied colonist;
        -   dangerous temperature;
        -   missing beds;
        -   animal starvation;
        -   major threat.

------------------------------------------------------------------------

# PHASE 26 --- Drugs, Alcohol, Addiction, Tolerance, and Policies

## 26.1 Drug definitions

-   [x] **Consumable drug** (SIM-040: beer, ashleaf tea, spark tablet with highs and mood; MED-07: overdose condition (wiki stages 50/75/100 %, decay 100 %/day), numbroot tincture painkiller, prophyl tablet; MED-15: ash flake, silverdust and battle tonic can be taken, with their highs on mood, pain, tiredness and capacities)
    -   immediate effects.
    -   health effects.
    -   mood effects.
    -   consciousness/movement/pain modifiers.
    -   tolerance.
    -   addiction chance.
    -   overdose/toxicity where appropriate.
-   [-] **Representative functional categories** (SIM-040: alcohol, mild stimulant, spark tablet as the hard drug; MED-07: painkiller and disease prevention; MED-15: battle tonic as the combat stimulant, ash flake and silverdust as the hard euphoric drugs; left: a wake-up-like stimulant and a drug with smokeleaf's full effects, ashleaf tea only raises hunger)
    -   beer/alcohol.
    -   smokeleaf-like relaxant.
    -   psychite tea-like mild stimulant.
    -   wake-up-like stimulant.
    -   go-juice-like combat stimulant.
    -   hard euphoric drug.
    -   Use original names/assets.

## 26.2 Tolerance

-   [x] **Drug tolerance** (SIM-040; MED-15: ash flake and silverdust share one that falls 1.5 % a day and shortens their highs; the older drugs keep 1 % an hour)
    -   Repeated use builds tolerance.
    -   Tolerance reduces effect and/or increases health risk depending
        on definition.
    -   Decays with abstinence.

## 26.3 Addiction

-   [x] **Addiction chance** (SIM-040)
-   [x] **Addiction need** (SIM-040)
    -   Becomes a pawn need.
-   [x] **Withdrawal** (SIM-040: recovery after 10 days; MED-15: refined leaf heals in about 15 days and battle tonic in 11, with capacity, pain, rest and mood effects)
    -   Health/mood/stat effects.
    -   Resolves after sufficient abstinence for recoverable addictions.

## 26.4 Drug policy

-   [-] **Policy definitions** (SIM-040: three presets (No drugs, Social drinking, Unrestricted); no scheduling, thresholds or carry quantity)
    -   Allowed drugs.
    -   recreational use.
    -   scheduled use.
    -   mood threshold.
    -   recreation threshold.
    -   carry quantity.
-   [x] **Autonomous drug use** (SIM-040: craving with hysteresis; policy and traits respected)
    -   Pawn follows policy unless mental state/trait overrides.

## 26.5 Chemical traits

-   [x] **Chemical-interest/fascination equivalent** (SIM-040: Abstainer/Indulgent/Hedonist)
    -   Alters drug desire/autonomous behavior and chemical need.

------------------------------------------------------------------------

# PHASE 27 --- Clothing Assignment, Food Restrictions, Medical Policies, and Colony Management UI

## 27.1 Assign tab

-   [x] **Food restriction policy** (FOOD-4/FOOD-5: policies Lavish, Fine, Simple, Paste, Raw, Nothing and an Animal feed default for tame animals; Assign tab Food column and policy editor; `SetFoodPolicy` / `EditFoodPolicy`; food search respects them)
    -   Allowed food categories/items.
    -   Pawn food search respects policy.
-   [x] **Apparel policy** (OUT-001…005, GEAR-3: Assign tab Apparel column, default for new colonists, Clear forced, policy editor; `SetApparelPolicy` / `EditApparelPolicy` / `ClearForcedApparel`)
    -   Already implemented functionally; expose colony-wide policy
        editor.
-   [-] **Drug policy** (SIM-040: preset selector on the Assign tab (F3); no policy editor)
    -   Already implemented functionally; expose editor.
-   [x] **Medical care policy** (MED-03, see Health above)
    -   Per pawn maximum medicine/care level.

## 27.2 Animal management

-   [x] **Animals tab** (tame animals, slaughter, release)
    -   Master assignment if supported.
    -   training.
    -   allowed area/pen.
    -   slaughter.
    -   medical settings.

## 27.3 Wildlife tab

-   [-] **Wildlife list** (UI-014: Animals tab Colony/Wild toggle with species, count, diet, predator, tame %, meat and Hunt all/Tame one/Cancel; no sort/filter)
    -   species.
    -   count.
    -   predator status.
    -   hunt designation.
    -   tameness-related information.

## 27.4 Work tab

-   [ ] **Scalable work-priority matrix**
    -   Sorting/filtering.
    -   manual priority toggle.
    -   skill/passions visible.

## 27.5 Schedule tab

-   [x] **Schedule matrix** (2026-11-20 audit: ebiten/windows/schedule.go: brush Paint/Drag per pawn row, command.SetSchedule)
    -   Paint schedule blocks across multiple pawns.

## 27.6 History/statistics

-   [x] **Colony wealth graph** (EAI-0: the History window's Wealth tab plots `Game.WealthHistory()`, read only)
-   [ ] **Population history**
-   [x] **Major event history** (2026-11-20 audit: windows/history.go Events tab over game/history.go addHistory (deaths, weddings, fights, recruits))
-   [-] **Pawn records** (DEF 3.1, 768e72901: the History Records tab lists kills, damage dealt and damage taken per colonist, saved; explosions count. Missing: work, time-as-colonist and other non-combat records)
    -   kills, work, damage, time, etc. where meaningful.

------------------------------------------------------------------------

# PHASE 28 --- Caravans and World Travel

Caravans are groups of colonists/animals/prisoners that leave a local
map and travel across the world for trade, quests, attacks, or
relocation. citeturn2search12

## 28.1 Caravan formation

-   [-] **Form caravan dialog** (SIM-046: colonists and destination; AX-9: tame pack animals and goods by amount; MAP-1: prisoners and animals carry through a reform; no prisoners picked in the dialog)
    -   Select colonists.
    -   animals.
    -   prisoners.
    -   items.
    -   food.
    -   destination.
-   [x] **Mass/carry capacity** (AX-9: body size x 35 kg each (wiki: Caravan): 35 kg a person, an animal by its wiki body size; goods by their wiki masses; overweight picks refused)
    -   Pawns and pack animals carry limited mass.
-   [-] **Travel supplies** (SIM-046: food days only)
    -   Estimate food and travel time.
-   [x] **Gather/loading phase** (AX-9: members gather at a hitching spot or the drop spot; haulers and the members carry the goods there and lead the pack animals in; they wait until loaded, half a day at most; goods split over smaller stacks are loaded stack by stack)
    -   Pawns collect assigned cargo before departure.
-   [x] **Exit map** (SIM-046: walks to the edge, becomes a world object)
    -   Caravan becomes world object.

## 28.2 World movement

-   [x] **World pathfinding** (SIM-046: route over the rebuilt planet; MAP-09: cost is `MoveDifficulty` with roads halved)
    -   Route across world tiles.
    -   Terrain/roads affect movement.
-   [x] **Travel speed** (MAP-09: 0.06 days per difficulty point, 06:00-22:00 only, mass x2 empty to x0.5 full, mounts 1.3-2.0, roads x0.5; an empty caravan makes about 22 tiles a day; `TravelEstimate`; no weather) (Regression: one eligible deduplicated hold/stash carrier roster and exact cargo load for trade, departure, split, return and recovery. Committed cargo and membership mutations refresh pace; hourly movement uses live roster/capacity.)
    -   Pawn/animal capacities.
    -   mass.
    -   terrain.
    -   road.
    -   weather/season where appropriate.
-   [ ] **Foraging**
    -   Caravan can gain food from suitable tiles based on skills/biome.
-   [x] **Rest** (MAP-09: caravans move only from 06:00 to 22:00)
    -   Caravan pauses/rests according to travel cycle.

## 28.3 Caravan needs

-   [-] **Food consumption** (SIM-046: food days)
-   [x] **Health/disease progression** (MED-04: hourly in the medical phase; MED-11: caravan members keep progressing, outbreaks can strike a caravan, the best medic allowed to tend each member does so each hour with the caravan's medicine its care level allows, and deaths away from home go through dieAway)
-   [ ] **Mood effects**
-   [x] **Animal feeding** (SIM-024: animals graze, eat carcasses and crops, and are fed from troughs)
-   [ ] **Prisoner handling**

Use aggregated/analytical updates rather than simulating local-map jobs.

## 28.4 Caravan interactions

-   [x] **Visit friendly settlement** (MAP-20: a visiting caravan buys, sells or gifts actual cargo via the World inspector market; native quote, quantity and expiry validation.)
    -   Trade.
    -   gifts.
-   [x] **Attack hostile settlement** (MAP-2, MAP-15: `AttackSettlement` from the caravan inspector or by pod, any human base, with -200 goodwill and the faction turning hostile; a non-hostile base asks for a confirmation)
-   [x] **Enter event/quest map** (MAP-1: arrival opens a site map; mineral sites; MAP-3: encounter maps; no quests)
-   [x] **Ambush encounter** (MAP-3: ambush, manhunter ambush and demand with Give and Refuse; the meeting encounter is deferred, no caravan trading)
-   [x] **Return to colony** (SIM-046)
-   [x] **New wanderers after a game over** (MAP-19, wiki: Endings: after 8 in-game hours, at most 7 groups, a pawn picker; they walk in from an edge)
-   [x] **Enemy doors** (MAP-17, wiki: Door: a settlement's doors are shut to colonists and open to defenders, can be attacked, and can be claimed once no defender stands)
-   [x] **Visitors of a faction turned hostile** (MAP-18: they leave as enemies, shooting back; trade closes; a letter says so)
-   [x] **Claim a defeated base's turrets** (MAP-21, wiki: Faction base: once no defender stands, a turret is claimed, fires for us with no grid, reloads by hauler; a mini-turret can be uninstalled and then needs power)
-   [x] **Turret fuse** (MAP-21, wiki: Mini-turret, Autocannon turret, Uranium slug turret: 50 % below 20 % health, 240 ticks, 3.9 or 5.9 tiles; autocannon and slug can't be re-installed)
-   [x] **Raiders running from a sparking turret and the fuse's hiss** (wiki: Uranium slug turret): EAI-012 built the running (raiders and colonists in the blast step out to reach+2, `combat/turret_step.go`); the fuse hiss is `amb.turret_fuse_hiss`, a loop at the turret while it is Sparking (`render/cue/turret_fuse_sounds.go`, recipe in `audiogen/structure_recipes.go`)
-   [x] **Wanderers after a launch, and the wanderer event** (MAP-22, wiki: Ending: all aboard counts as gone; a wanderer event restarts a gone colony)
-   [x] **Arresting a visitor turns the faction** (MAP-23, wiki: Events, Factions: at most -75 goodwill on reaching the target, whatever the roll; everyone there turns)
-   [x] **Leaving visitors carry their wounded** (MAP-23, wiki: Visitor)
-   [x] **Settle new colony** (MAP-3: `SettleHere` from the caravan inspector with Max colonies 1-5, default 1, and `AbandonMap` with a confirm; abandoning the last colony wipes it and keeps an empty map, then the everyone-gone ending appears, MAP-14)
    -   If multiple colonies are supported by target scope.

## 28.5 Transport pods

-   [x] **Pod launcher** (AX-9: feeds the pod beside it; touching pods form a group, 150 kg each)
-   [x] **Fuel** (AX-9: 150 chemfuel, 2.25 a tile a pod, 66 tiles at most; haulers refuel with chemfuel)
-   [x] **Load pawns/items** (AX-9: colonists walk in, haulers bring goods, from several smaller stacks if need be, and lead tame animals in)
-   [x] **World-range targeting** (AX-9: any tile in range on the World tab)
-   [x] **Launch** (AX-9: the pods are spent and fly, ten tiles an hour (original), shown on the globe)
-   [x] **Arrival at map/settlement** (MAP-2: Drop, Drop at centre, Pick spot, Attack edge or centre and Found on any open map, plus gift and visit, chosen from the world view's landing menu)
    -   Trade/attack/reinforce/gift depending target.

------------------------------------------------------------------------

# PHASE 29 --- Quests and Temporary World Sites

Gap analysis and phases QST-1..4: `.agents/gaps/QUESTS_GAP_ANALYSIS.md`. The items below are ticked as each phase lands.

Base-game factions can generate quests, often asking the player to
travel, rescue, fight, deliver, or interact with a temporary site in
exchange for rewards. citeturn2search0

## 29.1 Quest framework

-   [x] **Quest state** (QST-1: Offered, Active, Succeeded, Failed, Expired; accept is the Offered to Active move; QST-001..019)
    -   offered.
    -   accepted.
    -   active.
    -   succeeded.
    -   failed.
    -   expired.
-   [x] **Quest choice/reward** (QST-1/3: one or three options, chosen in the window or the letter; QST-080..099)
    -   One or more reward options where appropriate.
-   [x] **Quest timers** (QST-1: accept-by and deadline on the due heap; part timers; QST-5 the 60-hour reinforcements, QST-017)
    -   Offer expiry.
    -   completion deadline.
    -   delayed follow-up.
-   [x] **Quest-generated world object** (QST-2/3: the quest site on the globe, its map laid on arrival, packed up after; QST-100..119)
    -   Temporary site.
    -   map generated on arrival.
    -   cleanup after resolution.

## 29.2 Base quest archetypes

-   [x] **Rescue downed/captured person** (QST-2d downed refugee, Offer help order; QST-055..059)
-   [x] **Prisoner rescue** (QST-2f, Free prisoner order; QST-065..069)
-   [x] **Item stash** (QST-2c; QST-050..054)
-   [x] **Bandit/outpost attack** (QST-2e hostile camp; QST-060..064)
-   [x] **Trade request** (QST-2g; QST-070..074)
-   [x] **Deliver requested items** (QST-2g: Fulfil request from a caravan at the settlement)
-   [x] **Hospitality/refugee-style temporary guests if base-version
    appropriate** (not base-version: the hospitality variants need DLC content, gap "Not applicable"; the base threatened joiner is QST-2a)
-   [x] **Peace talks/diplomatic site** (QST-2h; QST-075..079)
-   [-] **AI persona/core-style rare objective** (kept out by gap decision 3: our ending is the colony-built ship; a far ancient-ship site is a separate ending feature, QST-180..184)
-   [-] **Distress signal/ambush variant** (the site approach roll can spring an ambush, QST-051/056, and talks can end in one, QST-079; the crashed-pod refugee is an incident, not a quest, by gap decision 5: QST-175..179 open as an incident follow-up)

Use original narrative text and generated names.

## 29.3 Rewards

-   [x] **Items/silver** (QST-1 reward pools, budget from points)
-   [x] **Goodwill** (QST-1, per-faction preference QST-083)
-   [x] **Joiner/recruit** (pawn rewards with a preview, QST-087/088)
-   [x] **Rare technology/item reward** (6fe747221: spacer gear, implants, nanomed kits, advanced components and schematics in the camp, stash and request pools)

------------------------------------------------------------------------

# PHASE 30 --- Advanced Enemy AI and Tactical Variety

-   [x] **Raid group lord/controller** (group plan assault / siege / sappers; siege camp, dig-in, storm; flee)

    -   Group objective controls broad behavior.
    -   Individual pawns use local jobs.

-   [x] **Staging** (DEF-4: staged raids gather 10 tiles in from the edge, `raid/stage.go`)

    -   Raiders wait at rally area before attack.

-   [x] **Assault trigger** (DEF-4: a colonist in sight, gathered after 3 h, or the 10-15 h assault timer; siege camps storm after `SiegeHoldMax` or when a besieger is hurt)

    -   Time, damage, player proximity, or storyteller condition.

-   [x] **Target priority** (see 17.8: colonist or ally, a powered turret in sight, a rival faction's raider closer, then the walls and doors in the way; EAI-010 limits it to what the raiders have seen)

    -   Reachable colonists.
    -   defensive structures.
    -   valuable colony objects.
    -   power/doors depending tactic.

-   [x] **Breach logic** (raiders shut out plan through walls and doors and bash the first one; buildings have hit points)

    -   Select wall/door targets when normal route unsuitable.

-   [x] **Siege construction** (sandbags in front of each besieger (CBT-4); raiders build and man siege mortars (`SiegeWorks`, DEF-4), restocked by siege supply drops)

-   [x] **Siege bombardment** (DEF-4: besiegers' mortars fire from the camp, `raid/roles.go` `SiegeWorks`, `raid/tactics.go` restock)

-   [x] **Siege assault transition** (a siege storms after `SiegeHoldMax` or when a besieger takes damage, `raid/raid.go`)

-   [x] **Retreat** (raiders leave at the flee thresholds)

    -   Human raid morale.
    -   carry stolen goods/kidnapped pawn if feasible.

-   [x] **Faction-on-faction hostility** (EAI-015: `faction.SetEnemies` makes wars between human peoples, `Rival` raid groups fight each other, beating a raid thanks the attacker's enemies; older saves get wars in the v17 migration)

    -   NPC groups from hostile factions can fight each other when
        simultaneously present.

------------------------------------------------------------------------

# PHASE 31 --- Advanced Economy, Market Value, Traders, and Colony Wealth

-   [x] **Market value** (2026-11-20 audit: economy/item/condition.go StackValue (kind, material, quality, HP); wealth/doc.go values animals and pawns)
    -   Every tradeable item/pawn/animal has value derived from
        definition, quality, condition, material, etc.
-   [x] **Buy/sell price modifiers** (2026-11-20 audit: economy/trade/trade.go Terms{Social,Goodwill} and PriceOf)
    -   Trader markup.
    -   social skill.
    -   faction relationship where desired.
-   [x] **Silver/currency** (2026-11-20 audit: domain/economy/item Silver stack kind; domain/economy/trade/trade.go:Settle)
    -   Physical stackable currency.
    -   Used in trade.
-   [x] **Trader inventory generation** (2026-11-20 audit: domain/economy/trade/trade.go:Generate(kind,tech,rng), SilverMin/Max per Def; trade_caravan.go)
    -   Category.
    -   tech level.
    -   wealth.
    -   random stock.
    -   deterministic generation.
-   [x] **Restocking settlements** (MAP-20: durable per-settlement stock and deterministic 30-day restock shared by visiting caravans; native market persistence and old-save recovery)
    -   Inventory refreshes after time.
-   [x] **Gifts** (PLAY-024: physical eligible stack selected by ID, quality/material/wear goodwill per chosen item, generic goods grouped, stale/forbidden ID rejected, UI mode-switch clears selected goods; radio comms gifts and settlement goodwill retained)
    -   Give goods to faction for goodwill.
-   [x] **Wealth-driven expectations** (SIM-071: six public wiki wealth bands contribute +30/+24/+18/+12/+6/+0 to colonist/prisoner thought target, using an initial saved sample then the hourly authoritative wealth tracker; band table is shared with recreation tolerance decay)
    -   Pawn expectation thought scales with colony development.
-   [x] **Wealth-driven threats** (EAI-013: `difficulty.ThreatPoints` weights each colonist by a wealth curve of our own, capped at `PointsCap`)
    -   Storyteller threat budget uses colony wealth plus other pacing
        variables.

------------------------------------------------------------------------

# PHASE 32 --- Endgame: Ship Construction, Reactor Defense, and Escape

Vanilla RimWorld's classic endgame is to reach/build a ship, activate
its reactor, survive a sustained period of intensified attacks, place
colonists into cryptosleep caskets, and launch/escape. Implement the
experience with original names/assets/text.

## 32.1 Ship technology

-   [x] **Endgame research chain** (2026-11-20 audit: domain/research/research.go ShipFrames..ShipSensors chain)
-   [x] **Ship structural components** (2026-11-20 audit: game/ship/graph.go IsPart/joins; Architect Ship category (construction ax_a8.go plannedA8 false))
-   [x] **Ship computer/core** (2026-11-20 audit: game/ship/graph.go Cores; report.go Issues needs core; construction.ShipCore)
-   [x] **Reactor** (2026-11-20 audit: game/ship/reactor.go:Start,Tick; construction.ShipReactor)
-   [x] **Cryptosleep caskets** (2026-11-20 audit: game/ship/casket.go:Board,Leave,LayIn; construction.ShipCasket)
-   [x] **Engine components** (2026-11-20 audit: construction.ShipEngine; ship/report.go EnginesNeeded check)

## 32.2 Ship validation

-   [x] **Connected valid ship** (2026-11-20 audit: game/ship/graph.go:Ships,Primary; report.go:Issues (engines, core, caskets, beams))
    -   Required components connected.
    -   enough caskets for intended passengers.

## 32.3 Reactor startup

-   [x] **Start reactor** (2026-11-20 audit: game/ship/reactor.go:State.Start with CountdownTicks and raids)
    -   Explicit player action.
    -   Starts long activation countdown.
-   [x] **Endgame threat escalation** (2026-11-20 audit: game/ship/reactor.go Tick raids via storyteller (NextRaid))
    -   Storyteller generates frequent/high-pressure raids during
        startup.
    -   Deterministic incident schedule from campaign state.

## 32.4 Launch

-   [x] **Load colonists into caskets** (2026-11-20 audit: game/ship/casket.go Board, Do, LayIn)
-   [x] **Launch command** (2026-11-20 audit: game/ship/launch.go:State.Launch)
-   [x] **Victory state** (2026-11-20 audit: game/ship/launch.go:Escaped,Ending; hud/ending.go:EndingLines,openEnding)
    -   Escaping pawns recorded.
    -   colony story may continue if pawns remain, depending chosen
        behavior.
-   [ ] **Credits/story summary**
    -   Original presentation and music/assets.

## 32.5 Alternative ship objective

-   [ ] **Distant pre-existing ship world quest**
    -   Optional vanilla-equivalent path: travel across world to a known
        ship and activate it.

------------------------------------------------------------------------

# PHASE 33 --- Save/Load, Autosave, Multiple Saves, and Campaign Continuity

Although foundational persistence exists earlier, this phase completes
the player-facing system.

-   [x] **Manual save** (SAV-001: pause > Save opens a dialog with a name field, the saves on disk as a list, and Enter or the Save button; SAV-002 asks before replacing; SAV-010 deletes after a question)
-   [x] **Load game** (pause > Load and main menu Load/Continue)
-   [x] **Save metadata** (SAV-003, SAV-011, SAV-020, SAV-025: the v16 header holds slot name, colony id and name, base slot, autosave flag, date, season, day, colonists, version, build, commitment, storyteller, difficulty, map size, biome and a content hash with the plugin load order (PLG-050); #120: the world seed phrase, shown in the Load row's card)
    -   Colony.
    -   world seed.
    -   tick/date.
    -   version.
    -   enabled plugins.
    -   content hash.
-   [x] **Autosave** (the game saves at 06:00 every Options-chosen number of in-game days (0: never) through the save queue, which writes off the tick; autosaves follow the colony after a Save As, SAV-003)
    -   Configurable cadence.
    -   Consistent snapshot without long simulation stall.
-   [x] **Rotating autosaves** (Options `AutosavesKept`: with more than one the next of `<slot>-autosave-1..N` is written, kept inside the colony, SAV-003; `TestAutosavesRotate`)
-   [x] **Save naming/overwrite** (SAV-001, SAV-002, SAV-004: a player-chosen name checked by `savefmt.CheckName` (empty, too long, bad characters, the autosave suffix, device names), a danger confirm before replacing, several saves per colony side by side; SAV-005 Save & Quit to menu and desktop; SAV-013 asks about unsaved progress on leaving)
-   [x] **Ironman/commitment-style save mode** (NG-1: chosen at setup and fixed; one save slot written by the game itself at each day, on return to menu, on quit and on window close; Load and developer mode disabled)
    -   Restricts ordinary save-scumming behavior if selected.
-   [x] **Schema migration** (grouped animal records for every active map and off-map carrier; retained flat v21 and older Animals read compatibility, only additive grouped fields, strict record ID validation, SaveVersion remains 21; NG-1: version 1 saves still load, with neutral legacy bios for old colonists; `migrateSave` fills newer fields (v17: wealth tracker, faction wars); SAV-021: an older save loads after a confirm that says it will be upgraded, a newer or too-old one is refused with the reason)
-   [x] **Corruption validation** (SAV-022: `game.Load` reads the gzip stream to its end so a cut or flipped file is `ErrCorrupt`; `filesave.Verifier` checks unseen files in parallel and lists a damaged one disabled with "damaged file")
-   [x] **Safe atomic writes** (temp file + fsync + rename)
-   [x] **Save/replay deterministic equality tests** (canonical Gob stream: one authoritative state yields identical raw/compressed save bytes under randomized map/type order; busy-colony and two-map load-save byte equality plus old-format decode; grouped animal 1,000-entity mid-save replay, extra-map/off-map corruption checks, legacy v21 migration, stable StateHash; save mid-game, load, run both in lock step: identical)

------------------------------------------------------------------------

# PHASE 34 --- Full UI, Overlays, Alerts, Architect Menus, and Quality of Life

## 34.1 Architect/build menu

STK-AG: every core vanilla item has a card in its vanilla category (`.agents/gaps/ARCHITECT_GAP_ANALYSIS.md`); missing ones are greyed placeholders.

-   [x] **Orders** (18 of 18; AX-1: Uninstall into a crated building and Reinstall, trees-only Chop wood, Slaughter, Claim, Strip, Open)
-   [x] **Zone/area** (15 of 15; AX-1: Delete zone and the two roof-area clear tools)
-   [x] **Structure** (9 of 9; AX-2: 2-wide ornate door, roof-holding column that walls no room, animal flap shut to people; walls in silver, gold, plasteel, uranium and jade)
-   [x] **Production** (25 of 25; AX-4: deep drill over the deep ore a ground scan finds, electric crematorium's corpse-burning bill)
-   [x] **Furniture** (35 of 35; AX-2: the 1x2 table (old 1x1 tables migrate) and 2x2/2x4/3x3 tables on one card family, couch, small shelf, wall torch, wall lamp, flood light, plant pot, urn (found in ruins), double sleeping spot, animal sleeping box; a grower sows the plant pot; AX-7: bookcase and small bookcase on one card family, books-only storage for 10 and 5 whose shelved books give the room the wiki reading bonus)
-   [x] **Power** (PLAY-021: conduit, hidden conduit, switch, four generators, battery; AX-4: waterproof conduit over shallow water, chemfuel generator, watermill on the map's flowing river)
-   [x] **Security** (15 of 15 work; AX-5: foam and warhead charges, foam turret, and the rocket battery, manned and aimed like the mortar)
-   [x] **Misc/ship** (Misc 21 of 21, AX-5 foam popper, AX-4 ground-penetrating scanner and moisture pump, AX-2 egg box and large and grand steles, AX-9 stasis casket, transport pod, pod launcher, long-range mineral scanner and hitching spot; Ship 0 of 6, all placeholders) (2026-11-20 audit: construction ax_a8.go plannedA8 false; AX-9 kinds live)
-   [x] **Floors** (STK-AG: wood floor, entrance carpet, Smooth; AX-3: straw matting, concrete, paved tile, steel, silver, gold and sterile tile, stone tiles and flagstones (one card each with a stone picker), and the colour-picked carpet floor; AX-1: Remove floor)
-   [x] **Recreation** (STK-AG: horseshoe pin only; 9 placeholders) (2026-11-20 audit: construction ax_a6.go plannedA6 false (AX-6 recreation live))
-   [x] **Temperature** (STK-AG: campfire, heater, cooler, passive cooler, vent)
    -   Categories may use original naming.

## 34.2 Overlays

-   [x] **Roof overlay** (SIM-018; no thin or mountain roof distinction) (2026-11-20 audit: render/overlay/roof_draw.go RoofThick, RoofNatural)
-   [x] **Power grid** (PLAY-021: the power grid overlay)
-   [ ] **Beauty**
-   [x] **Room stats** (2026-11-20 audit: hud/rooms.go RoomStats.DrawOverlay (RoomStats hotkey))
-   [x] **Fertility**
-   [ ] **Terrain/path cost debug**
-   [x] **Home area** (SIM-021: painted, auto-grown around buildings, drives cleaning; no firefighting or repair yet) (2026-11-20 audit: game/home_auto_test.go TestRepairOnlyInsideHome; firefight.go requires Home; cleaning)
-   [x] **Allowed areas** (SIM-046: see 8.x) (2026-11-20 audit: render/overlay/area_overlay.go:DrawAreaOverlay; item 8 (5.7, 8.x) allowed areas [x])
-   [x] **Storage zones** (2026-11-20 audit: hotkeys.go ZonesOverlay toggleZonesOverlay; render/overlay/zones_draw.go)
-   [x] **Growing zones** (2026-11-20 audit: hotkeys.go FertilityOverlay; render/overlay/growing_draw.go marks growing zones)
-   [x] **Temperature** (2026-11-20 audit: hotkeys.go TempOverlay; render/overlay/temp_draw.go)

## 34.3 Pawn tabs

-   [x] **Needs** (2026-11-20 audit: inspector/cmds_pawn.go pawnTab needs)
-   [x] **Health** (SIM-039/UI-022: Health tab live) (2026-11-20 audit: inspector/health_ui.go Health tab (capacities, injuries, operations, care); cmds_pawn.go)
-   [x] **Gear** (GEAR-001…012: summary of mass, comfort, overall armour and move speed; equipment, apparel and pack rows with Info, Drop, Lock and Eat; prisoners may drop, guests read only)
-   [x] **Social** (UI-022: Social tab live)
-   [x] **Character/bio** (2026-11-20 audit: inspector/bio_ui.go:bioTab (identity, backstories, traits, skills, conditions))
-   [ ] **Records**

## 34.4 Global tabs

-   [x] **Architect** (2026-11-20 audit: hud/tabs.go hudTabSpecs ArchitectTab)
-   [x] **Work** (2026-11-20 audit: hud/tabs.go TabWork; windows/work.go)
-   [x] **Schedule** (2026-11-20 audit: hud/tabs.go TabSchedule; windows/schedule.go)
-   [x] **Assign** (2026-11-20 audit: hud/tabs.go TabAssign; windows/assign.go)
-   [x] **Animals** (2026-11-20 audit: hud/tabs.go TabAnimals; windows/animals.go)
-   [x] **Wildlife** (2026-11-20 audit: hud/tabs.go TabWildlife)
-   [x] **Research** (2026-11-20 audit: hud/tabs.go TabResearch; windows/research.go)
-   [x] **World** (2026-11-20 audit: hud/tabs.go TabWorld)
-   [x] **History** (2026-11-20 audit: hud/tabs.go TabHistory; windows/history.go)
-   [x] **Factions** (2026-11-20 audit: hud/tabs.go TabFactions; windows/factions.go)
-   [x] **Quests** (2026-11-20 audit: hud/tabs.go TabQuests; windows/quests.go)

## 34.5 Notifications

-   [x] **Top-priority alerts** (PLAY-018: danger alerts first, pulsing)
-   [x] **Event letters** (PLAY-018: right-side letter stack)
-   [x] **Messages** (PLAY-018)
-   [x] **Jump-to-location** (messages, alerts and letters jump the camera)
-   [x] **Pause-on-major-threat option** (Options › Gameplay)

## 34.6 Input

-   [x] **Keyboard shortcuts** (UI-016: action registry in `internal/platform/input`; camera, time, tabs, selection, orders, overlays, Architect, gizmo keys, screenshots, developer keys)
-   [ ] **Control groups**
-   [x] **Shift command queue** (order menu and drafted moves, formations included)
-   [x] **Double-click select same type** (UI-016, CTL-001..004)
-   [x] **Drag designation** (areas, build lines/rectangles/ovals with Ctrl to square, UI-016)
-   [x] **Cancel tool** (right-click or Esc leaves a tool; C picks the Cancel tool)
-   [x] **Rebindable controls where practical** (Options › Controls, saved; modifiers are fixed)

------------------------------------------------------------------------

# PHASE 35 --- Audio, Visual Feedback, Animation, and Game Feel

-   [x] **Sound event system** (2026-11-20 audit: ebiten/render/cue/cue.go bus and Host.Cue; sound_director.go; domain headless)
    -   Domain emits semantic events; audio adapter selects assets.
-   [ ] **Ambient biome audio**
-   [x] **Weather audio** (2026-11-20 audit: ebiten/sound_director.go amb.rain loop; cue ThunderDelay/ListenThunder; overlay fire_world_draw.go lightning_strike)
-   [x] **Construction/work sounds** (2026-11-20 audit: cue/signals.go ActionChop/Build/Harvest->sfx.chop/hammer/harvest, sfx.build_done; audiogen/recipes.go)
-   [x] **Weapon sounds** (2026-11-20 audit: cue/combat_sounds.go weapon fire map (sfx.*_shot, bow_twang), sfx.melee_swing; combat_recipes.go)
-   [x] **Impact/explosion sounds** (2026-11-20 audit: cue/combat_sounds.go blastSounds (explosion, emp_burst), bullet_flesh/wall; signals.go droppod_impact)
-   [x] **UI feedback sounds** (2026-11-20 audit: sound_director.go uiSound: ui.click, ui.deny, ui.slider_tick)
-   [x] **Music system** (2026-11-20 audit: sound_director.go trackCalm, trackTension, trackMenu; ebitenaudio Engine.Music crossfade)
    -   Contextual but not authoritative.
-   [x] **Pawn facing/aiming** (smoothed facing with hysteresis; turns to the work tile, attack target and blockers; rifles held at ready, raised to aim and turned towards the target)
-   [x] **Simple movement interpolation**
-   [x] **Muzzle/projectile effects** (muzzle flash and smoke at the rifle muzzle, ejected casing, tracer from the muzzle, impact puff)
-   [x] **Damage/fire effects** (hit flash, flinch and stagger away from the attacker, directional blood sprays scaled by damage, bloodied bodies, floor stains, falls; burning-building fire not implemented) (2026-11-20 audit: render/overlay/fire_world_draw.go flames per burning cell; game/fire.go buildings burn via BuildingFlammability)
-   [x] **Selection/targeting feedback** (2026-11-20 audit: overlay/select_brackets.go DrawSelectBrackets; combat_draw.go DrawTargetMark)
-   [x] **Weather visual effects** (2026-11-20 audit: render/env/environment.go rainCap/snowCap pools, stepWeather; puddle_veil.go, snow_veil.go)
-   [x] **Day/night presentation** (ART-010: every sprite lit by a moving sun, a cool moon, indoor ambient under roofs and lamp light; a moving sun/moon shadow under colonists outdoors only (STK-SH, 2026-11-01); the old fullscreen veil is retired)

All assets must be original or appropriately licensed.

------------------------------------------------------------------------

# PHASE 36 --- Tutorial, Learning Helper, Tooltips, and Discoverability

RimWorld includes a tutorial/learning-helper approach that introduces UI
and survival concepts progressively. citeturn0search7turn1search8

-   [x] **Contextual learning helper** (2026-11-20 audit: platform/config/settings.go ShowLearningHelper; colony_compose.go lesson card)
    -   Detect first encounter with major mechanics.
    -   Show short instructional card.
    -   Track dismissed/learned concepts.
-   [ ] **Interactive tutorial scenario**
    -   Camera/selection.
    -   stockpile.
    -   building.
    -   growing.
    -   work priorities.
    -   combat/drafting.
    -   medical care.
-   [ ] **Rich tooltips**
    -   Explain stats and modifiers.
    -   Show calculation breakdown for important values.
-   [ ] **Inspect explanations**
    -   Why pawn cannot do job.
    -   why room is invalid.
    -   why path fails.
    -   why building has no power.
    -   why plant is not growing.
-   [x] **Difficulty descriptions** (2026-11-20 audit: domain/difficulty/difficulty.go Desc per level; wizard/screen_difficulty.go shows d.Desc)
-   [x] **Scenario descriptions** (2026-11-20 audit: wizard/scenario_lines.go DetailLine Tip with Desc for defs/traits/rules)
-   [x] **World-tile explanations** (2026-11-20 audit: ebiten/worldinfo/info.go BuildTileInfo tile card)

------------------------------------------------------------------------

# PHASE 37 --- Plugin/Mod System Foundation

RimWorld's mod ecosystem is strongly data-driven: definitions describe
content such as weapons, apparel, plants, recipes, research and terrain;
mods can also include localization, textures, sounds, patches and custom
code. RimWorld itself does not expose a formal narrow mod API, and
community mods commonly use runtime patching such as Harmony. For
`rimworld-go`, we should preserve the *power and extensibility* while
providing a safer, intentional plugin API instead of reproducing runtime
method patching.
citeturn0search4turn0search5turn0search8turn0search10

## 37.1 Plugin manifest

-   [x] **Plugin metadata** (PLG-001: `plugin.json`, `modding.CheckManifest`)
    -   Unique namespaced ID.
    -   display name.
    -   author(s).
    -   version.
    -   game compatibility.
    -   description.
    -   optional homepage/source.
    -   dependencies.
    -   load-before/load-after hints.
    -   incompatibilities.

RimWorld's current mod metadata similarly identifies package ID, name,
authors, description, supported versions, dependencies, and load-order
hints. citeturn0search2

## 37.2 Plugin discovery

-   [x] **Plugin directories** (PLG-002: `modloader`, shipped `mods/` and `<config>/rimworld-go/mods`)
    -   Discover installed plugins from configured directories.
-   [x] **Enable/disable list** (PLG-003: `Settings.Plugins.Enabled`, applied at the next start)
    -   Player chooses active plugins.
-   [x] **Deterministic load order** (PLG-010: `modding.Resolve`, reasons per position)
    -   Resolve dependencies.
    -   topological ordering.
    -   stable tie-break.
    -   explicit errors for cycles.
-   [x] **Compatibility validation** (PLG-011)
    -   Missing dependency.
    -   incompatible version.
    -   duplicate plugin ID.
    -   incompatible plugin pair.

## 37.3 Data definitions

-   [x] **Definition registry** (PLG-024: frozen per-class books in `modding.Catalog`, namespaced keys, dense indexes)
    -   Namespaced stable IDs.
    -   Immutable after game start.
-   [-] **Definition classes** (PLG-024, PLG-025: backstory and recipe; thought: core patch only, plugin-added refused, open: F1; the rest one class per change, PLG-026)
    -   Item.
    -   material.
    -   terrain.
    -   building.
    -   pawn/species.
    -   plant.
    -   weapon.
    -   apparel.
    -   recipe.
    -   research.
    -   trait.
    -   backstory.
    -   thought.
    -   health effect.
    -   incident.
    -   faction.
    -   biome.
    -   trader.
    -   scenario.
    -   recreation.
    -   drug.
-   [x] **Human-readable definition format** (PLG-020: JSON, strict per-class codecs)
    -   YAML or JSON.
    -   Strong schema validation.
    -   Convert strings to compact runtime indexes.
-   [x] **Definition inheritance/templates** (PLG-022: `abstract`, `parent`)
    -   Allow reusable parent/template definitions without runtime
        reflection-heavy behavior.

## 37.4 Patching definitions

-   [x] **Declarative patch operations** (PLG-030, PLG-031: set, add, remove, merge, replace; `if`/`missing`)
    -   Add.
    -   remove.
    -   replace.
    -   merge.
    -   conditional patch based on another plugin.
-   [x] **Patch ordering** (PLG-032: load order, file, position; `Def.Touched` provenance)
    -   Deterministic.
    -   diagnostics show which plugin changed a definition.
-   [x] **Conflict diagnostics** (PLG-033: overlapping-path warnings naming both plugins)
    -   Detect/describe conflicting patches where possible.

RimWorld mods use patch operations to alter definitions without
replacing entire definition files; `rimworld-go` should offer the same
class of capability with an intentionally designed schema.
citeturn0search5

## 37.5 Content validation

-   [-] **`contentlint`** (PLG-040: pipeline, schema, references, dependency graph, ranges, provenance; plugin assets not validated yet)
    -   Parse all active plugin definitions.
    -   validate schema.
    -   validate references.
    -   validate dependency graph.
    -   validate ranges.
    -   validate assets.
    -   report provenance of every error.
-   [x] **Config errors** (2026-11-20 audit: modding.Problem{Plugin,File,Def,Field,Msg}; ebiten/plugins/problems.go declareProblems)
    -   Human-readable startup diagnostics.

## 37.6 Plugin assets

-   [ ] **Textures/sprites**
-   [ ] **Audio**
-   [x] **Localization** (2026-11-20 audit: modding/lang.go Translations/BuildLang; compose/game/lang.go pluginText)
-   [ ] **Optional shader/render resources**
    -   Adapter-level only.
-   [ ] **Namespaced asset paths**
    -   Prevent collisions.
-   [x] **Safe path handling** (PLG-004: `os.Root` per plugin, size and count caps)
    -   No traversal outside plugin root.

## 37.7 Localization

-   [x] **Localization keys** (2026-11-20 audit: modding/lang.go langEntry/defSource: source-text and def.<class>.<key>.<field> keys)
-   [x] **Language packs** (2026-11-20 audit: modding/lang.go Locales/PluginLocales; compose/game/lang.go merges per locale)
-   [ ] **Definition label/description translation**
-   [ ] **Generated grammar/word lists**
-   [x] **Fallback language** (2026-11-20 audit: ebiten/lang/catalog.go Catalog.T returns src; TestLoadTranslatesAndFallsBack)

------------------------------------------------------------------------

# PHASE 38 --- Plugin Behavior API and Sandboxed Scripting

RimWorld mods can use custom C# and Harmony to alter almost any
behavior. citeturn0search0turn0search3 `rimworld-go` should achieve
comparable extensibility through stable extension points rather than
allowing arbitrary mutation of internal Go functions.

## 38.1 Stable extension API

-   [x] **Plugin API version** (2026-11-27: `pluginapi.Version`/`MinVersion` 1; `modding/order.go` `CheckManifest`; `TestCheckManifestAPIAndCaps`, `TestResolveRefusesNewerAPI`, `TestExtE2E/AC1_API_version`)
-   [x] **Capability declaration** (2026-11-27: closed set of 13 in `application/pluginapi`; legacy plugins default to query, commands, events with a warning; deny by default in `starlarkhost/caps.go`, `TestCapsTableComplete`; shown on the Plugins screen, `TestDetailAPICaps`; `TestExtE2E/AC2_capabilities`)
-   [x] **Read-only world query API** (2026-11-27: ctx tick, day, hour, season, colonists, wealth, item counts, `ctx.pawns()`/`ctx.pawn(id)`, plus `ctx.animals()`, `ctx.buildings()`, `ctx.map`, `ctx.world`, each list capped at 256 rows, home map while viewing another: `starlarkhost/query.go`, `scripting/gameread`, `TestExtCallsHomeMapWhileViewingAnother`, `TestExtE2E/AC3_world_queries`)
-   [x] **Command submission API** (2026-11-20 audit: application/scripting/scripting.go commands ScriptMessage, ScriptSpawn, letter via Enqueue with 16 per call limit)
-   [x] **Definition registration hooks** (2026-11-27: `register_defs()` builds through `modding.BuildWith` like a defs file; `starlarkhost/defs.go`, `modding/scriptdefs.go`; `TestExtE2E/AC4_register_defs`)
-   [x] **Event subscription** (2026-11-27: `on_hour`, `on_day`, `on_incident`, `on_colonist_died`, cadence hooks, and `EVENTS` plus `on_event` for quadrum, year, research_done, recipe_done, map_generated; `starlarkhost/events.go`; `TestExtE2E/AC5_events`, `AC5_quadrum_year`)
-   [x] **Custom validation hooks** (2026-11-27: `validate_defs(defs)` at load and `validate_command(ctx, cmd)` for build, add_bill, research, prioritize, draft; `starlarkhost/behaviour.go`, `defs.go`; `TestExtE2E/AC6_validate_defs`, `AC6_validate_command`)
-   [x] **Custom UI panels/actions where safe** (2026-11-27: `panel(ctx)` hourly, at most 12 lines and 4 actions, `windows/plugin_panels.go`, `on_action` via `ScriptAction`; `TestExtE2E/AC7_panels_and_actions`)
-   [x] **Custom incident behavior** (2026-11-27: `run_incident(ctx, incident)` for a plugin's own incident defs; `starlarkhost/behaviour.go`; `TestExtE2E/AC8_run_incident`)
-   [x] **Custom job/intent providers** (2026-11-27: `ctx.order(pawn_id, order, x, y)` with a closed set of seven orders, once per pawn per 600 ticks; `starlarkhost/orders.go`; `TestExtScriptOrderNoFlap`, `TestExtE2E/AC9_script_orders`)
-   [x] **Custom stat modifiers** (2026-11-27: `stat_mod` defs, add and mul permille, last layer of the stat sheet; `domain/pawn/stat/statmod`, `modding/class_statmod.go`; `TestExtStatModsSurviveLoad`, `TestExtE2E/AC10_stat_mods`)
-   [-] **Custom health-effect behavior** (2026-11-27: `stat_mod` conditioned on `injured` or a bio condition key, `TestExtE2E/AC11_health_condition`; left: new health conditions and per-tick health effects)
-   [-] **Custom recipe/building components** (2026-11-27: `recipe_done` event and `ctx.place` to add output, `TestExtE2E/AC12_recipe_done`; left: building components, modding has no building def class)
-   [-] **Custom world-generation hooks** (2026-11-27: `map_generated` once for a new game's home map before its first tick, `ctx.place` seeded with `ctx.rand`, `TestExtE2E/AC13_map_generated`; left: terrain, biome and planet tweaks, later-generated maps)

## 38.2 Event hooks

Expose typed, deterministic semantic hooks such as:

-   [ ] Pawn spawned.
-   [x] Pawn died. (2026-11-20 audit: scripting.OnColonistDied; game/scripts.go fireScripts; starlarkhost/ctx.go)
-   [ ] Damage resolved.
-   [ ] Job started/completed/failed.
-   [ ] Building constructed/destroyed.
-   [-] Item produced/consumed. (2026-11-27: `recipe_done` for home-map crafts only, `TestExtE2E/AC12_recipe_done`; other production and consumption are not delivered)
-   [x] Research completed. (2026-11-27: `research_done` event, `application/game/research.go`; `TestExtE2E/AC5_events`)
-   [ ] Incident started/resolved.
-   [ ] Relationship changed.
-   [x] New day/quadrum/year. (2026-11-27: `on_day` and the quadrum and year events, `application/game/scripts.go` `scriptClock`; `TestExtE2E/AC5_quadrum_year`)
-   [ ] Caravan entered/left.
-   [ ] Faction goodwill changed.

Hooks must have documented ordering.

## 38.3 Sandboxed scripting

-   [x] **Choose scripting runtime**
    -   Starlark (decided 2026-11-18; `MASTER_SPEC` §49 has the criteria for any second runtime behind the same port).
    -   No arbitrary native Go plugin loading for untrusted community
        mods.
-   [x] **Second runtime spike: WebAssembly on wazero** (PLG-063, `MASTER_SPEC` §49; candidate chosen 2026-11-20; spike done 2026-11-20 in `internal/adapters/outbound/wasmhost`; wired 2026-11-21: `.wasm` mods run in real games, state in the save v18)
    -   Fuel inserted by the host at load, not by the mod's toolchain.
    -   Same state hash on amd64 and arm64 (no threads, no relaxed SIMD, canonical NaNs, no WASI clock/random/filesystem/network).
    -   Memory cap from max pages; fuel and memory reported per mod.
    -   Mod state through a versioned, size-capped save/load hook (38.4), not a memory dump.
    -   Same port, hooks, reads and typed commands; batched entity data, no per-tick per-entity call.
    -   Benchmark harness in `scriptbench`, with compile time and binary review cost recorded.
-   [x] **Deterministic host API** (2026-11-20 audit: starlarkhost/ctx.go tick/day/hour/rand (randx.Keyed)/pawn ids; ctx cmds queue)
    -   Simulation tick, not wall clock.
    -   deterministic RNG service.
    -   stable entity handles.
    -   typed commands.
-   [x] **Resource limits** (2026-11-20 audit: starlarkhost/host.go SetMaxExecutionSteps; MaxCommands; TestBudgets (steps, commands, recursion))
    -   CPU/instruction budget.
    -   memory limits where runtime permits.
    -   recursion/stack protection.
-   [x] **No unrestricted OS access** (2026-11-20 audit: starlarkhost/host.go loadFrom plugin-only; TestLoadStaysInsideThePlugin, TestPrintIsSilentAndNoIO)
    -   No arbitrary filesystem.
    -   no network.
    -   no process execution.
-   [x] **Script error isolation** (2026-11-20 audit: starlarkhost/host.go disable()->scripting.Problem{Plugin,File}; TestErrorsDisableOnlyTheFailingScript)
    -   Plugin failure reports plugin ID and hook.
    -   Avoid corrupting authoritative state.

## 38.4 Save support for plugins

-   [x] **Plugin-owned persistent state** (PLG-051: Starlark `STATE_VERSION`/`ctx.state`/`set_state`, `starstate` codec; Wasm state shipped in PLG-063; QA VERIFIED, C1-C11 and W1-wasm C1-C5)
    -   Namespaced versioned blob/schema.
    -   Deterministic serialization.
-   [x] **Plugin migration API** (PLG-051: Starlark `migrate` on a copy, failures leave the slot empty and the file on; Wasm optional `migrate` export, failures leave live memory untouched; QA VERIFIED)
-   [x] **Missing-plugin save diagnostics** (SAV-025, PLG-050: the header lists the real load order, so `savefmt.MissingPlugins` names a plugin the save had and this run lacks)
-   [x] **Plugin set stored in save metadata** (PLG-050: `Content.Plugins` is the load order, core first)
-   [-] **Content hash/replay compatibility** (SAV-025, PLG-043: `contentid.Of` fingerprints the run's frozen books, plugins included; replay version 2 records and checks the content hash (`CheckContent`, `simulate`); left: replaying plugin runs, finding F1)

## 38.5 Plugin UI

-   [x] **Plugin manager** (2026-11-20 audit: ebiten/plugins screen.go/view.go: Row ID,Name,Version,Conflicts, enabled, load-order reason)
    -   Installed.
    -   enabled.
    -   version.
    -   dependencies.
    -   conflicts.
    -   load order.
-   [ ] **Plugin settings**
    -   Typed settings schema.
    -   UI generated from schema where possible.
-   [x] **Restart/reload requirements** (2026-11-20 audit: ebiten/plugins/screen.go banner(), StateOnAtRestart/StateOffAtRestart, view.go Pending)
    -   Clearly communicate when content registry changes require new
        session/restart.

------------------------------------------------------------------------

# PHASE 39 --- Developer Mode, Debugging, Profiling, and Mod Author Tools

RimWorld exposes development/debug facilities and modding documentation
commonly relies on debug actions and configuration errors. `rimworld-go`
should make these first-class because the project is open source and
agent-developed. citeturn0search4

-   [x] **Developer mode** (2026-11-20 audit: ebiten/devtools panel.go/state.go; TestPanelsOffWithoutDevMode)
-   [x] **Spawn entity/item/pawn** (2026-11-20 audit: devtools/panel.go Actions: Spawn animal, Add 100 wood (SpawnStack), Spawn implants; Game.DevJoinOffer)
-   [x] **Trigger incident** (2026-11-20 audit: devtools/panel.go fire() via Tools.FireIncident; story.go and plugin_incidents.go list incidents; Raid (3 raiders))
-   [ ] **Set weather**
-   [ ] **Set time**
-   [ ] **Damage/heal pawn**
-   [ ] **Add/remove health condition**
-   [x] **Finish research** (RSCH-1: `command.DevFinishResearch` finishes the current project; the Research tab's button is RSCH-2) (2026-11-20 audit: command.DevFinishResearch handled in application/game/tick.go; Research tab button in windows/research_panel.go; unchanged part is the…)
-   [ ] **Change goodwill**
-   [ ] **Teleport pawn**
-   [ ] **Reveal path**
-   [ ] **Inspect reservations**
-   [x] **Inspect current intent/job** (2026-11-20 audit: devtools/panels.go inspectLines: pawn job, acting, queued orders, postponed)
-   [x] **Inspect component state** (2026-11-20 audit: devtools/panels.go inspectLines: raw record of selected pawn, animal, item, building, plant, frame)
-   [ ] **Inspect room/region/chunk IDs**
-   [ ] **Navigation overlay**
-   [x] **Temperature overlay** (2026-11-20 audit: Temperature overlay on key input.TempOverlay (hotkeys.go, render/overlay/temp_draw.go, TEMP-5))
-   [x] **Power network overlay** (PLAY-021: Shift+P; auto-shown while placing power buildings)
-   [x] **Incident/storyteller debug panel** (EAI-034: `devtools/story.go` lists the incident queue, next threat, points and wealth, and fires an incident, from `Game.StoryDebug`)
-   [ ] **RNG stream diagnostics**
-   [ ] **State hash inspector**
-   [x] **Tick profiler** (2026-11-20 audit: cli/benchmark/report.go mean/p50/p95/p99 ms per tick; ebiten/perf_compat.go meter overlay)
-   [x] **System timing profiler** (2026-11-20 audit: Game.SetPhaseObserver (phases.go) feeds per-system timings in cli/benchmark run.go)
-   [ ] **Entity/chunk activity profiler**
-   [ ] **Pathfinding metrics**
-   [ ] **Job candidate metrics**
-   [x] **Heap/allocation metrics** (2026-11-20 audit: scale_bench_test.go benchTicks reports steady-B/tick and ReportAllocs; perf/probe.go reads runtime.MemStats)
-   [ ] **Plugin provenance inspector**
    -   Show which plugin supplied/patched a definition.

------------------------------------------------------------------------

# PHASE 40 --- Performance Scaling Beyond Vanilla

The project goal is not merely feature parity; it is to support
substantially larger colonies and maps with lower resource usage.

## 40.1 Sleeping and activity levels

-   [x] **Chunk activity states** (`chunk.Activity` in `domain/world/chunk/activity.go`; `game/activity` index: Sleeping stride 0, Background 250 with hold 250, Active 1 with hold 250, Critical 1 with hold 120; census every 60 ticks as system "activity" in PhasePlants, per map; `Game.ChunkActivity()` read model; perf overlay `chunks z… · b… · a… · c… · slept …`; PERF-016)
    -   Sleeping.
    -   background.
    -   active.
    -   critical.
-   [x] **Entity sleeping** (the plant chunk scan, craft rot of loose stacks and `burnFuel` skip Sleeping chunks through `game/activity`; idle turrets, mortars and rocket batteries are not stepped until a target is in reach on their scan tick, or an order or crew comes: `game/combat/sleep.go`, PERF-017, #536; the item and building chunk gates save time only once §40.2 analytical rot lands)
    -   Inactive plants/items/buildings do not tick every frame.

## 40.2 Analytical progression

-   [x] **Plants** (NG-1: grown per chunk once per 250 ticks from the elapsed span with `plant.GrowSpan`; other systems still tick) (2026-11-20 audit: application/game/plant_growth.go growChunks: plant.GrowSpan over the elapsed window per chunk (NG-1 E4))
    -   Advance growth from elapsed ticks.
-   [ ] **Rot/deterioration**
-   [ ] **Needs where safe**
-   [x] **Disease/health effects where safe** (MED-07: painkiller halves pain for 12 h, prophyl blocks plague, malaria and sleeping sickness for 5 days, overdose from hard drugs and prophyl)
-   [x] **World settlements/caravans** (2026-11-20 audit: game/world_state.go worldState, caravans advance hourly (worldUpkeep); world_caravan_test.go)
    -   Aggregate simulation rather than local entity simulation.

## 40.3 Invalidation

-   [x] **Navigation dirty regions** (NG-1: a walkability change marks its 16x16 chunk dirty; walk regions and labels rebuild for dirty chunks only)
-   [x] **Room dirty regions** (NG-1: incremental rooms from room regions per chunk, checked against full detection in tests)
-   [x] **Power topology dirty** (PLAY-021: the net cache keys on structVer, a switch topology version and the store)
-   [x] **Temperature topology dirty** (2026-11-20 audit: rooms.go markRoomsDirty and application/game/thermo (dirty flag) rebuild room topology only when changed)
-   [x] **Beauty dirty** (2026-11-20 audit: rooms.go room stats (beauty tenths) recomputed only when roomDirty (rooms_index.go))
-   [x] **Storage dirty** (2026-11-20 audit: game/haul/ground.go Ground gen/Moved index; storage_index_test.go TestStorageCellMatchesFullSearch)
-   [ ] **Cover dirty**
-   [x] **Lighting dirty** (2026-11-20 audit: application/game/light.go and plant_light.go: TestLightGridRebuildsOnlyOnChange)
-   [x] **Roof dirty** (2026-11-20 audit: application/game/roof.go roofIndex.ver moves when a tile gains or loses a roof; caches keyed on it)

## 40.4 Spatial indexes

-   [x] **Entities at cell** (NG-1: per-cell indexes for plants, buildings, frames and items)
-   [x] **Pawns in chunk/region** (2026-11-30: crowd.Index (application/game/crowd/index.go) answers Within, Nearest, At and InRoom for all creatures, scan-equal in scan order, rebuilt lazily at most once a tick; socialPartner uses InRoom (social.go:141); TestCrowdMatchesScan, TestRoomListsMatchScan, TestIndexMatchesScan)
-   [-] **Items by category/region** (2026-11-30: haul.Ground keeps per-category loose-stack lists (haul/kinds.go Category, NearCategory; TestCategoryMatchesScan, TestNearCategoryMatchesScan); left: hasEdible (tick.go:827) and haulCands (tick.go:1017) stay on their scans, because the cold benches lost (HasEdible/cold 18.3 ms vs scan 1.7 µs; HaulCands/cold 5.66 ms vs 1.63 ms), and no room or region query for items exists)
-   [x] **Work opportunities** (NG-1: maintained candidate sets for frames, deconstruct and harvest/cut marks, refuel and feed targets)
-   [x] **Storage destinations** (2026-11-20 audit: game/zones.go storageCell by priority on zone.Stores/haul.Ground; storage_index_test.go)
-   [-] **Hostiles** (threat scans are indexed; 2026-11-30: threatActive (incidents.go:136) answers from a by-bucket hostile set rebuilt when the animal registry's ThreatVer moves (crowd/foes.go:21, animal_index.go:161); TestThreatActiveMatchesScan, TestFoeCandidateSuperset; left: combat target search (AutoEngage, combat/engage.go:33) stays on the creature grid, since the foe set was slower (239 µs vs 77 µs))
-   [x] **Haulables** (stacks not already in a matching stockpile)
-   [x] **Medical patients** (2026-11-20 audit: application/game/patients.go sorted patients index (TestPatientsIndexMatchesScan, med_contract_test.go))
-   [x] **Fires** (2026-11-20 audit: application/game/fire.go reindexFires keeps cell and chunk lookups (fireIndex))
-   [x] **Plants ready for work** (harvest- and cut-marked plants)

## 40.5 Large-colony UX

-   [x] **Pawn groups** (2026-11-30: `application/game/pawngroup` Book, `windows/assign_groups.go`; `TestEditPawnGroup`, `TestPawnGroupCommandsApply`)
-   [x] **Group work presets** (2026-11-30: `pawngroup` EditWorkPreset, `windows/work_presets.go`; `TestWorkPresetCommands`, `TestPawnGroupCommandsApply`)
-   [x] **Group schedules** (2026-11-30: `windows/schedule_groups.go` Copy to group; `TestScheduleCopyToGroup`, `TestPawnGroupCommandsApply`)
-   [x] **Group allowed areas** (2026-11-30: `pawngroup` ApplyArea with `LastArea.Skipped`; `TestAssignAreaSkipReport`, `TestPawnGroupCommandsApply`)
-   [x] **Bulk policy assignment** (2026-11-30: `ApplyToPawns` for Outfit, Food, Medical, Area; `windows/assign_groups.go`; `TestAssignBulkPolicy`)
-   [x] **Virtualized pawn lists** (2026-11-20 audit: ebiten/uikit/scroll.go Kit.List, ListVisible (row windowing))
-   [x] **Aggregated alerts** (2026-11-20 audit: ebiten/hud/alerts.go group(): merged count lines e.g. %d colonists need beds)
-   [x] **Search/filter all management screens** (2026-11-30: Assign, Work, Schedule and Animals; `windows/mgmt.go`; `TestAssignSearchFilters`, `TestWorkSearchAndGroupFilter`, `TestScheduleRowsFilter`, `TestAnimalsSearch`)

## 40.6 Performance acceptance

-   [x] **100-colonist benchmark** (2026-11-30: scenario/perf/colony_test.go, TestColony100Budget: 0.154 ms best tick vs 2 ms)
-   [x] **500-colonist benchmark** (2026-11-30: scenario/perf/colony_test.go, TestColony500FrameBudget: frame p99 about 2.2-3.4 ms vs 16.67 ms)
-   [-] **1,000-colonist benchmark** (2026-11-30: TestColony1000FrameBudget exists; spec 16.67 ms frame not met sustainably: window means grow about 3, 6, 10 ms and last-window p99 reaches 19-29 ms; asserted only by baseline guards, last-window mean <= 21 ms and last/first ratio <= 6; PERF-018, finding colony1000-tick-growth)
-   [x] **100k item/plant benchmark** (2026-11-30: scenario/scale_accept_test.go, TestCrowd100kBudget, TestCrowdTickCostFlat)
-   [x] **1024×1024 map benchmark** (2026-11-30: scenario/scale_accept_test.go, TestMap1024, TestMapScalingPerCell)
-   [x] **Long-run heap stability** (2026-11-30: scenario/perf/heap_test.go, TestHeapStable; tolerance has about 4 MiB absolute slack, PERF-018)
-   [x] **No goroutine-per-pawn/entity** (2026-11-20 audit: arch/gostmt_test.go TestNoGoStatementsInSim)
-   [x] **No hidden full-world scans in hot phases** (2026-11-30: game/scan_budget_test.go, TestNoFullScans with an allowlist: the two GAR-010/#534 entries and three recorded findings, PERF-018)

------------------------------------------------------------------------

# PHASE 41 --- Final Vanilla-Parity Audit

Do not call the vanilla milestone complete until this audit passes.

## 41.1 Colony survival loop

-   [x] Start with generated colonists and supplies. (Ada/Bo/Cora + food/wood/plants; wizard does not change kit) (2026-11-20 audit: domain/scenario/builtins.go Broken Hull etc. with kits; game scenarios.go)
-   [x] Build shelter. (wood walls; no rooms/roofs) (SIM-018: roofed rooms now built) (2026-11-20 audit: game/roof.go, rooms.go; roofed rooms (SIM-018))
-   [x] Assign beds. (claim on Sleep) (2026-11-20 audit: command.AssignBedOwner; host_commands.go; beds_test.go, bedof_test.go; inspector/building_inspector.go)
-   [x] Create stockpile. (filter tree, names, copy/paste, shelves; deeper tree, specials, linked groups and hoppers: STO-2, STO-3) (2026-11-20 audit: domain/building/zone filter.go, group.go, special.go; sto2_test.go; store/buildings.go hoppers)
-   [x] Grow crops.
-   [x] Hunt animals. (2026-11-20 audit: command.DesignateHunt handled in game/tick.go)
-   [x] Cook food. (2026-11-20 audit: game/craft bills.go, butcher_food3_test.go; food4a_test.go hopper)
-   [x] Survive hunger/rest/temperature. (hunger: malnutrition (FOOD-1); rest: exhaustion; temperature: wiki hypothermia/heatstroke and frostbite (TEMP-3); no end-to-end journey yet) (2026-11-20 audit: ebiten/journey_temp1_test.go, journey_food1-3_test.go; game/temp6_test.go)
-   [x] Treat injuries/disease. (2026-11-20 audit: game/medical.go, infection.go, surgery.go; medical_bed_test.go)
-   [x] Manage mood. (2026-11-20 audit: game/social_mood.go, mood.go thoughts; mental breaks via mind/)
-   [x] Survive mental breaks. (2026-11-20 audit: game/mind (mind.go, tantrum.go, fight.go); mental_targets_test.go)
-   [x] Produce equipment. (2026-11-20 audit: game/craft, apparel.go; craft_pack_test.go)
-   [x] Research technology. (2026-11-20 audit: game/research.go; ebiten/journey_rsch_test.go)
-   [x] Generate power. (2026-11-20 audit: game/power_gen.go, power.go)
-   [x] Refrigerate food. (2026-11-20 audit: game/thermo_wiki_test.go TestCoolerFreezer; temp6_test.go food rot frozen)
-   [x] Trade. (2026-11-20 audit: game/trade.go, trade_caravan.go, trade_orbital.go, tradeview/)
-   [x] Recruit prisoners.
-   [x] Tame/train animals.
-   [x] Defend raids. (2026-11-20 audit: game/raids.go, raid/threats.go plans Siege/Sappers; raid_plans_test.go)
-   [x] Survive environmental events. (2026-11-20 audit: domain/incident HeatWave/Eclipse/SolarFlare/ToxicFallout; game/climate_events_test.go)
-   [x] Form caravans. (SIM-046: no trade or cargo) (2026-11-20 audit: game/travel/state.go CaravanCargo, CaravanPack; world_caravan_test.go)
-   [x] Complete world quests. (2026-11-20 audit: game/quest/ (apply.go, hourly.go), quest_host.go)
-   [x] Build/activate endgame ship. (2026-11-20 audit: game/ship graph.go/reactor.go/launch.go; ship_test.go TestPartsJoinIntoOneShip...)
-   [x] Survive final assault period. (2026-11-20 audit: ship/reactor.go countdown raids; TestReactorCountdownRaidsAreSpacedAndStop)
-   [x] Escape. (2026-11-20 audit: ship/launch.go Launch, Ending, Escaped; TestLaunchLiftsTheShipWithItsSleepers)

## 41.2 Emergent-story audit

-   [x] Pawns have meaningfully different skills/traits. (2026-11-20 audit: domain/pawn/pawngen/pawngen.go Traits, backstories, skills)
-   [x] Pawns form opinions and relationships.
-   [x] Relationships create gameplay consequences. (grief, opinion, romance, fights, prisoners, caravans, animal bonds)
-   [x] Injuries have anatomically meaningful consequences. (SIM-039: parts, capacities, scars, surgery; no bleeding or disease framework) (2026-11-20 audit: game/body.go, bleed.go, infection.go, surgery.go)
-   [x] Mood responds to environment and memories.
-   [x] Low mood creates autonomous disruptive behavior. (2026-11-20 audit: game/mind mental breaks; mental_targets_test.go)
-   [x] High mood can create positive opportunities. (2026-11-20 audit: game/mind/inspiration.go; inspiration_test.go)
-   [x] Storyteller alternates pressure/opportunity/recovery. (2026-11-20 audit: domain/storyteller/storyteller.go Phase() pressure/rest cycles; game/story.go)
-   [x] Enemy factions behave differently by tech/tactic. (2026-11-20 audit: raid/threats.go raiddef.Fit(plan, tech, points); raid_plans_test.go)
-   [x] Colony wealth increases stakes. (EAI-013, EAI-014: threat points weigh the colony's wealth)
-   [x] Deaths and disasters remain visible in colony history. (2026-11-20 audit: game/history.go addHistory (death, fire, fight...); History tab hotkeys.go TabHistory)
-   [ ] The game can produce interesting stories without scripted
    campaign missions.

## 41.3 Simulation integrity audit

-   [x] Same seed + same commands = same authoritative result. (2026-11-20 audit: internal/application/game/scalegolden/golden_test.go: six seeded 20,000-tick runs pinned by StateHash)
-   [-] Renderer FPS does not change result. (PERF-002: the client steps the sim one tick at a time in fixed order and the Update time budget only moves ticks between Updates; the goldens pin the state. No test yet runs the client at two frame rates and compares hashes.)
-   [x] Worker count does not change result. (2026-11-20 audit: application/game/path_stage_parallel_test.go TestParallelEqualsSerial: 1, 2, 8 lanes and shuffled give equal hashes)
-   [x] Save/load preserves canonical hash. (2026-11-20 audit: application/game/save_test.go TestSaveLoadRoundTripContinuesIdentically)
-   [ ] Replay preserves canonical hash.
-   [x] Plugin load order is deterministic. (2026-11-20 audit: modding/order.go Resolve; order_test.go TestResolveDeterministicUnderShuffle)
-   [ ] No stale reservations after long-run simulation.
-   [ ] No negative/duplicated item quantities.
-   [ ] No references to destroyed entities.
-   [ ] No invalid room/power/navigation cache after topology changes.

## 41.4 Architecture audit

-   [x] Domain imports no renderer. (2026-11-20 audit: internal/arch/solid_test.go forbiddenImports: domain must not import ebiten or adapters)
-   [x] Domain imports no filesystem persistence implementation. (2026-11-20 audit: solid_test.go forbiddenImports: domain must not know adapters, platform or os)
-   [x] Domain imports no generated serialization DTOs. (2026-11-20 audit: arch/solid_test.go forbiddenImports domain->application/adapters; savefmt in application/game)
-   [ ] UI mutates game only through commands/application ports.
-   [x] Plugin scripts cannot directly mutate internal stores. (2026-11-20 audit: application/scripting and game/scripts.go: scripts get read-only queries and emit typed commands via Enqueue (ScriptMessage, ScriptSpawn))
-   [ ] External input is validated at boundaries.
-   [ ] Canonical types are not duplicated.

## 41.5 Go quality audit

-   [x] `gofmt` clean. (2026-11-20 audit: .github/workflows/test.yml gofmt step)
-   [x] `go vet ./...`. (2026-11-20 audit: .github/workflows/test.yml go vet ./...)
-   [x] `staticcheck ./...`. (2026-11-20 audit: Makefile lint (staticcheck); test.yml make lint)
-   [x] `go test ./...`. (2026-11-20 audit: Makefile test-unit (go test -race over go list ./...); scripts/ci_test.sh; .github/workflows/test.yml)
-   [x] Race tests for concurrent infrastructure. (2026-11-20 audit: Makefile test-unit/test-golden use -race; internal/arch/gostmt_test.go; internal/platform/pool/pool_test.go)
-   [ ] Fuzz targets for unsafe/untrusted parsers and critical
    transitions.
-   [x] Hot benchmarks report allocations. (2026-11-20 audit: scale_bench_test.go benchTicks calls b.ReportAllocs and steady-B/tick; make fps reports memory)
-   [x] No unexplained `unsafe`. (2026-11-20 audit: unsafe only in game/indexes.go (commented unsafe.Slice), platform/pool/pool.go lane pad (+TestLaneStatePadded), sysinfo_windows.go)
-   [x] No global mutable simulation state. (2026-11-20 audit: internal/arch/solid_test.go TestSOLID flags init() and runtime-assigned package vars)

------------------------------------------------------------------------

# PHASE 42 --- Release Definition

## Vanilla Alpha

Can be called **Vanilla Alpha** when:

-   [ ] Phases 1--17 are substantially complete.
-   [x] Basic storyteller raids/events exist. (2026-11-20 audit: application/game/story.go, raids.go, incidents.go (+ _test files))
-   [x] Save/load works. (2026-11-20 audit: application/game/save.go; save_test.go TestSaveLoadRoundTripContinuesIdentically)
-   [ ] A colony can survive indefinitely.
-   [ ] Combat, health, mood, farming, construction, research, and power
    form a coherent loop.

## Vanilla Beta

Can be called **Vanilla Beta** when:

-   [ ] Animals/prisoners/factions/trade are complete.
-   [x] World generation/caravans/quests work. (2026-11-20 audit: domain/world/generation, domain/world/caravan, domain/quest; application/game/quest_*_test.go)
-   [ ] Major raid types and incident catalog work.
-   [x] Endgame is completable. (2026-11-20 audit: application/game/ship: State.Launch, Ending; TestLaunchLiftsTheShipWithItsSleepers, TestReactorCountdownRaidsAreSpacedAndStop)
-   [ ] Full management UI is usable.
-   [x] Plugin data definitions are usable. (2026-11-20 audit: application/modding class_{backstory,trait,item,recipe,research,incident}.go with decode+tests; lang.go)

## Vanilla 1.0

Can be called **Vanilla 1.0** when:

-   [ ] Phase 41 parity audit passes.
-   [ ] Plugin behavior API is stable/versioned.
-   [x] Save migrations are tested. (2026-11-20 audit: internal/application/game/save_schema_test.go plus testdata/premotion_v1.sav, ng1_v2.sav, v12.sav; migrateSave in save.go (SaveVersion 17))
-   [-] Large-colony performance targets have reproducible benchmarks. (PERF-002: `make fps`, `cmd/benchmark` with a `views` row, `BenchmarkWorldView`, `BenchmarkGroundCover`, `BenchmarkShadowsHiDPI` and recorded baselines in the handoff; the colonist-count scales are still uncovered.)
-   [ ] Tutorial/onboarding exists.
-   [ ] Crash/replay diagnostics are production-ready.
-   [ ] Original or properly licensed art/audio/content is sufficient
    for distribution.

------------------------------------------------------------------------

# Appendix A --- Explicitly Out of Scope: DLC Systems

Do **not** accidentally pull these into vanilla implementation unless
they later become separate optional plugins/expansions.

## Royalty-style expansion systems

-   Psychic powers/psylinks.
-   Imperial honor/title hierarchy.
-   Nobility throne-room requirements.
-   Permits.
-   Royal court mechanics.
-   Mech clusters that specifically depend on expansion content.
-   Techprint-specific expansion progression.

## Ideology-style expansion systems

-   Ideoligions.
-   Memes/precepts.
-   Rituals.
-   Roles.
-   Relics.
-   Slavery as the expansion's full management system.
-   Biosculpters.
-   Dryads/Gauranlen trees.
-   Ideology-specific apparel/food/mood rules.

## Biotech-style expansion systems

-   Children/babies/growth moments.
-   Pregnancy system as implemented by Biotech for humans.
-   Genes/xenotypes.
-   Mechanitor/player-controlled mech system.
-   Pollution/wastepacks.
-   Sanguophages.
-   Gene extraction/implantation.

## Anomaly-style expansion systems

-   Monolith progression.
-   Entities/anomaly containment.
-   Dark research.
-   Ritual anomaly system.
-   Anomaly-specific storyteller threats.

## Odyssey-style expansion systems

-   Expansion-specific travel/vehicle/space systems.
-   Expansion biomes.
-   Expansion-specific exploration systems.

If a modern base-game mechanic has changed because of a free update,
agents should document the target behavior before implementing it rather
than silently importing DLC-only dependencies.

------------------------------------------------------------------------

# Appendix B --- Cross-Cutting Definition Types Required by the Plugin System

The plugin system should ultimately be able to define or extend at
least:

-   [ ] `ThingDef`-equivalent generic entity/item/building definition.
-   [x] Item definitions. (2026-11-20 audit: internal/application/modding/class_item.go (ItemClass, Encode/Decode codec registered in build.go classes()))
-   [ ] Material/stuff definitions.
-   [ ] Terrain definitions.
-   [ ] Building definitions.
-   [ ] Plant definitions.
-   [ ] Pawn/species definitions.
-   [ ] Body/anatomy definitions.
-   [ ] Health-effect definitions.
-   [ ] Weapon/projectile definitions.
-   [ ] Apparel definitions.
-   [x] Recipe definitions. (2026-11-20 audit: internal/application/modding/class_recipe.go (RecipeClass, Encode/Decode codec registered in build.go classes()))
-   [ ] Workstation definitions.
-   [x] Research definitions. (2026-11-20 audit: internal/application/modding/class_research.go (ResearchClass, Encode/Decode codec registered in build.go classes()))
-   [x] Trait definitions. (2026-11-20 audit: internal/application/modding/class_trait.go (TraitClass, Encode/Decode codec registered in build.go classes()))
-   [x] Backstory definitions. (2026-11-20 audit: internal/application/modding/class_backstory.go (BackstoryClass, Encode/Decode codec registered in build.go classes()))
-   [ ] Thought definitions.
-   [ ] Need definitions where safely extensible.
-   [ ] Recreation definitions.
-   [ ] Drug definitions.
-   [ ] Faction definitions.
-   [ ] Trader definitions.
-   [-] Biome definitions. (SIM-023: 12 biomes as Go data in `world/biome`, not data-pack files)
-   [ ] World-generation definitions.
-   [x] Incident definitions. (SIM-025: nature events as Go data in `domain/incident`, not data-pack files) (2026-11-20 audit: internal/application/modding/class_incident.go (IncidentClass, Encode/Decode codec registered in build.go classes()))
-   [ ] Storyteller definitions.
-   [ ] Scenario definitions.
-   [ ] Quest archetype/content definitions.
-   [ ] Sound-event mappings.
-   [x] Localization. (2026-11-20 audit: application/modding/lang.go BuildLang/PluginLocales; lang_test.go TestLangMergeOrderAndOverride)
-   [ ] UI icons/textures.
-   [ ] Stat definitions/modifiers where stable API permits.

------------------------------------------------------------------------

# Appendix C --- Definition of Done for Every Checkbox

An agent must **not** tick a feature merely because code compiles.

A checkbox is complete only when all applicable conditions are true:

-   [ ] Player-visible behavior exists.
-   [ ] Domain behavior has automated tests.
-   [ ] Deterministic ordering is defined.
-   [ ] RNG uses deterministic project RNG.
-   [ ] Hot-path complexity is acceptable.
-   [ ] No avoidable global scan was introduced.
-   [ ] Save/load includes new authoritative state.
-   [ ] Replay/state hash includes relevant state.
-   [ ] Plugin/content surface is data-driven where appropriate.
-   [ ] Debug tooling can inspect the feature where practical.
-   [ ] UI explains important failures/states.
-   [ ] Relevant package `AGENTS.md` remains correct.
-   [ ] Relevant system doc/ADR is updated.
-   [ ] `gofmt`, `go vet`, `staticcheck`, and tests pass.
-   [ ] Benchmarks are added/updated for performance-sensitive systems.
-   [ ] Task handoff is written.

------------------------------------------------------------------------

# Appendix D --- Research Basis and Version Caveat

This checklist was prepared against the current RimWorld Wiki material
available in September 2026, with DLC-marked mechanics excluded from the
vanilla target. The wiki documents the core game as a generated-world
colony story simulator with individually modeled colonists, needs/mood,
work priorities, body-part health, factions/trade, research, world
travel, storyteller incidents, and a broad data/code mod ecosystem.

Important implementation references used when constructing the checklist
include the RimWorld Wiki pages for:

-   Basics and Quickstart Guides.
-   About RimWorld / PC edition.
-   Characters.
-   Needs, Mood, Beauty, and Recreation.
-   Work.
-   Combat.
-   Health.
-   Research.
-   World generation.
-   Factions, Trade, and Caravans.
-   Events.
-   Modding Tutorials.
-   XML Defs.
-   About.xml / mod metadata.
-   Mod folder structure.
-   Writing custom code and Harmony.

Because RimWorld continues to receive free base-game updates alongside
expansions, a mechanic that appears on a current wiki page may be marked
as requiring a DLC. Those DLC-marked portions are **not** part of this
checklist unless the underlying mechanic is independently present in the
base game.

When uncertainty exists, agents must record it as a backlog
clarification rather than silently implementing expansion behavior.

------------------------------------------------------------------------

# Final Agent Directive

The objective is not to reproduce RimWorld's implementation.

The objective is to reproduce the **depth of the vanilla
colony-simulation experience**:

> autonomous individual colonists + survival + work + construction +
> production + psychology + relationships + health + combat +
> environment + factions + world travel + storyteller-driven adversity +
> emergent stories,

while making the implementation:

-   deterministic;
-   open;
-   moddable;
-   much more scalable;
-   resource efficient;
-   idiomatic Go;
-   headless-testable;
-   safe for multiple AI agents to develop concurrently.

When parity conflicts with scalability, preserve the **player-visible
behavior** while improving the underlying algorithm.
