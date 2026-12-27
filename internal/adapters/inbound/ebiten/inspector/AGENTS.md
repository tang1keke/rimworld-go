# internal/adapters/inbound/ebiten/inspector

## Purpose
The selection's inspector: the pane with its tabs (pawn needs, gear, health, social, bio, log; animals, buildings, frames, items, plants, pens, troughs, caskets, groups), the command grid under it, the command producers for every selectable kind, and the marks drawn over what is selected. `Pane` reads the selection and the world through `Shell` and emits typed commands; the root plugs the Architect's tool commands in for an empty selection. Feature package (ARCH-005 wave 5.4, agent A7). The Gear tab's body (rows, buttons, summary, tooltips) lives in the leaf `gear/` behind its own `Host` and `Facts`; `gear_ui.go` here only adapts the pane to them (GEAR-2).

## Owns
- `Pane` (37 methods): tabs, body, layout, draw. Each kind is a type over `*Pane`: `Commands` (26), `Pawn` (19), `Tabs` (32: health, social, bio, log, prisoner, pen, trough), `Animal` (17), `Building` (36), `Thing` (11), each `struct{*Pane}`.
- `Producers map[selection.Kind]Producer{Pane, Commands}`: `New` fills the six inspector kinds; the root adds `selection.None` (the Architect's tools) and `selection.Zone`.
- `Run` and `Options` are closures; `Chip` and `Producer` are its small value types.
- `Shell` = `Sizer + Commands + World + PawnSel + Widgets + Host + Peers + Labels`.
- `Host` (8 methods, plus `Dispatcher` and `Hinter`): `Env`, `Layout`, `Pick`, `Click`, `Selection`, `Hostiles`, and others.
- `Peers` (8): the Architect's areas, move mode, buildability, research locks. `Labels` (8): text and portrait helpers. `Sim` (7 read methods: `OrdersAt`, `Health`, `Social`, `Prisoner`, `Bio`, `Dossier`, `PlantGrowth`).
- `CardHost`: what the pane asks about the colonist card (`CardHUD`, `CardBody`, `CardBadge`, `CardStats`). With the card on, the pane's head buttons are `pane.head.*` and are not focusable, so Tab keeps opening the Architect.
- `bedPrisonReader` (in `building_inspector.go`): one method, `BedForPrisoners`.

## Depends on
- Layers: `render/env`, `render/overlay`, `render/sprite`, `render/world`.
- Leaves: `art`, `dossier/sheet` (`DrugLine`), `gfx`, `hudlayout`, `ids`, `ports`, `uikit`.
- `selection`: the selection model and kinds. Stated as fact: the inspector imports `selection`.
- `application/game` read models; domain value types (`ai/work`, `building/construction`, `economy/item`, `pawn/body`, `pawn/look`, `pawn/medcare`, `pawn/prisoner`, `pawn/skill`, `sim/clock`, `sim/command`, `sim/entity`, `world/plant`); `platform/input`.
- Stdlib `reflect`; `pkg/mathx` (`Abs`).

## Must not depend on
- Other feature packages: `hud`, `architect`, `windows`, `orders`, `dialogs`, `learn`, `devtools`, `perf`, `options`, `wizard`, `mainmenu`.
- Map-side selection code: `handleMapMouse`, box select and the group marks stay in the root.

## Contracts
- `New(sh Shell) *Pane` and the kind types; `Producers` is the lookup from `selection.Kind` to the producer that builds commands for it.
- Every action is a `command.Command` through `ports.Commands`; the simulation is reached through `Sim` (reads) and `ports.Commands` (writes).
- A power device's pane has a Reconnect button (`PowerReconnectCmdID`, `cmds_power.go`, PWR-4): it sends `command.ReconnectPower` and is disabled with a reason from `BuildingView` (`HasLink`, `PowerNet`, `PowerRelink`).

## Invariants
- Guard limits: `Pane` 37, `Building` 36 and `Tabs` 32 methods (all <= 40).
- Power warnings are marked (`TestPowerWarningLinesAreMarked`); pen food verdicts are deterministic (`TestPenFoodVerdict`).

## Hot paths
- The pane reads its read models each frame and draws them. Not benchmarked.

## Tests
- 26 source files, 6 test files, 26 `Test*` functions (`TestBillsBodyNotesAnEmptyBench`, `TestPowerWarningLinesAreMarked`, `TestFmtTarget`, `TestPenFoodVerdict`).
- Coverage 11.1 % (ARCH-005 row); the inspector runs mainly through the root journey tests.

## Notes
- The largest package by lines: 7,318 source lines in 26 files. Split by kind further before adding a seventh tab type.
- Converting shims `healthOption` and `itemVerb` remain for three root tests.
- `selection.Zone` producer (`cmds_zone.go`) stays root until it joins `architect.Zones`.
- Fish tank (FISH): `tank.go`: `tankProducer` wraps the building producer in `New` (no method on `Building`): a Stock picker button (`TankStockBtnID`, `command.SetTankStock`), stock/growth/health lines, the `Fish dying:` trouble line (drawn as a warning) and a Feed bar from `Tank.FeedPct`.
- Group commands (CTL-006..009): `multiselect.go`: `Button.Single` drops a command from a group; ids in `groupSingle` do the same for files whose buttons do not set it. `MergeCommands` merges by key: a merged menu (`Options`, `Button.Menu` opens it on a left click) holds the options every member has, and a pick runs each member's own. `selection.PickID` names the pane's rows. `ToggleForbidGroup` is F on a group. With the Architect open the grid is its tools, so `CommandGridButtons` serves them even with a group selected.
