# FOOD handoffs

Families: FOOD, FEED, FISH. Each section condenses one task's handoff; the full original of `<stem>` is `git show 76d605d04:.agents/handoffs/<stem>.md` (a plan: `git show 76d605d04:.agents/handoffs/_plans/<stem>.md`). New sections go at the end, in the format of `.agents/templates/HANDOFF.md`.

## FEED-001-tame-animal-food
Hungry tame animals reach the food the colony has · 2026-10-30 · c686524c9
- Changed: user report (2026-10-30): a tame animal stayed hungry beside stocked food. Diet (`domain/animal/ecology.go`, wiki diet table): kibble and pemmican for every diet but strict carnivores; meals for all but strict carnivores and tree eaters; raw vegetables and berries for herbivores, omnivores, tree eaters; straw for plant eaters; meat for meat eaters. Troughs accept kibble.
- Changed: reachability (`game/forage`): a region check on the animal's path layer skips unreachable food (a stack behind a shut door was chosen forever because `fenceReachable` passes everything on a fenceless map). A failed target is remembered 2,500 ticks (original), saved as `Wildlife.Forage`.
- Changed: starving fallback: below 15 % food a tame animal searches its whole allowed area or pen until it eats or passes 25 % (original band, user decision). Wild animals unchanged, never take colony stores.
- Decisions: feed first (kibble, straw, raw food for the diet, plants, grazing, carcasses); meals only when no feed is reachable (user decision). Strict carnivore is a new `Diet` value; no roster species is on the wiki's strict list, so only the original dire wolf is strict.
- UI: status line names the food ("eating kibble", "eating a meal (no feed in reach)", "searching far for food"); pane line "Also eats kibble, pemmican and meals" per diet.
- Limits: game package 37 lines smaller, budget lowered to 54,433. Starving search worst case 0.85 ms on an empty 500 map, only on that animal's 60-tick decision; frame p99 unchanged within noise. `TestGrownGolden` unchanged.
- Tests: regression for the report (loose tame deer, kibble behind a shut door, grass 15 tiles off: eats grass within 1,500 ticks; fails with the reach filter off); starving-band no-flap; `TestJourneyTameAnimalEatsStockpiledKibble`.
- Open: per-animal food restriction policy (vanilla food policies).

## FISH-tanks
Fish tanks · 2026-11-02 · e6f921d82
- Changed: fish farming asked 2026-11-02 "the way RimWorld would do it". Vanilla has none (Odyssey has a fishing zone), so ours: building like a hydroponics basin, work like the Fish job, item like meat. Spec `.agents/handoffs/FOOD.md#fish_tank_plan` §3.
- Changed: domain `domain/building/aqua` (species, growth, health); `item.Fish`, `construction.FishTank`, `research.Aquaculture`, `job.StockTank`, `job.NetTank`. `game/aqua`: one `*aqua.Tanks` per map on `mapState`, stepped hourly from `burnFuel`; feed through the refuel pipeline; saved, nil while no tank exists so goldens hold.
- Changed: `assignRefuel` skips a burner with no fuel to hand instead of ending the search (an empty torch had starved tanks behind it).
- UI: Architect card, inspector stock picker and lines, "Fish dying" alert, sprites with powered glow and three growth stages. `BuildingView.Tank`; `command.SetTankStock`.
- Decisions: building is the wiki's hydroponics basin (ENG-003); stocks, research cost, health rates and yields are original tuning. Removing or moving a tank drops its state (ripe fish land at Animals-0 yield, growing fish lost, moved tank has no stock); changing stock empties it the same way.
- Tests: whole-cycle test twice with the same hash, save round trip, no-flap (`fish_tank_test.go`); `journey_fish_test.go`. The cycle test advances the clock through `burnFuel` (real days too slow under `-race`).
- Open: no fishing zone (Odyssey, out of scope); "Fish dying" has a unit test but no journey (killing a real tank needs generator, stocking hand and a cut).

## FISH_TANK_PLAN
Fish tanks and the MAP-5 fixes: gap analysis and plan (FISH-*, MAP-5, STK-AL 2) · 2026-11-02 · 5d760d5bf
Plan, requested 2026-11-02: fix how things that drop on the map are allowed, close the four MAP-4 leftovers the vanilla way, add fish farming in tanks. Wiki sources read 2026-11-02: Door, Mini-turret, Endings, Hydroponics basin, Fishing zone, Corpse; the Forbidden and Visitors pages returned 404, so those rows rest on game behaviour.
- Vanilla: a body and its gear start forbidden outside the home area, allowed inside; a hunter's kill is the hunter's to carry; a wild predator's kill is a death like any other, and a feeding predator holds the carcass. Enemy doors must be claimed (needs the enemy defeated) before colonists can open them (wiki: Door). A spent enemy mini-turret stays silent (needs a hauler reload; enemies don't haul). Visitors of a turned faction leave defending themselves and count as enemies. New wanderers: option after 8 in-game hours, at most 7 groups (wiki: Endings). Vanilla farms no fish (Odyssey fishing zone only).
- Gaps and fixes: AL-1 `killTaken` only for a colonist hunting that prey or a tame animal on its hunt; AL-2 a wild feeder holds its carcass too (Home as well); AL-3 a job whose target is gone fails at once (red test first); AL-4 audit every stack-creating site (`ALLOW_GAP_ANALYSIS.md`). MAP-17 doors shut with `Building.Hostile`, defenders open them, colonists blocked, can attack, can claim once no defender stands. MAP-18 visitors leave, hostile, fight back, trade closes, a letter says so. MAP-19 New wanderers option and alert, then a picker. MAP-20 spent turret stays silent; record the check, say it in the inspector.
- Fish tank building: `construction.FishTank` 1x4, faced, 70 W day and night, Construction 4, 100 steel + 1 component, 2,800 work (basin numbers, ENG-003 FOOD). Research `research.Aquaculture`: Industrial, needs Hydroponics, cost 900 (original).
- Stock (`aqua.Species`, all original tuning), days to harvest / fish per harvest / comfort band C / Animals skill: Tilapia 6 / 48 / 15..35 / 0; Carp 8 / 72 / 2..30 / 4; Trout 10 / 110 / 0..20 / 8.
- Feed: hay, kibble or raw plant food, hauled by the refuel work; asks at a quarter, fills to full (no flap). Empty stops growth and starts starving.
- Health 0..100: power out, air outside the band or no feed costs health, good conditions restore it slowly; power out is fastest (about a day full to dead, the basin's "very quickly"); at 0 the stock dies with a message. Growth pauses while health falls. No actor reacts to health; jobs offered only for a stocked or ripe tank, so power blips can't flap anything.
- Work: `work.Handle` on the Animals skill: `job.StockTank` fills an empty powered tank with a stock chosen; `job.NetTank` nets a ripe one (ripe tank waits; health still applies). Netting drops `item.Fish` beside the tank, allowed; unskilled fumbles part of the yield (original); tank restocks itself.
- Item: `item.Fish` is raw meat in every way (`IsMeat`, nutrition 500 on the current scale, mass, rot, storage class as Meat). No fishing zone.
- State: `game/aqua` sub-package (SOLID §10), consumer-owned roles, one `*aqua.Tanks` per map on `mapState`, stepped hourly over its own list; saved, nil while no tank exists; pure rules in `domain/building/aqua`.
- UI: Architect production card after hydroponics, research-gated. Inspector: stock picker, growth, health and why falling, feed bar, power, Harvest as a work state. `BuildingView.Tank *TankView`. Tank sprite by facing, water glow like the basin, fish bigger per growth stage (no outlines), item icon, alert when a stock is dying.
- Parallel plan: contract by the lead alone (`command.SetTankStock`, `command.NewWanderers`, routed via `tick.go`). `make agent-budget` on 2026-11-02 allowed 15 light, 9 heavy agents; seven at once, `GOFLAGS=-p=2`. Workers: P opus (extract at least 500 lines and a file from package game), A opus (AL-1..4), B opus (MAP-17, MAP-20), C opus (MAP-18, MAP-19 simulation), D opus (FISH simulation, saves), E sonnet (FISH and wanderers UI), F opus (tank and fish art). Lead runs gates (build, fmt, vet, arch, full `-race`, determinism without `-race`, `make art-check`), re-pins goldens with reasons, updates checklists and handoffs, commits.

- Shipped as FISH-tanks, MAP-5 and MAP-6; no open checklist row cites this plan (2026-11-06), so nothing is kept verbatim.

## FOOD-0-gap-analysis-and-contract
Food production gap analysis and contract · 2026-10-30 · 9a897f0be
- Changed: user request (2026-10-30): gap analysis of food production, every element as close to RimWorld as possible, through to completion. ENG-003 extended to food production. `.agents/gaps/FOOD_GAP_ANALYSIS.md` (rows: wiki behaviour, evidence, gap, phase FOOD-1..5, status) with a decision record: vanilla nutrition scale; original crops, troughs and the drying rack kept; drug crops and devilstrand out of food scope; the 404 and stub wiki pages.
- Changed: inert contract: item kinds Rice, Strawberries, Hay, Hops, HumanMeat, InsectMeat, AgaveFruit (in the filter tree, out of scenario choices until art lands; `Kind.RawPenaltyFree()`, `Kind.IsMeat()`); plants Rice, Strawberry, Haygrass, Hops (not sowable yet), Agave yield 0 until FOOD-2; HydroponicsBasin and SunLamp (hidden), research Hydroponics; commands SetFoodPolicy, EditFoodPolicy (Allow/Create/Rename/Delete), SetAutoSlaughter (no-ops); job Slaughter; moods AteFineMeal, AteLavishMeal, AteKibble, AteHumanMeat, AteInsectMeat, ButcheredHuman, ObservedButchery, Ravenous, Malnourished.
- Changed: view fields PawnView FoodPolicy/Malnutrition, AnimalView FoodPolicy, PlantView Fertility/Light/Lifespan/Blighted, ItemView Ingredients (`sameItemView`), WorldView FoodDays/FoodPolicies/AutoSlaughter. `plantLabel` moved to `plant.Species.DisplayName()`; `biome_info.go` moved to `game/landing` (-70 game lines, -1 file).
- Decisions: `TestGrownGolden` re-pinned with no behaviour change (sandbox completes the new research; new stockpiles' filters gain the new kinds' bits; hiding both restores the old pin). Benchmark state hashes match HEAD. Checklist corrections: 11 crops, growing period done, fertility overlay partial, food need hungry thought.

## FOOD-1-nutrition-and-hunger
Nutrition and hunger at RimWorld fidelity · 2026-10-30 · 46f8896d0
- Changed: scale: full bar 1.0 = 10000; raw food, milk, pemmican, kibble, hay 0.05 a unit; simple, fine, survival, paste meals 0.9, lavish 1.0; legacy ration is a survival meal. `Kind.MaxEatAtOnce`: one meal or up to 20 raw units per sitting (original). Per-stack nutrition (`animal/food_nutrition.go`): eggs by species 0.25-0.6, carcasses by meat; `EdibleCorpse` excludes mechanoid wrecks, rotten carcasses, humans; `AgeHunger` babies x0.4, juveniles x0.75.
- Changed: hunger (`pawn/needs`): Fed/Hungry/Ravenous fall 4/2/1 per 15 ticks; `Pair.Band` 1 % hysteresis; `Pair.Seeking` eat latch on at 30 %, off at 80 %; `Portions` rounds to nearest fill.
- Changed: malnutrition (`body/cond_malnutrition.go`, free functions because `Body` is at its method budget): starts at 0 % food, per-pawn rate rolled on the medical stream (1.51 to 2.27 %/h), recedes at the same rate once fed, kills at 100 % (cause "no food"); five stages carry consciousness and hunger offsets (`body.HungerMul`); `HealHour` heals nothing while malnourished. Old down-at-0 and die-after-2500-ticks rules gone for colonists, prisoners, caravans. Malnourished pawns also eat animal carcasses.
- Changed: thoughts Hungry -6, Ravenous -12, Malnourished -20 to -44 by stage. Sleepers wake to eat only when ravenous; the 30 % line waits for morning.
- Changed: recipes simple meal 10 raw; fine 5+5, lavish 10+10, survival 6+6, pemmican 5+5 (x16), kibble 20+20; paste dispenser 0.3. Animals: `sizeMeal` 500/250/136/70/34, daily need 0.12/0.24/0.44 (alpaca)/0.86 (cow)/1.76; hay 0.05, grass 0.15; drain scaled by age; `ProductPerDay` fills at 100/50/25/0 % by saturation.
- Save v7: bar scale unchanged; a pawn an older save has down from hunger gets up (`migrateStarvation`). UI: `PawnView.Malnutrition` (colonists, prisoners), inspector line "Malnutrition N%", Health tab condition row. Game package net 0 lines.
- Open: bands' immunity effects, smokeleaf and hypothermia hunger factors, cannibal corpse eating (FOOD-4/6); patients and prisoners still feed at 25 % (`care.FeedHungry`).

## FOOD-2-growing
Growing at RimWorld fidelity · 2026-10-30 · 46f8896d0
- Changed: crops (`plant.Crops()`, `// wiki: Plants`): rice, strawberry, haygrass, hops added; potato, corn, cotton, healroot retuned to wiki grow days, yield, fertility sensitivity. Original crops stay (wheat, beans, lettuce, radish, pumpkin, brewgrain, ashleaf). Hay from haygrass; wort accepts hops or brewgrain. Sow work 170, harvest 200; minimum skill healroot 8 (work 800/400), strawberry 5, hops 3, trees 6. Trees: tree 30 d / 46 wood, pine 20 / 27, jungle tree as teak 32.5 / 60.
- Changed: growth: plants rest 19:00-06:00; 51 % light minimum (lamp light capped at 50 %, so plain lamps no longer grow crops); wiki temperature curve (optimal 6-42 C, limit 58 C), cold death (healroot -29 C). Harvest from 65 % growth with partial yield; lifespan 5 x grow days.
- Changed: hydroponics basin (280 % fertility, 70 W, research-gated): per-cell plants, `PlantView.Fertility == 280`; unpowered plants die in 20 h (original; wiki says "quickly"). Sun lamp 2,900 W, 06:00-19:12, radius 11 (`shining` in `light.go`); `BuildingView.Glow`/`GlowRadius`.
- Changed: blight incident `crop_blight` (weight 10, cooldown 30 days; origin radius and thresholds wiki where published, weight and cooldown original): strikes zone-sown domesticated crops under 15 grow days, spreads within 4 tiles, cleared by cutting. Wild regrowth, agave fruit, wild healroot. New Plant cutting work type (`woodLow` removed). `PlantView` Fertility/Light/Lifespan/Blighted filled.
- Decisions: map goldens re-pinned (plants spawn with a share of the wiki grow time); `TestScaleGolden` and `TestGrownGolden` re-pinned with FOOD-1..3.
- UI: crop batch counts, raised basin drawing, agave ground pick, build keys, sun lamp glow; panes, overlays and picker numbers were FOOD-5.
- Open (later closed by FOOD-5/6 except): eclipse and toxic fallout done in FOOD-6; not done: devilstrand, smokeleaf, psychoid (out of food scope); blight against ship-part kill radius separate, unchanged.

## FOOD-3-animals-butchering
Animals, butchering and hunting at RimWorld fidelity · 2026-10-30 · 46f8896d0
- Changed: butchering (`animal/husbandry.go`): meat 140 and leather 40 per body size (cow 336 / 96), scaled by age, missing parts, x0.66 for damaged or unslaughtered corpses; efficiency 75 % + 2.5 % per Cooking level. The Butchering wiki page is 404, so formula and constants are original tuning guided by the Meat page; `HumanMeatYield` 140, `HumanLeather` 75 likewise.
- Changed: meat stacks carry species (`Stack.Animal`, `ItemView.Meat`); insect meat added. `ButcherHuman` recipe with moods (wiki Butcher table: -6 to all, stacking -6 to the butcher); cold-hearted and bloodthirsty immune.
- Changed: taming (`herd/tame.go`): food cost, wildness, minimum skill. Milk and shearing per species (wiki Milk, Wool), eggs per species, fertile eggs edible, omnivores eat eggs and milk. Slaughter job on Handling work, no weapon (`herd/slaughter.go`), replacing the hunt-flag route. Auto-slaughter daily 07:00 (`herd/auto.go`), per-species caps, `WorldView.AutoSlaughter`. Handlers feed downed animals (`herd/feed.go`); hunters carry kills to storage.
- UI: read-model fields exist for revenge chance, wildness, minimum skill; animals-tab columns, human-butcher bill listing, tooltips were FOOD-5.
- Open: cannibal trait, human and insect meat thoughts, per-animal food restriction (FOOD-4); gestation, growth stages and Butcher table work time used size-class values (FOOD-6 added wiki breeding); stalking while hunting is not in core.

## FOOD-4-cooking-eating
Cooking, preservation and eating · 2026-10-31 · cb3fd8fcd
- Changed (cooking): recipes by nutrition (`recipe/food4.go`, wiki Meals): two chicken eggs make a simple meal; vegetarian and carnivore fine (0.75) and lavish (1.25) meals; batch x4 bills for simple, fine, lavish, survival; pemmican batch 64; kibble plant side takes hay. Wiki fixes: chemfuel from food 70 units (3.5 nutrition), campfire meal work 240. Cooks write `Stack.Ingredients`/`IngredientSpecies`; `item.MergeFood` merges rot, poison, wear and unions ingredients.
- Changed: fueled stoves burn wood (old saves' stoves start empty; haulers refuel). Benches outside 10-35 C work at 70 % (`TestBenchTemperatureNoFlap`). Haulers fill barrels; hoppers filled by `job.FillHopper` (`Kind.Hauls()`) by haulers and cooks (`TestHaulerFillsHopper`; WRK-001 later made hoppers Haul-only). Preservation: wiki days to rot and HP; food deteriorates unroofed, shelves protect; meals 50 HP so blasts destroy them. Legacy "food" ration loads as a survival meal (`item.ConvertLegacy`, idempotent), never spawned. Original: fine bulk work 1440, lavish bulk 2560, hay/milk/egg HP and decay.
- Changed (eating, `game/diet`): policies Lavish, Fine, Simple, Paste, Raw, Nothing, plus "Animal feed" (original); commands SetFoodPolicy/EditFoodPolicy; save `Diet *diet.Save`. Choice score 300 - distance + mood worth, kibble and corpse penalties, near-rot bonus (all original; Food_restrictions page 404). Thoughts (wiki Food): fine +5, lavish +12, raw -7, kibble -12, paste -4, without a table -3; human/insect meat and butchery thoughts, cannibal trait flips them (+20, +15). Poisoning (wiki Ailments): cleanliness and cook-skill rolls, three stages, stored permille.
- Changed: doctors and wardens feed by the patient's policy, fetch paste when best. `WorldView.FoodDays`; low-food alert below 2.5 days at 4 nutrition per colonist per day (vanilla threshold unconfirmed, Alerts page was down; no actor threshold so no no-flap test).
- Decisions: scale and grown goldens re-pinned; grenade test updated for meal HP; determinism gate passes. UI shipped in FOOD-5.
- Open: eating capacity (FOOD-6 closed synth stomach halving); band immunity effects, smokeleaf and hypothermia hunger factors (FOOD-6 did them); real-game proof (FOOD-6 `scenario/year_test.go`, 60 days).

## FOOD-5-food-ui
Food UI · 2026-10-31 · cb3fd8fcd
- Changed: Assign tab Food column (policy cycle) and Food policies editor window (`windows/foodpolicy.go`: list, Copy, Delete, rename, allowed-foods tree). Animals tab Diet column (dropped in narrow windows) and Auto-slaughter window (`windows/autoslaughter.go`, steppers per species for males, females, young). Work tab Plant cutting column 13 "Cut" over `command.WorkPlantCut`.
- Changed: HUD "Days of food" row atop the resource list (hidden at 0). Shift+F overlay tints ground by fertility and marks growing zones (`overlay.fertility`, no HUD button). Plant pane fertility, light, lifespan, blight lines and "Cut all blight" (a `DesignateCut` per blighted plant); basin and sun lamp panes (`grow_lines.go`). Crop picker hover cards (days on soil, gravel, rich soil, yield, skill, hydroponics, frost, shelf life). Inspectors: meal "Made with", butchered-from, pawn food policy and last meal, animal food policy, revenge chance, wildness, handling level.
- Tests: `food_ui_test.go`, `journey_food1_test.go`, `journey_food2_test.go`, `hud/food_days_test.go`.
- Open: rot progress bar (FOOD-6 added it); no search or category explanation in the policy editor; no per-zone yield estimate; no numbers on the zone pane crop list; no overlay HUD button.

## FOOD-6-close-out
FOOD close-out · 2026-10-31 · 15d641d75
- Changed (pawn health): food poisoning has blood filtration and eating speed factor (`body.FoodPoisonEatSpeed`); synth stomach halves the chance (`body.FoodPoisonChance`; wiki: chance, not duration); immunity gain x0.9 ravenous, x0.7 malnourished. Hunger rate by wiki formula rate x (1 + offsets) x multipliers (`body.NeedRates`): gut worms, malnutrition, stoned +30 % via ashleaf tea (smokeleaf stand-in). Hypothermia hunger slowdown is the insects' in the wiki; insects have no exposure here, so not modelled.
- Changed (world and animals): roofed growing-zone cells sown only within a powered sun lamp's reach, trees never under a roof. Butcher table work 450, spot yields 70 %, default bills butcher animals only. Breeding (`animal/breeding.go`): wiki gestation, litter, juvenile and maturity ages, lifespan per species; hive brute original. Eclipse and toxic fallout (`incident/sky.go`, wiki Events weights x4): eclipse light 0, crops stop; fallout kills open-sky plants, toxic buildup 40 %/day pawns, 20 %/day animals, roofs protect, -5 thought, instant rot on death at chance = severity. Views `WorldView.SkyEvent`/`SkyEventEnds`, `ToxicBuildup` on pawn and animal views.
- Changed (balance): binge one meal per sitting, at most one sitting per hour (original), 5-19 meals; `EatWorkTicks` 500 (original; wiki has no ingest time) scaled by poison eat speed; deterioration rain x5, wet x3 confirmed. Grown colony's non-food deaths are pre-existing (infections, fights, raids, ridgewolf fires).
- Proof: `scenario/year_test.go` (`RIMWORLD_PROBE=1`): 4 colonists survive 60 days on their own farm; food 227 to 3305 to 2024; 439 cooked meals vs 40 survival meals. 60 days, not the full year the plan named.
- UI (U2): Freshness rot bar on the item pane, HUD sky chip with time left, procedural sky veil, "Toxic buildup N%" lines. Gap doc all rows done; several checklist rows updated.
- Open: a full-year run was not executed; eating capacity and any wiki value flagged "original" in FOOD-1..5.

## FOOD-6-core-poison-and-peer-feeding
Native ingestion and food admission · 2026-11-25 · this commit
- Changed: actual ingestion applies difficulty-scaled contamination including fed patients; explicit zero avoids RNG and leaves poison state untouched. Native peer food retries use eligible physical inventory; patient/warden feeding retains real owner.
- Decisions: no new random draw on zero; physical claims and no-flap retry preserved; food poisoning remains nonlethal.
- Save/HUD: existing health and eating read models, poison state and legacy saves retained.
- Boxes: vanilla **Food poisoning** [x]; AILMENTS_GAP Malnutrition row updated for doctor/warden feeding.
- Open: none within the verified ingestion/peer-food scope.

## FOOD-1-final-ingredient-admission
Atomic final bill input admission · 2026-11-25 · this commit
- Changed: the common final physical ingredient validation rejects a live forbidden laid stack before any deletion or product creation; ordinary job terminal cleanup handles reserved and carried sibling loads.
- Boxes: vanilla **Ingredient filters** [x] annotated; final forbidden-ingredient regression.
- Open: none within this regression scope.

## FOOD-3-five-cap-auto-slaughter
Animal population caps and legacy save admission · 2026-12-14 · this change
- Changed: per-species culling accepts total, adult male/female and young male/female limits; bonded and pregnant protections are explicit opt-ins. Existing three-limit orders remain the default.
- Decisions: the five categories and protection choices are public wiki: Animal husbandry (FOOD-3) behavior; the command wire mode and -1 unlimited marker are original tuning. Category shortfalls are resolved before the remaining total shortfall so one animal satisfies overlapping limits without surplus marks. Daily checks and existing no-repeat guards preserve the no-flap invariant.
- Save: v22 adds six persisted fields; older v1-v21 saves migrate unconfigured limits to unlimited, retaining the prior three limits. A genuine v21 save produced by the original writer, together with round-trip tests and the regenerated save schema, documents compatibility.
- UI: the existing wildlife read model now exposes all limits; editable five-limit controls are deferred to a separate UI-scoped change to keep this Core PR small.
- Boxes: FOOD-3 auto-slaughter partial extension (generic Core command, state and read model complete; detailed client UI remains open). Related original issue/PR: FOOD-3 / prior merged PR #409; open PRs #564 and #571 cover index and performance validation respectively, with no shared change files.
- Open: a separate user-facing detailed-cap editor; the pending feeding/gestation and animal-index product patches need independent upstream ports and are outside this PR.

## FOOD-3-detailed-auto-slaughter-editor
Detailed animal population editor · 2026-12-14 · this change
- Changed: a per-species detailed editor reads five independent herd limits and pregnancy/bonding controls through the existing World read model; every edit uses SetAutoSlaughter Mode 1.
- Decisions: legacy three-cap steppers remain visible but disabled while detailed mode is active. Conversion preserves existing adult caps and requires explicit removal of a combined-young cap; the initial total matches the current tame herd size. Numeric layout and stepping are original tuning; detailed stepping has no 30-animal cap.
- UI: the table summarises detailed young male/female limits as M/F; the editor displays and changes the total. The UI keeps no second copy of the settings.
- Save: no extra persisted fields; requires the preceding FOOD-3 Core v22 migration and command implementation.
- Boxes: FOOD-3 detailed cap editor [x] after the native Core change; native app UI click regression and legacy-cap protection remain in scope.
- Open: upstream review after the Core PR; the separate Korean locale PR supplies translations for the detailed editor.

## FOOD-3-auto-slaughter-policy-review
Reviewable herd policy and live culling preview · 2026-12-14 · this commit
- Changed: the editor stages five caps and both protections, then submits one typed command on Apply; Cancel discards the draft. An unlimited detailed policy retains its mode and protections until explicitly removed.
- Changed: legacy combined-young limits are proposed as separate caps with the same sum, allowing room for protected animals; the draft is reviewable before conversion.
- UI: the list exposes the total and protection flags; the scrollable editor shows unmarked counts, existing marks, protected animals and additional marks at the next check. Modifier steps reuse the existing quantity policy.
- Decisions: original tuning for conversion defaults, atomic edits and presentation. Preview and daily marking share the category-first count plan; marked animals count only as already designated. No new persistent fields or save version.
- Boxes: FOOD-3 auto-slaughter and FOOD-5 Animals UI existing completed scope strengthened; no additional spec-backlog item claimed.
- Open: none for population policy; broader animal development is separate.

## FOOD-3-population-policy-checklist
Player population policies · 2026-12-14 · this commit
- Changed: the Animals window edits and previews per-species total, adult and young sex limits, with pregnancy and bond protection.
- Save: v22 initializes legacy caps after every map is imported; the historical v21 fixture and a two-map migration regression cover the change.
- Boxes: vanilla 18.8 **Population control policies** [x]; Refs #103. FOOD-3 and FOOD-5 stay done.

## FOOD-3-feeding-conservation-review
Animal feeding conservation · 2026-12-14 · this commit
- Changed: plant growth and carcass resources are debited on actual meals; stale, forbidden and rotten targets are revalidated. Ordinary omnivores eat harvested food, including milk and eggs, and do not graze.
- Decisions: retain the legacy permille corpse yield at this stage; exact sub-permille debits are a separate saved-resource change. Existing feed thresholds, sharing radius and integer conversion are original tuning. An egg feeds its layer's egg nutrition. A pen trough defaults to meat unless a penned animal grazes, so hay cannot fill a dog's trough; the trough sweep leaves forbidden stacks alone. Tame tree-eaters skip trees marked for cutting; a frost-stripped tree is food again once its leaves regrow.
- Save: historical v21 carcass fixture loads; no new saved fields in this change.
- Boxes: existing FOOD-3 and vanilla **Animal feeding**/**Grazing/foraging** regressions strengthened.
- Open: exact carcass resource encoding and species metabolism are separate changes.

## FOOD-3-6-nutrition-and-reproduction
Animal metabolism and gestation · 2026-12-14 · this commit
- Changed: use species food capacity and nutritional requirements for dogs; age factors adjust consumption. Cancel ineligible mating pairs; nutrition controls gestation, and persistent starvation or injury enables scheduled pregnancy-loss checks. Hand feeding asks for the fewest items that reach the stop, counted as the meal is credited (a layer's egg); a mother starving at her due tick keeps the loss checks.
- Sources: Saturation, Husky, Labrador retriever, Yorkshire terrier and Animals (FOOD-3); Ailments (FOOD-6). The existing tick distribution and risk interval are original tuning.
- Save: no new persisted fields. Existing pregnancy and mating state retain their representation.
- Boxes: existing FOOD-3 and FOOD-6 regression coverage strengthened. The juvenile meal expectation follows the published 75% capacity.
## FOOD-3-carcass-meal-conservation
Partial carcass meals · 2026-12-14 · this commit
- Changed: an animal's carcass meal debits remaining body nutrition, including nearby wild pack mates; staleness and rot are checked before the meal. A partly eaten corpse stays available for later meals and butchery.
- Decisions: preserve the established permille yield and existing pack-sharing radius. Quantization below one permille remains a later exact-resource change.
- Save/HUD: v21 saves retain their existing corpse yield field; a v21 fixture is loaded, consumed and round-tripped. Existing inventory and hunger read models show the remainder.
- Boxes: **Animal feeding** and **Grazing/foraging** remain complete with stronger carcass regression checks.
- Open: exact sub-permille body resources are separate, as in the pending feeding stack.

## FOOD-3-browse-growth-conservation
Plant browse growth conservation · 2026-12-14 · this commit
- Changed: browsing spends existing growth; stale targets cannot feed an animal or restore plant growth. Mature bushes retain their harvest-stage growth, and grazing a bush at that stage consumes the remaining plant.
- Decisions: retain the original browse threshold and crop bite/death rules; scale browse nutrition by consumed growth. Failed browse does not clear a starving animal's far search.
- Save/HUD: no saved fields or new UI; existing plant growth and animal hunger views expose the result.
- Boxes: existing **Grazing/foraging** and **Animal feeding** remain complete; regression coverage added.
- Open: none within plant browsing.

## FOOD-3-detailed-cap-map-binding
Detailed animal population policies stay on their opening map · 2026-12-16 · PR #596
- Changed: the detailed editor closes when the viewed map changes; Apply and Remove commands carry the source map explicitly.
- Decisions: the draft is discarded on a map switch, and reopening on the original map loads its persisted policy. The existing atomic Apply/Cancel interaction is retained.
- Proof: a real input journey switches maps with `]` during an edited draft, verifies that no action reaches the other map, then reopens and applies on the original map; the window-level regression checks the modal transition and map-bound command.
- Boxes: FOOD-3 population policy and FOOD-5 Animals UI remain complete, with cross-map policy isolation verified.
- Open: none within the detailed policy editor's map lifecycle.
## FOOD-3-carcass-offer-remaining-nutrition
Tame animals choose carcasses by remaining nutrition · 2026-12-16 · PR #598
- Changed: carcass offer scoring uses the stack's actual remaining nutrition, including partially consumed butcher yield, while keeping the animal's existing full-food cap.
- Decisions: equal-distance choices prefer more available food; distance, source tier, reservations and ingestion remain unchanged.
- Proof: the tame carnivore regression presents two equally distant carcasses, with the lower-ID carcass nearly depleted, and checks that the animal starts feeding from the fuller one.
- Boxes: FOOD-3 partial carcass meal conservation remains complete, with food choice consistent with stored yield.
- Open: none within the remaining-nutrition score.

## FOOD-3-hunger-slows-growth
Hungry young animals grow slower · 2026-12-22 · this commit
- Changed: a young animal grows at half speed when hungry, a quarter when ravenously hungry and not at all when starving (wiki: Animals, Life stages). Adulthood, life stage, drawn size, hunger, meals, pen demand, products, breeding, hunting, the auto-slaughter class and butcher yield follow growth.
- Decisions: age and growth are two facts. `Born` and the shown age, old age, birthday illness and auto-slaughter's oldest-first order stay on the calendar, as the wiki slows growth only; malnutrition itself changes nothing. `Identity.GrowthLost` holds what hunger cost, in quarter ticks, and `GrowthDays` is the one reader. A grown animal loses none.
- Decisions: `FedQuarters` is the one set of hunger bands, for growth, gestation and products.
- Decisions: off the map (stash, pod, caravan, flight, rope) and for a vault's sleepers needs do not run, so no growth is lost there, as with gestation; what was lost before stays.
- Save: additive `GrowthLost`, 0 in older saves; `SaveVersion` unchanged. A build without the field loads the save and shows a delayed animal at its age's stage.
- HUD: the existing stage, size and age views show it.
- Boxes: none: the FOOD-3 / FOOD-6 growth and breeding rows are already done and did not list hunger.

## FOOD-3-carcass-group
Partly eaten carcasses keep their exact nutrition · 2026-12-22 · this commit
- Changed: a meal takes exactly its nutrition from a carcass instead of rounding what is left down to a permille of the body; butchery gives the uneaten share, rounded to nearest. This closes the open sub-permille note of FOOD-3-carcass-meal-conservation.
- Decisions: `item.Carcass` groups the two facts of one body: `Yield`, as it died, which a meal no longer changes, and `Eaten`, the nutrition eaten since; `animal.CarcassLeft` derives the rest. Hauling, benches and trade copy the group, and bodies load together only when it is equal.
- Decisions: `Carcass` is embedded by value, so an older stack's yield loads into it by name (`TestStackKeepsFlatSavesReadable`). `Stack` hashes in its old field order (`item/hash.go`); no hash or golden moved. `statehash.FlatFields` now serves both `Stack` and `animal.State`.
- Decisions: a carcass whose rest is too little to raise an animal's food bar is no food for that animal (`TestCarcassScrapsAreLeftAlone`); the rest stays on the body.
- Decisions: for a `statehash.Flat` type (`Stack`, `animal.State`), `statehash.Of` skips a later-added field at zero; it still hashes the zero fields of any other struct. Stack IDs and trade and caravan-split quotes come from `Of` and wait in saved commands, so `Eaten` must not move those of an uneaten stack (`TestPhysicalStackIDsStay`).
- Save: `SaveVersion` 23, no migration step. An older build would miss the grouped yield and take a calf's carcass for a grown cow's, so it must refuse. `save_schema.txt` lists the grouped paths.
- HUD: no new view. The animal's hunger and the butchered products reflect a meal; no view shows what is left on a carcass, as before: this change only makes the existing debit exact, and adds nothing for the player to act on.
- Limits: `item.Stack` stays at 25 fields.
- Boxes: none: **Animal feeding** and **Grazing/foraging** stay [x].
