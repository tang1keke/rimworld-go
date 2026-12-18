# OPS handoffs

Families: CI, DEPS, REL, UPDATE, USAGE, LOG, TOKEN, DOCS, REVIEW, QA, SYS, LIC. Each section condenses one task's handoff; the full original of `<stem>` is `git show 76d605d04:.agents/handoffs/<stem>.md` (a plan: `git show 76d605d04:.agents/handoffs/_plans/<stem>.md`). New sections go at the end, in the format of `.agents/templates/HANDOFF.md`.

## CI-001-race-budget-and-memory
The `-race` suite within CI's time and memory · 2026-11-02 · 7920f11d3
- Changed: `test` and `release` failed on `main` after about 14 min; the failing line was never seen (job logs need auth). Both passed on `7920f11d3` (v0.1.19). Causes reproduced in a throttled Linux replay (`docker run --cpuset-cpus 0-3 --cpus 2.2 --memory 7500m`):
  - Time: `application/game` ran 1042 tests serially (346 s at 4 cores); CI wall time is about suite CPU / 4 on slower cores. Fix: `t.Parallel()` on 1035 `game` tests (skipped: allocation, wall-time and `SetIndexSelfCheck` tests); both workflows use `go test -p 2`; `-race`, the 10-minute timeout and assertions unchanged.
  - Memory: the ebiten root binary peaked at 15.09 GB RSS on a 16 GB runner (no test runs a game loop, so Ebitengine's atlas queue and text cache never drained). Fix: `ebiten/test_main_test.go` `TestMain` empties the atlas queue once a second via `go:linkname` (`TestAtlasQueueDrains` fails if an upgrade renames the variables); `gfx.ForgetFonts` every 256 `testApp`s (by count, so allocation tests never meet an empty cache mid-loop).
  - Heavy layout tests cut: `TestPowerPaneAndGridAtUIScales`, `TestZonePaneAndGridAtUIScales` (one `chromeRects` per layout); `TestJourneyWorldAttackHostileBase`, `TestJourneyWorldDemandLetterAnswers` use `game.DevArrive`/`formCaravan` (`TestJourneyWorldTravelAndReturn` still covers real travel).
- Numbers: ebiten root peak RSS 15.09 GB to 3.65 GB; replay cgroup peak killed at 7.5 GB to 4.2 GB; `game` 404 s, root 379 s; replay total 10m36 FAIL to 11m13 PASS.
- Open: `game` still uses about 570 s CPU (`-p 4` took 567 s, so `-p 2` buys the margin); next candidates `TestViewCacheMatchesFresh` (48 s), `TestPopulationStableTenDays`, left alone to keep coverage. Test step took 15m21 on real CI against `test.yml`'s 25-minute job limit. No HUD change.

## CI-002-tint-shader-race
The tint shader's first draw raced · 2026-11-04 · 604628c61
- Changed: v0.1.24 (c1b25230f) failed `test` and `release`, so it published no archives. Three failures in a row:
  - Race: Ebitengine sets `Shader.uniformDwordCount` on a shader's first draw without a lock; `art.TintShader` is process-wide, so parallel tests' first bakes overlapped (since art tests went parallel 2026-10-28). Fix: `newTintShader` draws one pixel before anyone else can reach it; `TestPrimedTintShaderDrawsFromAnyGoroutine` fails with `DATA RACE` without it. The game bakes on the frame goroutine only, so players never hit it.
  - 604628c61 failed too: `TestUIDrawsThroughCanvas` rejected `drawOneTinted` (raw draw outside `ui_canvas.go`); pushed after running only `art`. The guard now exempts it, as it does `bakeTint`.
  - 2656774a2 failed: `TestHabitsOffKeepTheHash` seed 1 got 0xee2b9d9d5399d8ac, wanted 0xecf8cbfa3ad64226, found via `scripts/ci_test.sh` annotations (publish the failure and slowest binaries, no login needed). Cause: arm64 fuses `x*y+z` into one instruction that rounds differently (Go spec allows it; an explicit conversion stops it); states first differ at tick 25001 in `Weather` `Goal`. The pin from f7631b72a gives the same hash on amd64 and a different one on arm64 (the pin was a Mac value, CI is amd64).
- Decisions: every fused sum in per-tick code is converted (weather, sun, snow, farm, light, difficulty, fire, stain, outdoor light); `go tool objdump` on arm64 lists none left under `internal/application` nor those domain packages (rule and command in GO_BEST_PRACTICES §25). The one pin moved to the amd64 value. `TestWeatherIsTheSameOnEveryArchitecture` pins 240 blocks of weather by bits. After: 16 seeds at 48x40 (60 000 ticks) and 120x120 (20 000), all 64 hashes equal on arm64 and amd64.
- Not the cause: replay kills of the ebiten root and `mapgen/steps/features` came from the VM (7.65 GB, swap full); macOS peak 3.4 GB, below CI-001's 3.65 GB; that replay says nothing about CI's 16 GB runner.
- Open: `WindDir` goes through `math.Sin`, compiled with fused ops on arm64; last bits differ over 240 blocks and it is saved, so a long run pinned on a Mac can miss on CI (fixing it moves every pin). 116 fused lines remain in one-shot generation (`mapgen`, `generation`, `planet`, `pkg/noise*`); sample maps matched but a seed could differ between Mac and Windows. No test enforces absence of fused sums beyond the weather pin and goldens on two architectures. No HUD change.

## CI-003-game-test-time
`application/game` test time under `-race` · 2026-11-06 · 0aea890e4
- Changed (aim: cut summed test time without weakening any test):
  - `0d6286a48`: `checkIndex(g)` counts self-check samples per game (`indexes.checkN`, no atomic); the old shared `atomic.Uint64` cost about 28% of package CPU under `-race`. `haulHost.SelfCheck` keeps `selfCheck()`. Benchmark hashes unchanged.
  - `0322b6959`: `planet.Fork()` shallow copy with its own hop scratch (world tests shared one planet whose `Hops` wrote a scratch buffer, a data race); test games get a fork; `fork_test.go` runs two forks at once.
  - `internal/testkit/deepeq`: `Comparer` giving the same answers as `reflect.DeepEqual`, compiled per type, pointer-free values compared with `==` in chunks; checked against DeepEqual on edge cases, 3000 random trees and chunk boundaries. `TestViewCacheMatchesFresh` uses it and still compares every tick of 1500.
  - Tests stop at their asserted event (same upper bound): `TestGrowZoneSowsGrowsAndHarvests`, `TestFirstPlayableHaulBedEatSleep` (checked every 2000 ticks up to 80000), `TestPhaseWeatherAdvancesDeterministically` (up to 40 blocks). `TestColonistOrder*` play each seed once via `sync.Once`; `SameSeedSameHash` compares two independent runs of seed 1 (6 runs instead of 8). `standingCreatures` builds the carried list once per call.
- Numbers (noisy, load 13 to 22, 12 cores): top-level sum 939.4 s to 551.2 s; leaf sum 1148.1 to 733.2; `TestViewCacheMatchesFresh` 76.7 to 28.3.
- Open: the 350 s target is not met (551 s). Left: `TestPopulationStableTenDays` about 80 s, `TestPackBillSavesMidway` about 63 s, `TestRegionsDoNotChangeState` about 27 s. Production hot spots untouched (need lead approval): `StateHash` gob+gzip save and decode about 22 ms per call under race; `Guard.ThreatTo`/`NearestThreat` copy `animal.State` per raider; `plantAtScan`/`layerBldgAtScan` fallbacks. No HUD change.

## CI-004-ebiten-test-time
The ebiten root's `-race` test time · 2026-11-06 · 2c2fe6b7e
- Changed (tests only): goal 450 s summed top-level time (813 s quiet, 961 s lead's data); reached -29% under equal load, about 580 s scaled; not met.
  - Cause: journeys waited on the simulation by thousands of `App.Update`s at Very fast, and under `-race` one colony Update lays out the HUD for 3 to 7 ms. Also a map opened after the first has no view cache (`game.Game` keeps the flag per map, the renderer turns it on only for the first), so with a building selected each Update rebuilt `World()` (about 0.8 s). The Architect box test re-picked every tool at every size.
  - `journey_ff_test.go`: `ff`, `ffWatch`, `ffUntil` keep the real loop (speed key starts the colony, every Update through `App.Update`, Space stops) and step the simulation on to 60 ticks after an Update that advanced the colony; an Update that ran no tick (threat pause) steps nothing; each loop keeps the tick budget it replaces. `ff` (every 60 ticks) where the state lasts; `ffWatch` (Normal speed, every tick) where a journey samples something passing (HoldPosition, BillsStoreModeAndRadius, MechOpensDoor, AX9 pod loading, which with a 60-tick stride let another colonist take the click).
  - `wizardToColony` `flowFF` fast-forwards the intro-letter wait; `attackedBase` calls `SetViewCache(true)` after `ViewMap`; the Architect box test picks each tool once. BurstFire stops at two shots in one burst.
- Numbers: package pass-sum 1279.7 s to 913.1 s (same load); e.g. CombatRecords 59.8 to 20.1, ForbidBed 55.4 to 10.9, BurstFire 28.0 to 0.5.
- Open (production, would buy the margin): `views` in `mapState` should enable the view cache for every map (then drop the `attackedBase` workaround); `construction.Parse` copies a large `Def` per iteration (via `architect.TooltipLines`); `archToolCommands` and `Cards` rebuilt on every `hud()` call through `CommandCount`; `hudRightClick` recomputes HUD inputs per call (most of `TestHUDRightClickNeverStealsADraftedMove`, 22 s). Left as is: wanderers' 8-hour `Step` (about 8 s each, animal AI), wizard world generation, drawing tests (CropUnits, PanelsStay, ColonyHUDDrawsEveryState).
- Failing on both binaries, owned by other work: `TestJourneyDropPodRaidDefended` (raider stuck on `kidnap goto`, 66 to 130 s per run), `TestGrassSways`, `TestCropSwayPivotsAtRoot`, `TestUITokensMatchPaletteYAML`. No HUD change.

## DEPS-001-libraries-and-rules
Libraries at the edge, and cleaning up what we wrote by hand · 2026-11-03 · 359f99d0f
- Changed: prompted by `usagehttp.NewID` building a UUID by hand; the user asked why, for a map of everything similar, and which rules had to change.
  - GO_BEST_PRACTICES §86: standard library ready to call, then a well-known library, then our own code with the reason written down. Libraries allowed in `cmd`, adapters, platform; `internal/arch` forbids them in domain, application, `pkg` and fails when a `go.mod` module is missing from `THIRD_PARTY_NOTICES.md`. `make licenses` regenerates `third_party/go-modules/` (the release embedded 12 modules with no notice before).
  - Saves: spec now describes what the game does (gob + gzip, one migration per version). `TestSaveSchema` lists all 2,790 saved fields; `TestSaveV12Fixture` pins a v12 save (refresh with `RIMWORLD_UPDATE_SAVE_SCHEMA=1`, `RIMWORLD_UPDATE_SAVE_V12=1`).
  - `internal/platform/atomicfile` (saves, views, settings, scenarios, grown-colony cache, `sfxgen` ledger); `pkg/flatyaml` is the one YAML reader (game and tools); `pkg/mathx` (`Abs`, `Clamp`) and `randx.SplitMix64`/`Mix64` replace 38 `abs`, 4 clamps, about 20 mixers; 10 empty stub packages deleted (the other 23 doc-only packages stay, user decision).
  - CI: `make vuln` and `make lint` run on every push; Go 1.26.10 for 12 reachable stdlib vulnerabilities. 109 lint findings fixed without `//lint:ignore`.
- New deps (pure Go on the Windows no-cgo build, adapters only so no determinism effect, none archived on 2026-11-03): `github.com/google/uuid` v1.6.0 (BSD-3, install IDs from `crypto/rand`; `ValidID` still refuses `urn:uuid:` and braces); `golang.org/x/mod` v0.42.0 (BSD-3, `semver`; tag only becomes text, download URL is a constant); `github.com/cli/browser` v1.3.0 (BSD-2, opens the download page; `OpenURL` in a goroutine, only ever gets constant `pageURL`).
- Decisions: no YAML library; rule set before measuring (at most +20% and +100 ms on boot index); `go.yaml.in/yaml/v3` added 115 ms (79%). Parser lives in `pkg/flatyaml`, not `art` (art imports ebiten, tools don't); parser output byte-identical over 7,236 files, sprite reads 8.6 to 4.6 ms. Own atomic writer because `renameio` exports nothing on Windows; errors merged per caller and views/settings/scenarios now fsync (settings save only on clicks). Duplication proof: 59 helpers and 7 inline forms equal over 200k inputs, no golden re-pinned, `cmd/benchmark` within +-7%. `rendererMix` stays a separate copy in `skills_test.go` (pins legacy looks independently). Left: int32 `abs`/`clamp`, `vegetation.go` generic, inline `if x < 0`.
- Open: a map saved straight from `newMapState` before its first room rebuild loads with a different state hash (`EnterMap` reachability unchecked); `SaveInfo.Day` is `clock / TicksPerDay`, so a new colony reads about day 53; `RIMWORLD_UPDATE_SAVE_FIXTURE` rewrites `ng1_v2.sav` at the current version (should break `TestNG1V2Fixture`, read not run); `TestSaveSchema` can't check `SaveVersion` moved; `Game.invalidateOpinions` deleted as unused (restore with a caller if host-system work resumes); `govulncheck` still reports `x/text` v0.38.0 and `x/image` v0.43.0 (uncalled, fixed in 0.41.0 and 0.45.0); `make licenses` leaves a dropped module's folder; `api/proto/.gitkeep` is an empty placeholder. Real Download click untested (it also sends usage data). No HUD work.

## DOCS-001-readme-screenshots
README with screenshots and clips · 2026-10-19 · f3f44e4c4
- Changed: `README.md` (pitch, hero clip, "See it move" grid, progress gallery of 11 stills, features, run instructions); `docs/screenshots/*.png` 1280x720 from `game -capture`; `docs/clips/*.webp` 800x450, 30 fps, 3 to 5 s, at most 1 MB each, from `game -capture-frames`; `scripts/frames_to_webp.py` (Pillow, fails over `--max-bytes`); Makefile `screenshots` and `clips` targets (frames in gitignored `bin/clips/`).
- Decisions: refresh with `make screenshots clips` (about 5 min, opens a game window per capture, needs python3 + Pillow), then bump "Media updated" in `README.md`. Stills are pixel-reproducible except the soil hover panel (follows the real cursor); clips run 1x real time so sizes vary.
- Open: `-capture-ui hits` never landed a damaging blow, so the combat still uses `combat` with no damage number; in `-scenario medic` Bo never lies in the bed (assign the bed for a better shot); the `defense` still doesn't show the battered wall. No game behaviour or checklist change.

## DOCS-002-readme-media-refresh
README "See it move" media re-captured · 2026-10-26 · 76df7d236
- Changed: media predated the art pass (ART-023..027) and medical overhaul (MED-00..09). Re-captured all 13 `docs/media/*.webp` stills and 18 `docs/clips/*.webp` clips (hero `lategame` included). Three new clips: `medical` (`-scenario bleeding`), `surgery` (peg-leg install beside a powered vitals monitor), `outbreak` (flu letter, alert, bed rest). New dev scenarios `bleeding`, `surgery`, `outbreak` in `cmd/game`; new dev hook `Game.InjureCut` (a bleeding cut, unlike `Injure`'s bruise; `TestInjureCutBleeds`).
- Decisions: lower quality to fit the 1.4 MB cap (chores `--quality 55`, surgery 240 frames at `--quality 45`). README captions updated, "Media updated 2026-10-26", Health bullet describes the medical system. `make media clips` needs Pillow: `PATH=/usr/local/bin:$PATH make media clips`.
- Follow-up (PLAY-024): two more clips, `turret` (`-scenario turret -capture-ui turret`) and `trade` (`-scenario trade -capture-ui trade`, orders the first colonist to "Trade with" the caravan trader; dialog opens about 55 frames in).

## DOCS-003-readme-rework
README that shows the game first · 2026-11-05 · 970b3b796
- Changed: user request 2026-11-05 (README was a wall of text). `README.md` is 84 lines, longest line 167 chars: title, download link (`releases/latest`), hero clip, six feature cards, Start playing, First five minutes, Go deeper, Your data, Credits. Links to new docs and Releases are full URLs because `scripts/package_release.sh` ships the README alone; images stay relative. New `docs/FEATURES.md` (48 bullets, 13 headings), `docs/GALLERY.md` (23 clips, 13 stills), `docs/PLAYING.md`, `docs/DEVELOPING.md`, `docs/PRIVACY.md` (old section word for word). Makefile comments say "gallery" instead of "README". YouTube dropped; no "open source" or "free" wording (no licence file yet).
- Facts checked in code: research projects 75 (`research.go`; `RESEARCH_GAP_ANALYSIS.md` still says 45); traits 41 (slot 0 None; FEATURES says 41); animals 61 (`TestRosterHas65` counts 65 with 4 mechanoids); biomes 12; 59 backstories; 19 difficulty settings; eleven skills; Go 1.26.10 (old README said 1.26.5). The 117 fps figure keeps its conditions (500x500 grown colony, ten minutes, 3x speed, Apple M3 Pro, 1% low 68, 0.7 ms per tick), not re-measured.
- Open: "Generated with ElevenLabs" (animal voices) in FEATURES moved unchanged, a later commit corrects it. Re-record `daycycle`, `shadows`, `rain`, `snow` (raid letter and death messages in the corner during the timelapse; `daycycle` mostly empty field then black; the "A world that moves" card uses `shadows`); `medical` starts with the patient already in bed. No checklist or behaviour change.

## LOG-001-creature-event-log
Creature event log · 2026-10-21 · 01407f161
- Changed: every colonist, raider and animal keeps its last 30 events, recorded inside `Step`, saved (optional `Logs` field), shown as a Log tab for colonists and a Recent list plus Log toggle for animals. Contract: `PawnView.Log` and `AnimalView.Log` are `[]LogLineView{Tick, Day (1-based), Hour, Text}`, newest first. Hooks in combat, tick (eat, sleep, down), defense traps, animals, raids, medical, handling (tame, manhunter), mental, infection, heat.
- Decisions: each entry stores the other party's name as it was then, so lines stay readable after that creature is gone. Exposure logged once per episode, when it becomes serious. Animal and raider logs are deleted with the creature; a colonist's log stays after death.
- Tests: `eventlog_test.go` covers both sides of a bite, hits and misses, trap, downed/died, eat/sleep, taming, the 30-entry cap with order, save/load, cleanup; determinism passes.

## QA-001-player-journeys
Player-journey tests, CI on every push, real-path clicks · 2026-10-27 · fd655deb2
- Changed: keyboard pan died (PERF-002 moved camera smoothing into Draw while `applyCamera` cleared the held direction in the same Update) with 1,600 tests green, because HUD tests clicked via `click(t, a, id)` which called `applyClick` directly and never exercised `App.Update` routing, and nothing ran tests on push. Now:
  - Journeys (`ebiten/journey_*_test.go`) drive a real colony via `fakeInput` into `App.Update` and `App.Draw` on a pinned clock; assert the command that left the client (`onEnqueue`) or the read model. Helpers `newJourney` (paused 24x24, tile (x, y) at screen (64x, 64y+32)), `clickID`, `pick`, `tick`, `until`. 89 journeys, `make test-journeys` about 12 s under `-race`.
  - Guards: `TestJourneysUseTheRealInputPath` rejects handler/dispatcher/renderer calls in journey files; `TestEveryInputActionHasAJourney` fails on a bound input action no journey presses and on a client-emitted command kind no journey asserts, unless the owning file registers `owe(file, kinds, actions)`; a covered debt fails too, so lists only shrink. Re-introducing the dead-WASD clear makes `TestJourneyCameraHeldPanKey` fail.
  - CI: `.github/workflows/test.yml` runs gofmt, vet, `xvfb-run -a go test -race -timeout 10m ./...` on every push to `main` and every PR (cancel-in-progress). Rule in ebiten `AGENTS.md`: a player-facing change ships a `TestJourney…`.
  - `click(t, a, id)` now presses with the real mouse on every screen (`layoutHits`, press and release at the centre); all 548 calls in 66 files; `clickDirect` kept only for `TestDrawPaneStaysInItsRegions`. `holdColony` pauses for the click and restores speed (learn-helper baseline moved along, else the pause reads as "Control time"); menu-screen clicks hold via the window-blur path; `globalColonyP` and `newJourney` pause before their settling frame. Nothing in the product broke under the reroute.
- Fixed while driving: "Tend" was unreachable (a drafted colonist's right-click on a wounded colonist started a formation drag; now yields when `tendOrderAt`; `TestJourneyOrdersEmergencyTend`); Health tab Add/Cancel operation and Story tab storyteller/difficulty bypassed `renderer.enqueue` (now through it).
- Open (recorded, not fixed): the two registered debts are `DesignatePen` (legacy, nothing emits it) and `OpenCasket` (caskets only from vault generation). Not headless-reachable: F10 screenshot write. Not covered: a disabled Work cell, dialog auto-pause beyond trade/comms. `qty.x1000` is bound to Ctrl like `qty.x10` (tooltip and `qtyStep` say Ctrl+Shift; binding list cosmetic); Enter in zone/area rename sends on the following Update; Enter does nothing on the pause overlay; Ctrl-constrained drags take the larger side; HUD right column covers map column 16 at 1280 wide (open map is columns 6..15); `speed.0` toggles pause like Space (intended). `fakeInput.clickAt` has no modifiers (two files carry `clickIDWith`/`clickWith`).

## REL-001-release-workflow
Release builds on tags · 2026-10-21 · 3ec8b2c0a
- Changed: `.github/workflows/release.yml` on a `v*` tag runs vet plus race test on Ubuntu (xvfb), then builds Linux amd64 (cgo plus X11/GL/ALSA headers), Windows amd64 (`CGO_ENABLED=0`, `-H=windowsgui`), macOS universal (cgo arm64 plus amd64, joined with `lipo`), and publishes with `gh release create --generate-notes`; a tag containing `-` is a prerelease; `workflow_dispatch` builds without publishing. `scripts/package_release.sh <bin> <name> <zip|tar.gz>` stages the binary with `assets/generated/{world,ui,audio}`, `assets/metadata`, `assets/palettes`, the menu splash, README and licenses (vendor sprite pack fallback and review PNGs left out). `internal/platform/assetroot` looks in the cwd, then the executable's directory (used by `LocatePack`, `LocateArt`, `LocateMenuSplash`, `LocateAudio`). `cmd/game` `var version = "dev"` set by `-ldflags "-X main.version=<tag>"`, shown on the main menu. `app.loadPack` drops the missing vendor-pack warning when original art loads. AGENTS.md gained the work-on-`main` rule and a Releases section.
- Verified: universal macOS binary packaged (81 MB tar.gz), run from an unrelated cwd. Linux and Windows CI runs not verified locally.
- Open: macOS signing and notarisation, Windows Authenticode (release notes explain the Gatekeeper and SmartScreen workarounds). A new runtime asset directory must be added to `scripts/package_release.sh`.

## REL-002-goreleaser
GoReleaser publishes the release · 2026-11-02 · 7f7282954
- Changed: the user asked for more information on each release. The build matrix stays (binaries need cgo per OS and a macOS universal join); GoReleaser (`builds: skip`) only takes over publishing in `release.yml`. `.goreleaser.yaml` uploads `release-artifacts/*` (gitignored), `checksums.txt`, a changelog grouped by commit type from the previous tag, the old install notes as header, `prerelease: auto`. `scripts/release_details.sh` adds a collapsed section per commit with a body via `--release-footer` (`.Message` holds only the first line). Release job: `fetch-depth: 0`, artifacts merged into one directory, `goreleaser-action@v7` on `~> v2`.
- Verified: `goreleaser check`, `actionlint`, `shellcheck`; dry run in a scratch clone (`use: git`, `--skip=publish`). Upload and `use: github` first run on the next tag.
- Open: `release_details.sh` has no size cap; GitHub limits a release body to about 125k characters, so a very long tag range could fail the publish.

## REVIEW-001-playable-survival
Quality pass on PLAY-001 through SURV-001 · 2026-09-16 · 54a2df3ca
- Changed: headless tests compile and pass. Starvation is no longer skipped during Sleep `Do`; dead pawns release bed claims (`tick.go`, `play_test.go`). Duplicate wave handoffs collapsed to one per survival-plan wave (kept `PLAY-002-eat-sleep-needs`, `PLAY-003-stockpile-haul-architect`, `SURV-001-harvest-starvation`; deleted the duplicates). No public contract, save, art or screen change.
- Decisions: rest at 0 downs (`no bed`) then forced ground sleep; hunger at 0 downs even while sleeping. Starvation applies on the same tick-modulo path during sleep; no wall-clock.
- Open: wave checklist items stay `[-]` with missing notes (no grow-zones, rooms, 1 to 4 work, temperature, mood); no follow-ups in this roadmap.

## SYS-001-save-load
Save and load · 2026-10-06 · e8dc2bcf6
- Changed: `application/game/save.go` writes a gzip stream of two gob values: `SaveInfo` header (version, slot name, in-game date, day, colonists alive) then `saveState` (every authoritative field of `Game`: clock tick, RNG state via `randx.Rand` Marshal/UnmarshalBinary, entity allocator `Peek`/`Resume`, every component store in dense order, blocked grid cells, reservations `Export`/`Import`, every gameplay map, pending commands, messages, room grid and temperatures). Unexported types map to exported DTOs (exposure, order queue, mental breaks). Room stats rebuild on load (`roomDirty`). API `(*Game).Save(w, name)`, `Load(r)`, `ReadSaveInfo(r)`, `(*Game).Info(name)`. `SaveVersion` was 1, no migration yet (later handoffs: v12 and per-version migrations, see DEPS-001).
- Storage `adapters/outbound/filesave`: `Store{Dir}` default `os.UserConfigDir()/rimworld-go/saves`; files `<slot>.rwsave`, slot names sanitised to `[A-Za-z0-9_-]`; atomic temp file plus rename; `List()` newest first with `Err` set for unreadable or wrong-version files.
- UI (`ebiten/saves.go`): `AppConfig.Saves` (`SaveHooks`: Save, List, Load) wired in `cmd/game/main.go`, nil hooks disable the buttons. New colony slot `colony-YYYY-MM-DD-HHMM`. Pause > Save overwrites that slot and resumes with a "saved <slot>" hint. Pause > Load and main menu Load Game list up to 9 rows (slot, date, colonists, file time; broken saves disabled with the reason). Continue loads the newest loadable save. Autosave once per in-game day at 06:00 to `<slot>-autosave`; loading one resumes the base slot name.
- Guarantee: `save_test.go` saves a busy colony, loads it, runs both 15000 ticks in lock step with identical pawns, world and tick; garbage is rejected.
- Open: save-name prompt or overwrite confirmation, deleting saves, rotating autosaves, ironman mode, plugin and content hash metadata.

## TOKEN-001-usage-guards
Usage guards and scorecard · 2026-11-02 · 419c6b5cd
- Changed: agent tooling only, no game code, no HUD. From Spotify's Portal `shunt` article (2026-09-03): hooks get obeyed, advisory rules don't (not Portal or its 350-line rule: full Reads over 350 lines were only 3.8% of tool output). `.claude/settings.json` has the hooks and `CLAUDE_CODE_AUTO_COMPACT_WINDOW=300000`. `.agents/hooks/read_guard.py` denies whole-file Reads over 500 lines and `cat`/`sed -n` printing over 150 lines of repo files (limits add up per command, fails open). `.agents/hooks/agent_model_guard.py` denies a `general-purpose` or untyped spawn with no `model`. `.claude/agents/Explore.md` runs Explore on Haiku, locating code only. `scripts/token_report.py` is the scorecard (`--last`, `--since`) and guard dry-run (`--replay`). Docs: `AI_TOKEN_OPTIMIZATION.md` §32a, `PARALLEL_WORK.md` §5a and §6, one rule in root `AGENTS.md`.
- Decisions: guard narrowed from the plan (every `cat`/`sed -n` view): replay showed 8,300 Bash denials (29%), 71% under 5k chars, where a denial only adds a call; at 150 lines it denies 1,683 (5.8%) and still covers 17.9% of tool output (cost: short shell views skip package `AGENTS.md` loading). No `CLAUDE_CODE_SUBAGENT_MODEL` (an art agent without a model would silently leave Opus; the hook forces a choice). Root `AGENTS.md` rule added because auto mode tells agents to use `cat`/`sed -n`.
- Baseline (400 transcripts, 2026-11-02, 30,995 API calls) and expected: cache reads per call 226k all (expect 180-205k), 464k main (200-300k), 192k subagents (170-185k); Opus share of subagent cache reads 92% (50-65%); `Explore` on Opus 72 agents, 2.9% (0); `sed`+`cat` share of tool output 44% (25-30%); `grep` 17%; `Read` 9.2%; median peak context top 50 workers 417k (300k if compaction reaches subagents); guard denials target under 3% (replay 5.8%). Overall expect 10-20% fewer tokens, about a quarter of cache reads on cheaper models, spend down 20-30% if Sonnet costs about 60% of Opus (assumption, check prices). Watch: rework traced to Sonnet/Haiku, lost detail after compaction, legitimate commands blocked.
- Open: after about a week run `python3 scripts/token_report.py --since 2026-11-03` and fill in Actual. Unverified: whether `CLAUDE_CODE_AUTO_COMPACT_WINDOW` is honoured from project settings or by subagents; agents may move to `head`, `tail`, `awk`. Rollbacks: `READ_GUARD=off`, delete the `env` entry. If justified: lower `bashOutputMaxChars` (12k trims about 6%) and trim oversized package `AGENTS.md` (`combat` 1,827 words, `ebiten` 1,699, target 300-800). Subagents start at about 39k tokens; `syncClaudeAiPlugins: false` in `.claude/settings.local.json` may shrink that, the user's call, not measured.

## UPDATE-001-update-notice
Running version and update notice · 2026-11-03 · fb8caf31b
- Changed: the client shows the running version and tells the player when a newer one can be downloaded. Adapter `adapters/outbound/updatecheck` (`Start` makes one `GET` to GitHub's latest-release endpoint from one goroutine; `Newer` compares versions; stdlib only). Menu: `mainmenu/update_notice.go` (consumer-owned `Updates`, the card, `VersionLine`; `noticeButton` shared with the RAM card, now `declareRAMNotice`). Pause menu: version at the panel's top right, newer one in brackets when known. Root: `AppConfig.Updates`, `noUpdates`, two `menuHost` methods; no new root file, `App` field or method. Startup in `cmd/game/update.go`. README describes the check under "What data the game sends".
- Decisions: GitHub, not the website (`/releases/latest` skips drafts and prereleases; no new server). The browser only opens a constant URL, so nothing from the network reaches `exec`; offered tags must parse as `vX.Y.Z`. The card shows the page's address in case the browser can't open. "Later" lasts until next launch, nothing saved, no settings change. Checked once per launch, no retry. A failed check is silent, like usage data. `mainmenu.Updates` is its own interface because `Host` is at the 8-method limit.
- UI: main menu card on the left, drawn only when a newer release is known; pause menu version line. Journeys `TestJourneyFlowUpdateNotice`, `TestJourneyFlowNoUpdateNoNotice`, `TestJourneyFlowPauseShowsTheVersion`, `TestUpdateNoticeClearsTheRailAndTheRAMCard`.

## USAGE-001-usage-data
Usage data client · 2026-11-03 · 61d0c2cd0
- Changed: asked 2026-11-03 to send player usage data to a Postgres table behind arxdsilva.com; basic data always on, detailed data has an Options switch (`usagedata` row on the Gameplay tab) and defaults on. Adapter `adapters/outbound/usagehttp` (`Tracker` turns activity into events; `sender` is a bounded queue and one goroutine; stdlib only). UI: consumer-owned `ebiten.Usage` and `noUsage` in `app.go`, `AppConfig.Usage`; `App.Update` calls `Frame`; `finishStart` and `optionsSaver.Load` call `reportColony`. `Settings.Telemetry{Advanced, InstallID}`, `SettingsVersion` 7. `cmd/game/usage.go` builds the tracker before `NewApp` (so the App loads the install ID); `main` calls `Close` before `log.Fatal`. Schema `migrations/0001_game_events.sql` in ytwebsite, `gameevents/`. README "What data the game sends": any new event must be added there in the same change.
- Decisions: no new root files, `App` fields or methods (root package at 60 files, `App` at its ceilings), all state in the adapter. `Frame` returns "snapshot due" instead of taking a callback, so the per-update call allocates nothing. Dev builds, captures, the frame-rate probe, `-scenario` and graphics overrides send nothing; `RIMWORLD_USAGE_ENDPOINT` overrides that for local testing. A failed request is silent (user decision, 2026-11-03): no log line, no player-visible sign; events stay queued for the next working attempt; package doesn't import `log` (`TestFailedRequestsAreSilent`).
- Open: no first-launch notice (policy only in the README and the option's tip); revisit if EU players matter, since an install ID is likely personal data under GDPR.

## CI-005-heavy-binaries-serial
CI headroom: heavy test binaries alone, catalog parsed once, journeys skip wasted world work · 2026-11-08 · 1475313b1, 153faecc3, b3707e169, 3c7cce759
- Changed: `scripts/ci_test.sh` runs the ebiten and game test binaries one at a time (`-p 1`, prebuilt with `-exec true`), then the other 270 packages two at a time over a complementary `go list`, so no test is dropped; a binary over 360 s raises a warning annotation. `lang.Load` and `Codes` parse a catalog file once per process, keyed on path, size and mtime. `StateHash` encodes raw gob with no gzip round trip. Journeys build the wizard colony once and `DevArrive` instead of walking caravans (`TestJourneyWorldTravelAndReturn` and `TestJourneyFlowWizardToColony` keep the real walk and wizard); `TestCommandTextStaysInItsCell` reuses each scene across scales.
- Numbers (local `go test -race -cpuprofile`, M2 Max, quiet): ebiten 587 → 384 CPU-s (−35%), wall 176 → 119 s; game 582 → 564 CPU-s (−3%), wall 116 → 117 s.
- Gate: ebiten (≥ 20%) met. Game (≥ 8%) missed: the StateHash saving is offset by the tests this round added (`TestParallelEqualsSerial` alone is about 5 CPU-s, plus the cadence, back-off, pool and path-stage tests). No test or assertion was removed.
- Decisions: no `-run`/`-skip` sharding, which would only split the timeout clock. `TestViewCacheMatchesFresh` left as it was.
- Labels: the commits above and save-a's PERF-010 commits (be3c0d1d8, 1a91eefb6, 329e2b8a8, 236eaf427) say CI-002, which OPS.md already used for the tint shader race; this section is their record. Published history is not rewritten.
- Open: CI green with each heavy binary ≤ 6 min, confirmed only after a requested push.

## REL-003-installers
Installers as the main release files, an app icon, `-version` and `-selfcheck` · 2026-11-09 · 49902c958, 72acbd781, 33bbc6851, b0cc907d3
- Changed: the user asked for installers for the main operating systems as the release's main files. User decisions: unsigned for now (signing steps switch on when secrets exist), free native tools build the installers and GoReleaser OSS (`builds: skip`) publishes them, Linux gets AppImage + .deb + .rpm, the app name stays `rimworld-go`. Per OS the release workflow builds the binary, the portable archive and the installers, smoke-tests each, and uploads: macOS `.app` (ad-hoc signed, `LSMinimumSystemVersion` 13.0, the minos Go 1.27 writes) in a ULFO DMG; Windows Inno Setup per-user `setup.exe` (fixed AppId, go-winres icon and version resource) built on `windows-latest`; Linux AppImage (appimagetool 1.9.1, sha256-pinned), .deb and .rpm (nfpm v2.48.0, `/opt/rimworld-go` plus a `/usr/bin` symlink, desktop entry, hicolor icons) built on Ubuntu 22.04. The GoReleaser header is a per-OS download table, installers first, with the unsigned first-run steps. `workflow_dispatch` builds and smoke-tests as `v0.0.0-dev.N` and publishes nothing.
- Changed: `packaging/assets.txt` is the single packaged-asset list (`package_release.sh` reads it), guarded by `TestPackagedAssetsCoverRuntime` (every constant `assetroot.Find`/`FindParent` lookup must be covered); it replaces RELEASES.md's manual rule. `assetroot` also starts at `<exe>/../Resources` inside a macOS bundle. `-version` and `-selfcheck` (`compose/game.Report`) answer before any log, config dir or window. App icon: an original procedural gold colonist on a charcoal rounded square (`pkg/appicon`, `cmd/iconpack`, `make app-icon`), packaging icons in `packaging/icons/`, window icons in `assets/generated/ui/app_icon/` loaded by `display.LoadIcons` and set with `ebiten.SetWindowIcon`.
- Verified: `make dist-macos` built the DMG; mounted, copied out and run from `/`, `-version` printed the tag and `-selfcheck` found translations, art, splash, sounds and the window icon inside `Contents/Resources/assets`. nfpm deb/rpm listings (layout, modes, Depends). `go vet`, `make lint`, `make arch`, `-race` on the touched packages, `goreleaser check` v2.20.0, actionlint, shellcheck.
- HUD: the window icon (in the title bar, Dock and taskbar); no in-game screen changed.
- Open: the first `workflow_dispatch` run must prove Windows (`package_windows.ps1` was never run locally), the AppImage, the .deb install and `ldd`/glibc (printed in the "Installers (linux)" log). Signing secrets are not set. No project LICENSE for installer and package metadata. `make art-check` could not run here (PIL missing).

## LIC-001-dual-licensing
GPL-3.0-only code, commercial licenses, separate assets license, CLA · 2026-11-18 · branch `licensing`
- Changed: `LICENSE` (GPL-3.0, unmodified from gnu.org, md5 1ebbd3e3…0464), `NOTICE`, `ASSETS-LICENSE.md`, `COMMERCIAL-LICENSING.md`, `CLA.md`, `CONTRIBUTING.md`, the README's License section. Every package ships `LICENSE`, `NOTICE` and `ASSETS-LICENSE.md`; the .deb/.rpm, macOS app and Windows setup name the license and holder (closes REL-003's "no project LICENSE" open item).
- Decisions (user): holder Arthur Rodrigues Xavier da Silva, personally; contact arxdsilva@gmail.com. Fees, royalty and keeping `usagehttp` bind commercial licensees only: GPL-3.0 forbids added restrictions and leaves private changes free. Pricing is per deal (example: no upfront fee, 4% of gross after US$50,000); the contribution discount is per deal. Assets policy A: not GPL, unmodified builds only.
- Decisions: SPDX header (2 lines + blank) on every Go file but `pkg/spritenormals` (MIT port), added by `scripts/spdx_headers.py` and enforced by `TestGoFilesCarryTheLicenseHeader`. The CLA action is pinned by commit (it runs on `pull_request_target` with write access); signatures live on the `cla-signatures` branch, which the bot creates.
- Limits: headers add 3 lines a file: `game` lines 51696 → 52215, `ebiten` enters the budget at 12140 (user's choice; no code changed).
- HUD: none; licensing has no in-game behaviour.
- Open: a lawyer reviews the documents; make `cla` a required status check on main; the commercial term sheet is not written.

## CI-006-flaky-test-audit
Flaky-test audit of every package; root-cause fixes; the scale golden runs under -race in its own job · 2026-11-18 · cb5e5abbb, d53afbf69, 659c5ea45, 3c431e8a0, a3746ef50
- Checked: CI history (42 test.yml and 40 release.yml runs since 2026-10-22, every failed job's annotations), a static scan of every test file, and `-race -shuffle=on` sweeps: 268 packages `-count=3`, the lane-owned ones `-count=10`+ or their lane runs, package game once whole at CI pressure (`GOMAXPROCS=2 -p 1`, 326 s), the ebiten root once whole (125-151 s across runs); 294 packages in all with the new scalegolden and testkit/allocs. Per-package table and findings TFL-001..009: `.agents/gaps/TEST_FLAKINESS_GAP_ANALYSIS.md`.
- Fixed at the root, no threshold or assertion loosened:
  - gfx/aashape allocation check (failed CI 11-09, 11-18): under -race `sync.Pool` drops one Put in four and Ebitengine pools a scratch slice twice per draw, so an averaged `AllocsPerRun` rounded up; each side now takes the fewest allocations of 40 single calls (32/600 failures before, 0/600 after; an extra Painter allocation still fails). Four light/overlay checks had the same cause behind +1/+2 slack and lose the slack.
  - pool (goroutine counts per label), usagehttp (Close proven bounded by an injected timer, no wall clock), filesave delete test (fails in 10 s instead of hanging), globe warm-up, the ebiten atlas drain goroutine (gone), async-save ordering (pinned), fog bound (flooded-cell count), shared test planet (proven read-only).
- Golden: `TestScaleGolden` skipped under -race and nothing ran it otherwise, so its pins went stale at cc8ba7a0d (EAI-014) unnoticed. It moved to `internal/application/game/scalegolden`, runs all 20000 ticks under -race (~10 s local, ~40 s CI) in a `golden` job in test.yml and release.yml (a release needs it), re-pinned once with that cause. `make test` = test-unit + test-golden.
- Not a flake: release run 42669968005 (v0.1.34) failed with its test job green and no build job; the 15 historical 10-minute timeouts ended 2026-11-08 (CI-005).
- Limits: min-of-single-calls hides an intermittent (not per-call) allocation, as the old truncated average did; the globe fix rests on reasoning (never reproduced). `TestDayTickUnderBudget` is wall-clock and opt-in (`RIMWORLD_TIMING=1`).
- Open: the first linux run of the `golden` job is the check that the pins hold on linux/amd64 (amd64 under Rosetta agrees).

## DOCS-004-spec-backlog-issues
Every item left in the specs filed as GitHub issues by priority; v0.1.41 tagged · 2026-11-20 · 5a8f2640f
- Changed: nothing in the tree. 1254 items parsed (two backlog checklists, screens and art specs: `[ ]`/`[-]`/`[!]` boxes; gap-table rows open, partial, blocked or deferred), each checked against the code by 10 read-only agents (loops run `20261121-0243-spec-backlog-to-github-issues-by-priorit`: `manifest.jsonl`, `verify/`, `tools/issues.py`).
- Filed: 258 issues, #7-#264, one per section with a task list (user's choice), labels `priority: P0`..`P3` and `spec-backlog`; #7 is the PLG-063 Wasm wiring (the only P1), then 68 P2 and 189 P3, no P0. Each body holds a hidden `spec-backlog-key`, so `tools/issues.py create` skips what exists.
- Not filed: 427 items already done in code, duplicates, the Definition-of-Done and asset-acceptance checklists (standing review rules), RHUD-479 (excluded by design). Milestone roll-up boxes and the phases 1-17 gate are P3; they close with their chapters.
- Release: v0.1.41 (lightweight, like earlier tags) on 5a8f2640f after test run 44857437062 passed.
- HUD: none; no in-game behaviour changed.
- Boxes: none: this task filed issues only; the stale boxes it found are ticked by DOCS-005.
- Open: tick the 427 stale boxes (the run's `verify/*.jsonl` lists each `done` item with evidence; some rest on file existence only); 62 `unclear` items are filed with "check first".

## DOCS-005-stale-boxes-and-tick-rule
Stale spec boxes ticked; every task now ticks its boxes and names them · 2026-11-20 · 90a9c46a5, 948d0f6cc
- Changed: 400 boxes and gap rows the code already meets are ticked, each with a `(2026-11-20 audit: <evidence>)` note. Of the 427 DOCS-004 called done, 184 had path and symbol evidence a script confirmed by grep; the other 243 got a stricter pass over every sub-bullet: 219 held, 24 were open after all.
- Rule (user 2026-11-20: ticking is standing practice, pushing stays on request): AGENTS.md's checkbox line covers gap rows and the `spec-backlog` issue; `.agents/templates/HANDOFF.md` says how (search backlog, specs and gaps for every item met; tick the issue's task line; `Closes #N` with the last one). `TestLedgersAndIndex` fails a section dated 2026-11-20 or later with no `- Boxes:` line; the line declares, it does not prove.
- Decisions: Definition-of-Done and asset-acceptance boxes stay unticked (standing review rules). Roll-ups are ticked only when all their children are. The PRODUCTION phase-plan table keeps the states it quoted at plan time.
- Limits: AGENTS.md budget 5198 → 5193 bytes.
- Boxes: 400 ticked (features 209, ui 132, screens 37, art 8, gap rows 14) by 948d0f6cc; the 24 still open are on `spec-backlog` issues (11 edited, new #265, #266).
- Open: the audit notes rest on code reading, not on running each feature; a wrong tick is undone by reopening its box and filing it.

## QA-002-ui-visual-checks-filed
Two UI visual-check items added to the Definition of Done and filed · 2026-11-22 · 6e04f7857
- Changed: UI checklist Appendix C gains QA-002 (every declared table column is drawn: pure layout functions plus a per-window test and a meta-test, no pixels) and QA-003 (about eight key screens compared with checked-in references through `-capture -capture-ui` and `render/pixeldiff`, Linux CI only). Filed as #267 (P2) and #268 (P3).
- Decisions: Playwright was considered and rejected: the game draws to one canvas, so it could only click coordinates and compare screenshots, and it would bring a Node toolchain; the journeys (QA-001) already drive the real input path. QA-002 comes first because it caught the DEF 3.1 Damage taken miss at the lowest cost. Unlike the standing Definition-of-Done boxes (DOCS-005), these two are concrete tasks and are ticked when built.
- HUD: none; no in-game behaviour changed.
- Boxes: none ticked; two open boxes added (Appendix C, QA-002 and QA-003) on new `spec-backlog` issues #267 and #268.
- Open: QA-002 (#267), QA-003 (#268).

## CI-007-gosec-baseline
Repo-wide gosec baseline triaged (#275); pinned `make gosec` gates CI at zero · 2026-11-23 · eeacf7852, 6a79b4d21, 0cbd7cf45, 157e6a9a7, 0a0f1a082, 1c2b81c21, 65726adb2, 700fd7f4d, bf90fcd51, ba705d0b1
- Changed: `make gosec` (after `make vuln` in test.yml) runs gosec master 244f1f6 repo-wide with G115 excluded, then again with G115 on the untrusted-input trees: wasmhost, modding, savefmt. It reports nothing. Every `#nosec` must name a rule and a reason (`-nosec-require-*`). Policy: GO_BEST_PRACTICES §66a.
- Dispositions: 146 non-G115 findings were fixed or justified on the same line. Close after write is joined; best-effort Close uses `_ =`; variable paths get `filepath.Clean`. User data and untracked dev output are now created 0o750/0o600. Tracked assets keep their modes. 99 untrusted-input G115 were each checked against a cited guard. 949 → 848 G115 repo-wide; the rest is sim-internal baseline.
- Real fixes: mod backstory books are capped at 65534 entries, so the uint16 IDs no longer wrap and `IDOf` no longer hangs (`TestBackstoryBookCap`). Saved exposure severity is clamped to int32 (`TestSaveExposureClampsOutOfRangeSeverity`). The logfile and profiling Close errors are reported.
- Decisions: pin master because v2.30.0 silently skips the root `game` package (gosec #1828: file lists over ~16 KB split across `go list` calls). The loops pass baseline is the per-file G115 count at the base commit, not statement text.
- Limits: edits are line-neutral (same-line comments); `solid_budget.txt` unchanged; ebiten root 12174/12180 lines. Determinism unchanged: hash inputs, RNG streams and wasm output are byte-identical, goldens pass.
- HUD: none. No player-observable behaviour changed, beyond private modes on newly created user dirs and files.
- Boxes: #275 closed (no checklist, spec or gap row named gosec).
- Open: move the pin to v2.30.1 and upgrade the local tool (#276); domain `backstory.NewBook` wrap and the `IDOf` loop (#277).

## QA-002-table-columns-drawn
Every declared table column is drawn: pure cell layouts, a column test per table window and a guard · 2026-11-24 · 8456d254e
- Changed: 12 table windows place their row cells through one free layout function each, which the header, cell draw and buttons read (one geometry source): Records, Work, Animals Colony, Auto-slaughter, Assign, Bio skills, wizard Pawns skills, Trade, the save list (incl. its Delete column), Factions and both scenario loaders. Each has a column test asserting every declared column gets a cell of width > 0 inside the production window rect at logical 1280x768 and 3840x2160 (`uikit.ColumnScreens`, `uikit.ColumnGaps`); Work, Records, Colony, Auto-slaughter and Bio also have headless draw tests (`gfx.WorldPass` anchors) that fail when a draw leaves its cell.
- Guard: `TestEveryTableWindowHasAColumnTest` (root `columns_guard_test.go`) scans for column sites (a func returning `[]uikit.TableCell`, a `uikit.TableCol` literal, a `Kit.Table` call) and fails on one with no registered test, or whose test does not call `ColumnScreens` and `ColumnGaps`/`TableColumnGaps` in its own body; 24 sites registered, `columnTestTODO()` empty. It cannot see a column list that is neither of those shapes.
- Audit (AC-1): headerless lists are out (History Combat/Threats, Wild animals, Schedule, Social, Health, Quests prefs). No declared column was found undrawn; every pixel is pinned to HEAD by `*KeepTheirAnchors` tests with literals worked from the old code (incl. the Work name cell and colony icon whole-pixel Y).
- Decisions: Animal Colony columns still drop to fit, but only the declared `colonyDrops` ids and only at 1280x768 (K9). "Clear forced" in Assign is a headerless, non-droppable cell. Assign's Drugs/Medical/Food header tooltips now span their header cell instead of a fixed 120 px (the old tip overran neighbours when shrunk). `uikit.ModalLayout` is the old unexported `layout`, exported for tests. `ColumnGaps` stays in `uikit` (shared by six test packages).
- Limits: no `solid_budget.txt` change; ebiten root non-test code untouched; `uikit.Kit` methods unchanged (new code is free functions); windows 30 non-test files.
- HUD/UI: no visible change beyond the tooltip hit area above. Save, determinism, mod impact: none.
- Boxes: UI/UX checklist Appendix C **Every declared table column is drawn** (QA-002) `[x]`; spec-backlog #267 closed on push.
- Open: none.

## CI-002-save-freeze-followup
Detached save capture on the simulation owner · 2026-11-24 · this commit
- Changed: Queue.Save and SaveAs freeze the existing typed saveState and SaveInfo on the caller; the one worker serializes the owned values, canonicalizes Gob, compresses and atomically writes. No save-version or field-schema change. Synchronous save and independent StateHash retain their existing semantics.
- Decisions: selective typed copies of live mutable references, including nested jobs/bills/health, world and extra maps, travelling prisoner raider records, physical quest lots, and accepted mod-state bytes; already-owned exports are reused. Provider reads and save notes stay on the caller. No live Game access, lock across encode, new dependency, or work added to simulation ticks.
- Queue: superseding releases the old pending capture; the worker clears consumed captures and reuses only its own byte buffers, released at Close. Capture errors return directly; encode/canonical/write errors reach Done, preserve the prior file and suppress its failed save's view. Both Delete barriers remain.
- Proof: populated ownership audits, capture-time byte/hash/metadata checks, native mutations during worker serialization, old-save and process-order regressions, including amd64 and arm64 for the tested two-map fixture.
- Limits: root game non-test lines 52634 / 52650; no budget raised. Controlled 500-square save caller median 18.043 -> 2.349 ms before the final rare-path alias correction; +16.7% allocation bytes per completed save, about +2.8 MB per comparable pending snapshot.
- HUD: existing Saving and failure behavior; no new UI.
- Boxes: none: existing non-blocking save indicator and failure checklist entries already checked; this is a latency follow-up, not a new UI or upstream network/server contract.
- Open: none within the verified save-capture scope. .

## LOG-002-core-semantic-event-letters
Stable event letter codes and read models · 2026-11-25 · this commit
- Changed: native raids, pod raids, six diseases and completed research carry stable untranslated event codes and typed fields; legacy letters receive deterministic fallback identity.
- Decisions: preserve original saved letters, notification actions and owner order; rendering reads the isolated letter projection.
- Save/HUD: v21 letter fields and historic reads retained; existing right-side letters and research completion notification remain player-visible.
- Boxes: vanilla **Event letter system**, **Research progress** [x] annotated; no new spec-backlog issue closure claimed.
- Open: none within this semantic letter scope.



## QA-002-core-table-reconciliation
Reconcile QA-002 with Core presentation · 2026-11-26 · this commit
- Changed: retain upstream free cell layouts and column guard. Work uses all twenty native work types plus the name/status cell; name-sort, portrait/status, priority and translated sorted headers share cell geometry. Animals uses the upstream drop/layout contract and active-language Haul progress. Trade uses upstream eight slots with gift-specific headers, exact physical lots, prices and draft actions preserved.
- Decisions: No native, schema, art, budget increase or command-ID change; the Work name anchor test now pins the approved portrait/status layout rather than the obsolete bare text layout.
- Boxes: QA-002 [x] retained from upstream. No change to other deferred UI boxes.
- Open: #36, #55 and roof-risk/territory presentation remain partial.

## CI-002-ENG-010-core-reconciliation
Integrate the upstream benchmark fixture API · 2026-11-26 · this commit
- Changed: adopt upstream ENG-010 colonist-count fixture and simulate hash contracts without replacing either Core implementation or upstream tooling. The grown golden uses DefaultColonists (20), retains the existing seed, map, 5,000 ticks, hash and causal history.
- Decisions: No fresh gameplay tuning, save/schema, command ID, dependency, art, architecture budget or UI change. New CLI/fixture behavior belongs to upstream #286.
- Boxes: existing headless simulation executable and deterministic benchmark runner [x] retained from upstream.
- Open: #36/#55 and roof-risk/territory presentation remain partial.

## CI-002-ENG-011-core-command-reconciliation
Integrate upstream #285/#312 with Core · 2026-11-26 · this commit
- Changed: retain upstream command queue, Tick/Seq envelope, keyed taming draws, replay CLI and live prisoner-break regression; preserve native trade payloads and market restoration before the command phase. Detached snapshots own the pending queue slice and persist its sequence counter; old pending commands restore in their saved order.
- Decisions: both saved command payload and envelope retained, no new save version for additive fields. Keep Core canonical hash normalization plus upstream exclusion of the sequence counter; pending envelopes themselves remain hashed. No new golden pin, weakened assertion, dependencies, assets, UI product or architecture budget change.
- Proof: existing save schema, v12 migration, command order, cross-map, keyed RNG, frozen ownership, replay, market, grown and scale tests pass. New scheduled exact-lot trade freezes the queue, then verifies target-tick execution, restored payload/sequence/counter and equal final state hash. The rare-payload ownership regression mutates live pending storage and submits another command after capture.
- Boxes: preserve upstream 1.3 determinism / command ordering / replay and 19.1 Prisoner state checklist updates .
- Open: #36/#55 and roof-risk/territory presentation remain partial.

## DOCS-006-issue-template
Issue template for every new issue · 2026-11-27 · this commit
- Changed: the repo offers one issue template (`.github/ISSUE_TEMPLATE/issue.md`, blank issues off); `.agents/templates/ISSUE.md` gives agents the title form `<area>: <symptom>`, the eight body sections, one type label (`bug`, `debt`, `flaky`, `spec-gap`, `infra`) and how loops lanes record findings so `loops backlog` files them with that body
- Decisions: one body source (the GitHub template), so humans and agents fill the same sections; lane findings carry the filled template as their `--ref` file, because `loops backlog` builds a finding's body from it and drops a later follow-up with the same title
- Limits: root `AGENTS.md` budget lowered 5189 → 5173 after rewording the new-gap sentence
- Boxes: none: process docs, no checklist, spec or gap row covers issue shape
- Open: the 184 open findings were rewritten to this template by hand (not in this change)

## CI-008-parallel-test-jobs
CI test job split into parallel legs · 2026-11-29 · this commit
- Changed: `test.yml` has a `checks` job (gofmt, vet, lint, vuln, gosec) and a `test` matrix (`game`, `ebiten`, `rest`, `fail-fast: false`, 25 min each); `release.yml` has the same matrix (vet runs in the `rest` leg) and `build` still needs every leg plus `golden`. `scripts/ci_test.sh [game|ebiten|rest|all|<log>]`: `game` and `ebiten` run one heavy binary at `-p 1`, `rest` runs the complementary `go list` at `-p 2`, `all` (the default) keeps the old order; an unknown argument exits 2. Every mode writes the same annotations from its own log.
- Numbers: the cancelled #414 run on a slow runner took ebiten 305 s, game 444 s and the rest over 5.8 min after 1.5 min of prebuild, all in one 25-minute job; a normal runner took 16.5 min for the step (ebiten 203 s, game 285 s, rest about 7.4 min). Each leg now carries one of them.
- Decisions: CI-001 (`-p 2` for the rest, memory) and CI-005 (heavy binaries alone, no `-run` sharding) hold unchanged; the heavy legs skip the `-exec true` prebuild because each builds only its own binary. The package lists are the same as before, so no test is dropped or run twice (game + ebiten + rest + scalegolden = `go list ./...`, 319 packages). Each leg installs its own xvfb and LINUX_DEPS.
- Boxes: none: CI plumbing, no checklist, spec or gap row covers it
- Open: Go test speed stays with #449.

## DOCS-007-issue-priority-and-size
Priority and size rubric for every issue · 2026-11-27 · this commit
- Changed: `.agents/templates/ISSUE.md` gains a Priority table (P0..P3, built on the existing label meanings and MASTER_SPEC §73 milestones) and a Size table (`size: XS`..`XL`); every issue carries type, priority and size labels, and the template's Impact line states both with a reason
- Decisions: priority keeps the four existing labels because `loops backlog` already queues by them (P0 first, unlabelled last); duplicates inherit the oldest issue's priority, loops-harness issues cap at P2 unless they fail every lane; XL means split before work
- Boxes: none: process docs, no checklist, spec or gap row covers triage
- Open: all open issues were labelled to this rubric on GitHub (not in this change)

## DOCS-008-issue-triage-script
Repeatable issue lint and label suggestions · 2026-11-27 · this commit
- Changed: `scripts/issue_triage.py` lints open issues against `ISSUE.md` (L1-L7) and proposes label fixes from fixed rules (R1-R4; `--apply` touches only R1/R3 labels); `issue-triage.yml` adds or clears `needs-triage` on issue events and runs the script's tests on PRs
- Decisions: stdlib only and sorted output so two runs agree; L5-L7 skip issues created before 2026-11-28 unless `loops-finding` (older issues were hand-filed before the template); R2/R4 only propose, closing stays with a human; fixtures carry `subIssues`/`subIssuesOpen` so tests need no network
- Boxes: none: process tooling, no checklist, spec or gap row covers issue triage
- Open: the issues the live lint flags are not fixed in this change

## CI-009-go1275-vuln
main CI red: stdlib vulns fixed in Go 1.27.5, missing license header, stale local pawn intermediates · 2026-12-15 · 466bc912b
- Changed: `go.mod` pins `toolchain go1.27.5`; CI follows it through `go-version-file`. `make vuln` (govulncheck v1.9.0) was failing `checks` on main with GO-2026-7052 (net/http http2), GO-2026-7051 and GO-2026-7049 (net/http), GO-2026-7038 (encoding/json), all reached through `sfxapi.Client.do` and fixed in go1.27.5; it now reports none. README and DEVELOPING ask for Go 1.27.5 or later
- Changed: `internal/domain/animal/animal_roster.go` (75139c81f) gets the SPDX header; its absence failed `TestGoFilesCarryTheLicenseHeader` in the `rest` leg
- Changed: the git-ignored NG-1 pawn intermediates (`art.Intermediate`, globs kept equal to `.gitignore` by `TestIntermediateGlobsMatchGitignore`) are never read by the tests: `art.Index(root, preferFiles)` serves those keys from the atlas pages, and `TestAtlasCoversKeys` and `TestNoOrphanSprites` skip them. A local copy from an older `make art` (12,510 stale keys here) failed those two and `TestIndexCatalogMatchesLoad`; CI never has them. `make art-prune` deletes them (`git clean -fX` on the two pawn dirs)
- Decisions: toolchain bump only; no `require` or `go.sum` change. No HUD, determinism, save or mod impact
- Decisions: the art tests check what CI sees (committed metadata and PNGs only); a forgotten `make atlas` after `make art` is still caught by `make art-check` (`atlasgen -check`)
- Boxes: none: CI upkeep, no checklist, spec or gap row covers the toolchain pin
