# WORLD handoffs

Families: MAP, WG. Each section condenses one task's handoff; the full original of `<stem>` is `git show 76d605d04:.agents/handoffs/<stem>.md` (a plan: `git show 76d605d04:.agents/handoffs/_plans/<stem>.md`). New sections go at the end, in the format of `.agents/templates/HANDOFF.md`.

## MAP-0-contract
Multiple maps, gap analysis and inert contract · 2026-11-02 · 7b7c14956
- Changed: user request (2026-11-02): all four map features (site maps, attacking settlements, founding a second colony, encounter maps), every open map ticking every tick. Plan Part 2; `.agents/gaps/MULTIMAP_GAP_ANALYSIS.md`. `mapState` bundle embedded in `Game` (promotion keeps `g.grid`); `Command.Map` and `MapSet`; kinds appended after `LeaveShip`: `EnterMap`, `AttackSettlement`, `SettleHere`, `AbandonMap`, `CaravanTravel`, `CaravanReform`, `EncounterAnswer`, `SetColonyCap`; pod modes `PodArriveAttackEdge/Centre`, `PodArriveFound`, `PodArriveSpot`. One Step loop over all maps with `primary` and `owns` gating of global tables. `game/maps` skeleton (Atlas, hosts), view types (`MapView`, `Maps`, `ViewMap`, `Colonists`), ports, `Gameplay.MaxColonies`.
- Decisions: ENG-003 approved in the plan (AGENTS.md line pending the user then; MAP-4 wrote it). Trade, visitors, gatherings, the ship and climate events stay on the first colony map; the meeting encounter is deferred (no caravan trading).
- Save: `ExtraMaps`, `SaveVersion` 12 (older binaries refuse v12). A single-map game hashes as before (`TestSaveSingleMapHasNoExtraMaps`); `TestSaveTwoMapsRoundTrip`; mirror tests (`maps_mirror_test.go`) prove a quiet extra map leaves map 0's hash unchanged.
- Limits: `Game` fields 144 to 64, methods 1889 to 1837, lines 53537 to 53328.

## MAP-1-site-maps
Site maps, ticking maps, switching · 2026-11-02 · 7b7c14956
- Changed: `game/maps` `Atlas`/`Meta`, `Open`/`Enter`/`Close`/`Flush`, arrival routing in `caravanArrived` (existing map, mineral site map, friendly visit, empty tile waits), `forget(id)` leak guard (`TestSiteMapOpenStepCloseNoLeak`). Mineral site map: lump placed, 30-day expiry kept (`travel/scanner.go`), raid at day 10 (`TestMineralSiteRaidDayTen`), 24 h pack-up then colonists form a caravan and the map closes; close and job-done need 3 consecutive hourly census results (`TestShouldCloseNoFlap`, `TestJobDoneNoFlap`). Abstract `Mine` replaced.
- UI: renderer scenes (`ebiten/scene.go`) per-map caches; camera sidecar per map (`filesave.ViewFile.Maps`, old sidecars load, extends VIEW-001); `mapnav` leaf (`]` and `[`), colonist bar groups per map and per caravan, `Jump(Spot)`, map-tagged alerts and letters. Journeys `journey_maps_test.go`. Icons `colony_home`, `encounter`, `map_threat`, `site_camp`, `site_ruined`, `status_caravan`.
- Open: per-pawn status marks beyond caravan groups and the status icon unchanged.

## MAP-2-attack-and-pods
Attacking settlements and pod modes · 2026-11-02 · 7b7c14956
- Changed: `mapgen/settlement.go` original compound generator with loot and turrets for industrial factions. `raid.Defend` (`domain/raid/raid.go`, `game/raid/defend.go`): hold, engage within sight, flee at 50 % losses. `AttackSettlement`: -200 goodwill and hostile, +20 from the faction's enemies, defeat after 3 hourly census results, destroyed settlements leave `planet.SettlementTiles()` (`maps.Prune` reapplies after rebuild), "Settlement destroyed" letter, 24 h pack-up; a faction with no base left is defeated. Tests in `maps_settle_test.go` incl. no-flap and same-seed hash.
- Changed: pods Attack edge and centre, Found, Spot, Drop, DropCentre on any open map (`travel/launch.go`, `maps_pods_test.go`); "not in this game" refusal gone. Storyteller target `streamStory` weighted by colony wealth, no draw with one colony, sites and encounters never picked (`TestThreatTargetsColonies`). A caravan attacks hostile bases only (plan 2.6); pods can attack any human base with the -200 rule.
- UI: world view pod range ring and anchored landing menu (`worldview/pods.go`); Visit refused without a settlement; `TestJourneyWorldPodModes`.
- Open (for the user, settled in MAP-4/6): inert settlement turrets; compound doors held open so colonists can walk through.

## MAP-3-founding-and-encounters
Founding, abandoning, caravan speed and encounters · 2026-11-02 · 7b7c14956
- Changed: `SettleHere`/`SettleReason`: refused at the cap or next to a settlement; converts a temporary map or opens a colony (`maps_found_test.go`). Cap = `command.SetColonyCap` (Count), sent at start/load when setting above 1 and on every change, clamped to `maps.ColonyCapLimit` 5, never saved (exception noted in `ebiten/AGENTS.md`); Options Gameplay "Max colonies" 1-5, default 1. `AbandonMap`: carried items lost; abandoning map 0 promotes the next colony (`TestAbandonFirstColony`).
- Changed: caravan speed (MAP-09): `caravan.Advance` over `MoveDifficulty`, 06:00-22:00, mass x2 to x0.5, mounts 1.3-2.0, `TravelEstimate` (`TestCaravanEtaMatchesTravel`); empty caravan about 22 tiles/day; hours use colony clock. Encounters: hourly roll on a named stream, visibility 1 pawn 20 %, 2 pawns 36 %, 2-day cooldown (`TestEncounterCooldownNoFlap`); ambush, manhunter ambush, demand (letters carry Give/Refuse via `LetterView.Demand`, command `EncounterAnswer`); encounter map 100x100 then `CaravanReform` to `ResumeDest`.
- UI: world view (`ebiten/worldview`, F8, full screen; `windows/world*.go` deleted): picking, markers, inspector with a disabled reason on every gizmo, route preview and ETA, pod ring and menu, search, legend, grid; Escape order: targeting, pod menu or spot, selection, close. 14 journeys in `journey_world_test.go` incl. `TestJourneyWorldDemandLetterAnswers` (`game.DevDemand`). Fixes: Enter disabled unless caravan Arrived; Abandon's Cancel no longer clicks through; tile card skips razed bases (`worldinfo.Opts.Live`). Fahrenheit: `units.Temp.Text` converts at sinks (WG-16 done); `SettingsVersion` stays 6. Split stays disabled ("Not yet").
- Open: last-colony abandon wipes colonists, prisoners, items, keeps the empty map and posts a letter, no game-over flow (settled in MAP-4); meeting encounter deferred (no caravan trading).

## MAP-4-endings-turrets-neutral-attacks
The everyone-gone ending, hostile turrets, neutral attacks · 2026-11-02 · d1c8a37b4
- Changed: settles three questions from MAP-2/3 (user decided 2026-11-02, all as recommended; gap rows MAP-13..16). Ending (MAP-14): `AX.EveryoneGone` from `everyoneGone` (`world_stash.go`): no living colonist on a map, road, pod or casket, due to land, or on the ship; prisoners, animals, kidnapped don't count. `hud/ending.go` modal `ending.gone` (Keep watching, Load game, Main menu) with a latch against reopening until colonists return; also fires when everyone dies. The last colony can be abandoned from the world view; confirm warns the game ends.
- Changed: turrets (MAP-13): `Building.Hostile` set by `Settle`; off every grid (`powerCache.hostile`; `Power.Armed` runs `Turrets.Phase` on a map with no defence of ours); aim at colonists and tame animals, defenders safe near the muzzle (`raidersSide`); player can't claim, order, rearm, move, deconstruct or uninstall one (reversed in MAP-6); inspector status line only; drafted colonists can attack one; defeat ignores them, they keep firing after the fall.
- Changed: neutral attacks (MAP-15): caravan inspector refusal gone, matching pods; a non-hostile base asks first (modal `world.attack`). Goodwill (MAP-16): `Faction.Besieged` set by `Lifecycle.Flush`; `Adjust` and `DailyDrift` ignore rises; radio refuses gifts with a reason; a pod gift lands for no goodwill. ENG-003 line in root AGENTS.md now names STK, AX, WG, MAP.
- Tests: `journey_gone_test.go`, `TestEveryoneGone`, `TestHostileTurretDoesNotFlap`, `TestGoodwillCannotRiseDuringAttack`, `TestBesiegedGoodwillCannotRise`; two "attack is refused" assertions dropped (rule changed); no golden moved.
- Open: `worldview.attackGoodwill` copies `maps.attackGoodwill` (no read model carries it); `hud.goneLoadReason` copies `options.CommitLoadReason` (`hud` may not import `options`); a spent settlement turret stays quiet for good (original simplification). Wanderers, hostile visitors, shut doors closed by MAP-5.

## MAP-5-doors-visitors-wanderers
Enemy doors, hostile visitors, new wanderers · 2026-11-02 · 5d760d5bf
- Changed: closes MAP-4 leftovers the vanilla way (rows MAP-17..20; plan `.agents/handoffs/FOOD.md#fish_tank_plan`). Doors (wiki: Door): `Settle` lays doors shut with `Building.Hostile`; `Doors.Shut` lets defenders through; colonists and animals shut out by `colonistGrid` and region `Enemy` flag; a drafted Attack order breaks a door; `orders.Claimable` takes a hostile door once `Raiders.Defending()==0`, turrets stay refused; defenders go out when the compound is hit, held by `defendHold` (no flap).
- Changed: visitors (game behaviour): `visit/turn.go` makes visitors, traders, allies raiders already leaving, each in its own `Over` group (no goodwill lost); they shoot back; trade closes; a guest in bed or being rescued stays until recovered, then leaves hostile; downed stay down. Wanderers (wiki: Endings): `command.NewWanderers` (seeds in `Name`), 8 in-game hours, 7 groups; `AX.WanderersIn/Left/OK/Max/Rules`, `game.WandererPawn`, `game.WandererBio`; walk in on map 0; abandoned colony's map stays, wiped; group size limit = scenario's starting people. Spent turrets (MAP-20): wiki checked, behaviour kept, inspector says "Out of ammo".
- Limits: wanderer picker is a `dialogs` modal, not the wizard page (`dialogs` can't import `wizard`). The Visitors wiki page was unreachable, so MAP-18 rests on game behaviour.
- Open: old saves keep held-open settlement doors; a legacy colony (no setup) gets no new-wanderers option; no enemy mark on a door; a recovering guest of a turned faction still earns +12 goodwill; a caravan has no pack animals to take along. Closed by MAP-6: journey claiming a door after defeat (`TestJourneyClaimAfterTheDefeat`), picker portrait and passion glyphs, arrest and carrying rules (turn itself still has no page).

## MAP-6-deferred-four
The four deferred items, second pass · 2026-11-03 · 86dd23904
- Changed: asked 2026-11-03; rows MAP-21..23 in `.agents/gaps/MULTIMAP_GAP_ANALYSIS.md`; done alone by one lead. Turrets (MAP-21): a settlement's turret is claimable once no defender stands; `Building.OffGrid` keeps it running; `orders.ReasonDefenders`; `combat/turret_fuse.go` gives every turret the wiki fuse (autocannon and slug turret burst, 5.9 tiles, can't be moved); a settlement's turret shoots manhunters.
- Changed: wanderers (MAP-22): `whereEscaped` (saved enum appended after `whereDead`); `everyoneGone` lost its launch special case; `wandererFits` admits a gone colony; ship's screen offers New wanderers first; picker card has portrait and passion glyphs (`dialogs.Host` gained `DrawPortrait`, `Icon`). Visitors (MAP-23): `ArrestRoll` sets goodwill to at most `arrestGoodwill` on reaching a visitor and `visit.notice` turns the rest; `MakePrisoner` lost its `arrested` argument; `visit/carry.go` has leavers carry wounded friends home (`Rec.Fetch`, `Rec.NoCarry` hold the no-flap rule); `visit.Host` groups `Turning` and `Carrying` as `Leaving` to stay at 8.
- Decision to review: MAP-13 recorded the user's "the player can't claim them" (2026-11-02). MAP-21 reverses it because wiki Faction base says they can be claimed once the base is defeated (a line MAP-4 missed). To go back: `orders.Claimable` refuses `b.Hostile && !b.Kind.IsDoor()` and `enemyCommands` returns no button for a turret.
- Limits: `game` lines stay at the ceiling; `fleeSearch` moved to `combat.FleeCell` to pay. No-flap: `TestLeaverGivesUpOnAFriendOutOfReach`, `TestTurretFuseRollsOnce`.
- Open: raiders don't run from a sparking turret and the fuse has no hiss/particle (message and pane line only); a turned visitor walks out alone, wounded friends stay; old saves keep pre-MAP-17 held-open doors and earlier-launched ships keep passengers stashed; legacy colony still no New wanderers (group size and arrival gear unpublished); hostile threshold -50 vs wiki -75 and wiki's "enemies arrive in 4 days" after a base falls noted in the gap doc, not changed.

## WG-0-gap-analysis-and-contract
World generation gap analysis and contract · 2026-11-02 · 1fda9eeed
- Changed: user request (2026-11-02): "fix the globe map before starting a game", mountains drawn on the globe. Gap analysis vs vanilla's Create world and Select starting site: `.agents/gaps/WORLDGEN_GAP_ANALYSIS.md` rows WG-01..18 plus three n/a (DLC) rows (pollution, landmass and mountain sliders, landmarks and tile mutators), target globe look, numbers appendix (wiki or original). Plan `/Users/arxdsilva/.claude/plans/redraw-the-narrators-they-glimmering-lampson.md` (Part 1). Doc corrections: UI/UX 26.1 (seed field is free text), 25.1 (World tab exists), vanilla rainforest/shrubland note points at WG-02.
- Decisions: ENG-003 extended to WG-* and MAP-* by the user's approval of the plan (AGENTS.md line was pending then; MAP-4 wrote it). The plan found three stale evidence lines (WG-01, WG-11, MAP-05); one premise was wrong (no disease constant to replace; see WG-1).
- Open: none at this phase; implementation in WG-1 and WG-2.

## WG-1-planet-v1-and-relief
Planet v1 domain and the globe relief · 2026-11-02 · 1fda9eeed
- Changed: versioning (WG-17): `planet.CurrentVersion = 1`, set by the wizard; every generator change gated on `Version >= 1`, v0 rebuilds as before (`TestV0WorldUnchanged`), `TestPlanetGoldenHashV1` pins v1. Biomes (WG-02): `scoreBiome` wiki thresholds first, original score second (`TestBiomeSharesV1`: shrubland at most 20 %, temperate forest at least 15 %, rainforest at least 6 %). Movement (WG-03): `Planet.MoveDifficulty(tile, day)` from `biome.Def.MoveBase/MoveWinter` plus hills and roads (`TestMoveDifficultyWiki`); wizard's invented formula gone.
- Changed: `biome.Def.Forage/DiseaseMTB/MoveBase/MoveWinter` (`// wiki: Biomes`). WG-05: `biome.DiseaseOdds(b)` scales disease percent in `natureOdds`, temperate forest = 100 %; the plan's "replace today's constant" was wrong (disease was weighted only by difficulty frequency), so any golden rolling a disease can move (lead re-pins; not checked here). Queries: `TimeZone`, `QuadrumTemps`, `NearbyBases`, `Features`, `FeatureAt`, `Find`, `Name`, `RandomLandingFiltered`, `RoadClassOf` (path, dirt, stone, asphalt, highway; ancient network), `HugeRiver` (appended; mapgen width row).
- Changed: relief (WG-01, WG-14): `globe/relief.go`, `frame.go`: per-planet `planetGeom`, corner heights, peaks, faceted lighting, snow caps and bare rock by height, soft borders, `ReliefMax`, shallow band. `mountain_tint` gone from `world.yaml` (palette gains `snow`, `rock`, `shallow`, `shore`, `grid`, `hill_*`, `label*`). NG1 1.2 and ART 18 text updated.
- Decisions: wiki: thresholds, movement bases and hills, forage, disease MTB, winter endpoints, roads x0.5. Original: scoring, winter curve shape, relief scale, snowline (2600 m + 120 m per C), huge-river flow 30, road class placement, feature names.
- Limits: `globe.View` fields 51 to 34; `planet.Planet` 33 to 30. `BenchmarkGlobeFrame` is the gate.
- Open: domain C sentences converted at their sinks (WG-2).

## WG-2-globe-lines-and-landing-ui
Roads, rivers and labels on the globe; landing UI; units · 2026-11-02 · 1fda9eeed
- Changed: `globe/labels.go`: rivers by size (creek 0.6 to huge 2.4, tapered, ending at shore), roads by class (`road_*`), shore stroke, feature labels by zoom band and facing with collision pass (at most 24); `worldinfo.DrawLegend` reads `globe.HillLegend/RoadLegend/RiverLegend`; grid toggle (`land.grid`, `world.grid`). New leaf `ebiten/worldinfo`: `BuildTileInfo` (moved from the wizard) with time zone, disease, forage %, nearby bases, quadrum temperature table; `search.go`, `filter.go`, `legend.go`.
- Changed: landing and Create World: Mode cycle includes Hilliness, Legend, Grid, Search; "Select random site" filter panel (`RandomLandingFiltered`); planet name heads Create World once a world exists; landing title centred clear of the top buttons (`TestLandingTitleClearsTheButtons`). Options step rows write their value beside their own + button (`TestStepValueFollowsItsRow`).
- Decisions: temperature unit (WG-16): `config.Gameplay.TempUnit` (`omitempty`, absent = Celsius); `SettingsVersion` still 6 (the plan's bump to 7 was not made); `ebiten/units` formatter; UI literals swept (wizard, inspector, overlay, hud, architect); domain C sentences converted at sinks by `units.Temp.Text` (`hud/chips.go chipsIn`, wizard tips, trait effects, condition picker).
- Tests: `journey_globe_test.go` (click a tile, view buttons, search, filtered random site, Factions row, world sliders, options unit and colonies), `screen_landing_wg_test.go`, `BenchmarkGlobeFrame`.
- Open: none. World view (F8) has the same search, legend, grid (MAP-3).

## QST-gap-analysis
Quests gap analysis · 2026-11-07 · this commit
- Added `.agents/gaps/QUESTS_GAP_ANALYSIS.md`: 184 rows (QST-001..184) over the model, generator, the 8 Core kinds, rewards and goodwill, sites and world objects, UI, save and determinism, tests and budgets; phases QST-1..4 with their parallel workers. Sources: wiki pages for published numbers; flow and sizes from 41 shots of the reference game (Core only, launched through Steam with a scratch save folder; the user's Config shasums unchanged). Four read-only analysts wrote fragments; the lead merged them, applied the shot corrections and spot-checked 10 code citations (one line number fixed).
- Decisions (lead, under "implement everything under quests"): all 8 Core kinds; three tabs; wanderer stays a choice letter, the pod crash stays an incident, the far ship ending is kept out; ore lump and stash succeed on arrival; 20 decisions in the file's table.
- Key corrections to the plan: five kinds accept themselves; the reward is chosen at accept; failure on a hostile giver is per kind; 5,500 is not a cap; cadence is one offer per 10-day window; quests root in `worldState`; `raid.Defend` exists; there is no replay system; the game package needs the letters and scheduled-incident moves first.
- Pointers: CLEAN_ROOM row QST-*, `.agents/README.md` gaps index, MAIN_UI §31, checklist Phase 29, UIS-041 → QST-138, UIS-066 → QST-139.
- HUD/UI: none (documentation only); the Quests window and tab are QST-3.
- Next: QST-1 step 0 (letters and the scheduled-incident queue move to sub-packages).

## QST-1-quests-contract
Quests contract: domain, root, glue · 2026-11-07 · f1968a3b4 98999185e 3c8d1f954 c7cdaae1c aaea7cd83 961aeb73c 6cb638a7d
- Changed: a setup colony now holds a quests root (`game/quest`, built on first use in `worldState`); one offer per 10-day window from day 6 on landing, fed by the kinds passed to `quest.New` (none yet, so no offers in play until QST-2).
- Changed: commands Accept/Dismiss/Restore/Fulfil/Negotiate/SetRewardPref route to the root; a refused one is said in a world note. `WorldView.Quests` is the read model (memo on `Version()`); a quest letter carries `Quest` id. Difficulty gains "Quest rewards" (0–500 %) and "Quest threats" in the wizard and options (save v15).
- Decisions: domain `internal/domain/quest` is pure (ticks and rolls passed in); every roll draws from `streamQuest`; the root fires timers from a due heap (O(due), `BenchmarkQuestHourly` 10 → 156 ns, 1,000 → 253 ns, 0 allocs). Faction refs in quests are 1 + index; roles take plain indexes.
- Decisions: the quest save lives in `worldSave.Quests` and is nil while the root holds nothing (cadence included), so idle and legacy saves hash unchanged; the v12 fixture pin moved only for the v15 difficulty migration (proved by disabling the step).
- Decisions: letters keep `Join`/`Demand`; the quest UI builds its rows from the quest view by the letter's quest id (QST-156 kept).
- Limits: game package relieved by moving letters (f1968a3b4) and the postponed-work store (961aeb73c); line ceiling now 52,698, files 174; `Game` methods 1,783 and fields 64 unchanged. Root `Quests` at 37 of 40 methods.
- HUD: none yet; the Quests tab, window, letter rows and alert are QST-3.
- Open: QST-2a needs role glue — caravan arrival signal (QST-074), manhunters, condition, ambush, caravan-inclusive points (QST-025/044). QST-2b needs sites: `Place`/`Remove`/`NearTile`, `Meta.Quest`, the populate step, census and map-closed signals (QST-054, 064, 101–109, 117). QST-089 pod generalisation with 2e. QST-005 accept-time requirements per kind.

## QST-2a-quest-kinds-without-sites
Joiner, ore lump, trade request, peace talks; the wanderer letter · 2026-11-07 · 271e4af08 73f18c1aa 5cf2c60ad e3e27c7d4
- Changed: four kinds in `game/quest/kinds` (`All()` registers all eight; stash, refugee, camp and rescue are stubs that never offer until 2b). Joiner: the pawn walks in on accept, a raid, manhunter pack or forced climate event 1-6 h later, then success. Ore lump: the long-range scanner's find becomes a self-accepted 30-day quest (its letter replaces the scanner's); a caravan reaching the tile succeeds. Trade request: deliver normal-or-better, untainted goods by `FulfilRequest` from a caravan on the settlement; the reward goes into the caravan, goodwill +12; the visit is held while the request waits. Peace talks: a hostile, friendly-capable faction; a marker site 6-25 tiles out with a hidden 12-28 day life; a caravan arriving (or `Negotiate`) holds the talks once: `qd.Negotiate` outcome, gift into the caravan, ambush on disaster, 6,000 Social XP flat (`skill.Grant`).
- Changed: glue: `OfferAt`/`Ctx.Tile`; travel `ScannerFound`, `FreeTile`, `Deposit`, `Deliverable`; maps `Quester` (`CaravanArrived`, `HoldsVisit`, `SettlementLost` → `SigSiteLost`/`SigFactionDefeated`), `maps.AmbushCaravan`; quest points count caravans.
- Changed: the wanderer incident posts a 24-hour offer letter (`Letter.Wanderer`/`Until`, `LetterView.Until`); accept walks the person in, dismiss gives colonists `TurnedAwayWanderer`, a lapse costs nothing; an empty colony is restarted at once. Postpone is the letter window's close (decision 4 revised: no re-post).
- Decisions: every held talk succeeds (the outcome is the reward); a defeated host fails talks with `SiteLost`; the disaster ambush ignores the quest-threats toggle; ore lump succeeds on arrival (our scanner site has no map).
- Limits: relief commit 271e4af08 (view types to `tabview`, `tradeview`, `animalview`, `evlog`) and 5cf2c60ad (`factionview`); game lines 52,698 → 52,428, files 174; `Game` unchanged; `maps.Fleet` stays 40 methods, `travel.Host` 8 roles.
- Tests: kind unit tests over shared fakes (`kinds` 91 %); game tests `quest_{joiner,orelump,request,talks}_test.go` (commands, save/load hash); `TestWandererJoins`, `TestWandererLapsedThenTurnedAway`, `TestGrantIgnoresPassion`.
- HUD: the quests appear in `WorldView.Quests` and their letters; the wanderer letter shows through the existing join-offer letter (Accept/Decline). The Quests window, the countdown and the Fulfil/Negotiate buttons are QST-3.
- Open: QST-2b sites (QST-047, 048, 054, 064, 101, 103-111); lang keys from the kinds' Detail lines go to `en.json` in QST-3.

## QST-2b-quest-sites
Site maps for quests; stash, refugee, camp and rescue kinds; ore-site threats · 2026-11-07 · cfa469bb0 55b85c842 a1e672e25 fccd52efb f39216de0 2b8959ff0 6bdcceb32 1a845bb74 7007d2156
- Changed: site contract: `maps.Meta.Quest`/`Request.Quest`; `Quester.SiteAt` (arrival opens the quest's site), `SiteOpened` (`SigSiteOpened` while the new map is current), hourly `SiteCensus` (`SigSiteCensus{Count: Hostiles}`; an active quest holds the pack-up) and `SiteClosed` (`SigMapClosed`). The `quest.Builder` role (`questSite`): `Size`, `Camp` (wraps `mapsSettle.Settle`, returns the defenders laid), `Goods`, `Downed`, `Held`.
- Changed: kinds: stash (forbidden goods at the centre, hostile guards, succeeds when laid); downed refugee (a downed guest, a camp's guards when a human hostile exists, "offer help" is `FulfilRequest`); camp (`mapgen.Camp` at the target's tech, success below half the defenders standing, +8 goodwill, reward pod at home); prisoner rescue (`mapgen.CellCamp`, guards, the "Free <name>" care order through `care.Captives`, the freed pawn joins). `mood.RescuedByColony` (+18, 30 days) for the refugee and the prisoner. `quest.FactionView` gains `Tech` and `Human`; swarms never hold a camp, a stash or a prisoner.
- Changed: mineral sites roll their threat on opening (none, animals or an ambush, `maps/oresite.go`); the day-10 raid counts from the first hour the site is clear (`Meta.Clear`).
- Fixed: `clearSite` kept the derived roof-support bit off cells it cleared, so a site map with a camp did not round trip a save; the reward pod's spot was picked on the site map when the site's census paid it.
- Limits: relief 1a845bb74 (`framestatus`, `sociallog`, `mapview` ground and zone labels, `setupview` helpers) and cfa469bb0; game lines 52,291 → 52,063, files 174; `Game` unchanged; `maps.Fleet` 40 methods; `questHost` 35.
- Tests: kind unit tests (`kinds` human, camp, stash, refugee, rescue); game `quest_{stash,refugee,camp,rescue,oresite}_test.go` with save/load hashes (one tick after laying: rooms and roof support are derived); `TestCampClearedThroughTheGame` asserts the pod falls at home; `care/free_test.go`; `mapgen` cell and camp layout tests.
- HUD: quests and their sites show in `WorldView.Quests` and letters; "Free <name>" shows in the pawn's order menu. The Quests window, world marks and the lang keys the kinds' Detail lines name are QST-3.
- Open: QST-051/056 approach roll; QST-055 hunger and bleed freeze; QST-057 carrying gated by the quest; QST-059 tending on the site; QST-113/114 world mark (QST-3).

## QST-3-quests-ui
Quests tab and window, quest letters and alert, quest sites on the globe · 2026-11-07 · dc856c4c7 e01903454 f8da51635 a4093e880 b8564a8e3 1fd95ab33 0d511c093 a18a8b552
- Changed: the Quests text tab sits between Research and World (F7, UIS-041). The window is a frameless 1010 x 641 panel: a 351 list with Available/Active/Historical tabs, then a 607 detail pane. The list has search and Reward preferences; rows show stars and the time left. The detail has a title, dismiss/restore and timers, then coloured body runs, reward blocks ("Accept for"), links (site, colony) and the giver foot. Historical rows are tinted by outcome (UIS-066, QST-120..139).
- Changed: a pawn reward chip carries a portrait, and its hover card shows name and role, best skill, backstory and age (`PawnPreview.Look/Best/BestLevel`). The Reward preferences dialog is frameless with its own X: one row per faction with emblem, accept-goodwill check, goodwill and relation.
- Changed: a quest letter's tile takes the quest frame role and opens its quest (`ports.ShowQuest`); its footer offers View quest, Accept (single reward) and Close. The alert `quest.expiring` fires for an offer with under a day left. Quest sites are world objects (`quest:<id>`) with the kind's name, faction, time left and Send caravan.
- Decisions: detail text is built from typed args (`quest.Arg`) and never parsed back; the colour runs live in `windows/quests_rich.go` because no rich-text primitive existed. A failed quest posts a caution letter, not a threat letter, because a threat letter auto-pauses (QST-014 kept). The letter heading stays in the body (UIS-073, QST-133 kept).
- Limits: `windows.Labels` at its 8-method cap (`DrawPortrait` went to `Host`, 7); the ebiten root at 60 files, edits only; `hud.Right` trimmed to 40.
- Tests: window tests (`quests_test.go`), journeys for every new command (accept, dismiss, restore, reward pref, fulfil, negotiate, offer help, free prisoner); `-capture-ui quests`; the window is in `TestPanelsStayInTheirPanel`.
- Open: none in the QST rows.

## QST-4-quests-verification
The quest soak and replay checks · 2026-11-07 · 22233a811 91da20fbf d24bb6ea7
- Changed: `command.DevOfferQuest` (Index = kind) offers a quest of one kind through `quest.OfferKind`, routed like the other host commands. It is the hook for journeys, captures and the soak; a refusal posts the usual refused message.
- Decisions: `TestQuestSoak` offers every kind on day 0 and accepts each, then runs 20 days by default. Each day it checks that no quest is stuck past a timer; at the midpoint it checks a save/load hash and that both games run on alike. At the end some quest has ended and no site map is left open. `RIMWORLD_QUEST_SOAK_DAYS=120` runs the two years: it passes under `-race` in 4 min 23 s on this machine (20 days by default, inside CI's budget). The stash replay checks the hash across save and load and two more hours.
- Docs: MAIN_UI §31 now describes the three tabs; the MULTIMAP and RHUD-310 quest notes are updated.

## QST-5-quests-close-out
The last open quest rows: offer help, site threats, reachability, rare rewards · 2026-11-07 · 217687f70 8efcc2d07 0706c6a2d 4c83a614c 5a3e98334 a3e681659 9263053c9 6fe747221 509620cf9 6d3baa2bf 23eec692e
- Changed: "Offer help" is a pawn order (`OrderOfferHelp`, `care/help.go`) on the quest-bound refugee; it joins them through the quest with the +18 rescued thought (QST-057). A refugee's injury leaves no fresh stump, so they never bleed (QST-055).
- Changed: stash and refugee sites roll the ore site's approach threat on top of their guards (`Def.Approach`, QST-051/056). A finished quest site warns of reinforcements; 60 h later the site's foe raids once if ours are still there, and only then does the 24 h pack-up start (QST-017, saved in `maps.Meta`). The world inspector shows "Reinforcements in" beside "Packs up in" (`MapView.Reinforce`).
- Changed: quest site tiles are picked by an overland walk, so each has a caravan route home (QST-059; the scanner's ring is unchanged). A quest reward's pod lands with its own message (`tradePod.Reward`, QST-089). The camp, stash and request pools pay rare goods: spacer gear, implants, nanomed kits, advanced components, schematics (checklist 29.3).
- Decisions: Free and Offer help are care orders read through `care.Captives` (`Held`, `Helpable`, `Helped`, `Freed`); `DevClearHostiles(g, map)` is a free function (no `Game` method) for the Free-prisoner journey. The rescue test's step bound is 160 because the reachable site is farther.
- Limits: relief 509620cf9 (`idindex`, `actionview`, `mapview` buckets, `forage.Rings`); game lines 52,084 → 51,873 and the ceiling lowered to match; files 174; `Game` unchanged.
- Kept out: the far ancient-ship ending site (decision 3, QST-180..184, the ship gap) and the crashed-pod refugee, which is an incident, not a quest (decision 5, QST-175..179).
- Open: none in the QST rows. One follow-up: `SiteRuler` folded into `maps.Quester` once it has room.

## MAP-20-core-settlement-market
Persistent settlement markets and physical caravan trade · 2026-11-25 · this commit
- Changed: deterministic per-settlement stock/restock, actual cargo-backed buy/sell/gift, stable physical lot IDs and live quote revalidation. Trade modal opens at a friendly settlement visit.
- Decisions: actual quantities, location, price, expiry and goodwill checked by native owner; physical quality/material/wear preserved across transfer, carrier loss and save. No generic-only shortcut.
- Save/HUD: typed historical market/cargo migration; real World inspector Trade action, read-only quote and typed command; no mutation from UI.
- Boxes: vanilla **Settlement trade inventory**, **Visit friendly settlement**, **Buy/sell**, **Restocking settlements**, **Gifts** [x]; UI **Trade** [x]; MAIN_UI_SCREENS §§trade/35 wired (Split remains [-]). #11 stock item, #15 visit item, #36 Trade item, #55 Trade slice and #16 restock item implemented.
- Open: #11 territory ownership; #15 turret-fuse audio; #36 other inspector rows; #55 Split; #16 proposed resolution with SIM-071.

## MAP-24-caravan-headless-facts
Native caravan inspector data contract · 2026-11-25 · this commit
- Changed: WorldMap exposes the existing cargo and health plus typed travel state, native road-food milli-days, known flag, native walking speed and difficulty-1 tiles/day, movement/night-rest/demand-hold flags, and member facts keyed by stable identity. Member facts carry actual hunger/band, sampled mood with an explicit known flag, native trait-shifted threshold tier and active break.
- Decisions: do not infer food from physical cargo or evaluate map-local thoughts at an off-map pawn's missing location. An unassigned forming caravan has no fixed speed or food budget. Threshold tier is not a new off-map break simulation. No changes to authority, save schema, RNG or travel cadence.
- HUD: existing UI is preserved; this change supplies the read-only contract without modifying presentation or assets.
- Boxes: Caravan World Inspector §29 **Inventory**, **Food remaining**, **Travel speed**, **Health/mood warnings**, **Rest state** [-] (native data ready; screen remains); SOCIAL_SYSTEM_CONTRACT CaravanView updated; #36 remains open for UI.
- Open: #36 inspector presentation and #55 Split UI; the native split is covered by MAP-25.

## MAP-25-native-caravan-split
Atomic headless caravan split · 2026-11-25 · this commit
- Changed: `command.CaravanSplit` appends a stable command kind; Target is the source caravan, Quote is the current nonzero `WorldMap().Caravans[i].Split.Quote`, Name is `travel.EncodeSplit(travel.SplitSelection{Members, Animals, Lots})`. Members/Animals are stable IDs, Lots select positive quantities at zero-based indices in the quoted Cargo slice. Unselected entries stay with the original caravan.
- Decisions: require a living free, standing, non-breaking leader on each half; reject a forming/home caravan, unresolved demand, queued map transition, stale quote, invalid/duplicate selections or either half exceeding its own carrying capacity before spending an ID. Preserve road progress, route, home, visit/return flags and timers, talk/encounter cooldown, and the existing per-person food-days budget (aggregate member-days conserved). Stash transfer preserves prisoner roles; hold-owned and stashed animals follow their actual owners. Preserve exact item attributes and independent route arrays; derive load and mounts for each side from its assigned cargo and carriers. No new RNG, save fields, numeric balance constants or UI mutation.
- HUD: expose detached `SplitView` (Quote, Reason, Animals with ID/species/name/owner/carries, Leaders) and the MAP-24 read model; gizmo/dialog integration remains open.
- Limits: move pure caravan health projection to travel, use existing sorted stash lookup for carrier facts; architecture budget unchanged.
- Boxes: MAIN_UI_SCREENS §35 ENG-003 Split [-] (native ready, presentation missing), MULTIMAP gap summary and SOCIAL_SYSTEM_CONTRACT updated; #55 partial, #36 native data ready and UI remains.
- Open: #55 Split gizmo/dialog and action receipt presentation.

## MAP-26-native-territory-projection
Faction land territory derived from live settlements · 2026-11-25 · this commit
- Changed: deterministic multi-source overland BFS yields faction IDs, water/unseeded islands unowned, tie by settlement order. Destroyed/defeated bases cease seeding; detached WorldTerritories read model.
- Decisions: territory is derived, no new saved owner or per-tick scan. Original nearest-land-hop territorial rule. The UI overlay remains open.
- Boxes: faction territory distribution done, refs #11 (persistent settlement stock already implemented).
- Open: presentation only; wider tech fidelity tracked under #104.

## MAP-09-shared-carrier-physical-wealth
Physical caravan census and shared carrier pace · 2026-11-25 · this commit
- Changed: caravan threat uses item.Book.StackValue times quantity; preflight and committed movement use shared eligible carrier capacity, hold/stash deduplication and exact load permille, including split, departure, return and recovery.
- Decisions: preserve movement and food policy; unable/downed humans do not add carrying capacity (existing trade rule), all members remain riders for mount qualification. Stashed ownership wins duplicate animal identity.
- Boxes: vanilla **Wealth calculation**, **Travel speed** [x] annotated; QST-025 and MAP-09 reviewed.
- Open: none within this regression scope.

## MAP-09-road-pace-mutation
Road load and carrier mutation · 2026-11-25 · this commit
- Changed: successful road demand, medical death, quest cargo mutation, pod landing, off-map gear spill and recovery refresh committed pace through one roster/load owner. Refresh before hourly movement for live capacity changes. Empty caravan cannot advance.
- Architecture: moved native recovery admission, dead-member roster removal and map pack-up policy to maps/travel; the existing game LOC ceiling is unchanged.
- Tests: unchanged road demand 457 to 228 and death 228 to 457; quest commit/refusal, final-member removal, pod cargo and payment/death save/replay.
- Boxes: vanilla **Travel speed** [x] annotated; MAP-09.
- Open: none within this native regression scope; related presentation gaps remain separate.

## MAP-0-registry-every-map
People on other open maps stay in the registry · 2026-12-26 · this commit
- Changed: the social day keeps everyone standing on any open map, and the dead colonists of any open map. It runs on the first map's pass and used to forget people without ties on every other map: a downed refugee at a quest site could no longer be helped after the day rollover (wiki: Quests, Downed Refugee), and site guards and dead colonists lost their record.
- Decisions: people on no open map and without ties are still forgotten, on the social day after their map closes. The check runs once a day; no tick order, RNG or save format change. No HUD change: the refugee's existing order and name read the kept record.
- Boxes: none, because MAP-01, QST-055 and QST-057 are already done and this fixes behaviour behind them.
