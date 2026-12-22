// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/domain/sim/command"
	"slices"

	"rimworld-go/internal/application/game/activity"
	"rimworld-go/internal/application/game/mapview"
	"rimworld-go/internal/application/game/postpone"
	"rimworld-go/internal/application/scripting"

	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/application/game/mind"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/gameplay"
	"rimworld-go/internal/domain/pawn/inventory"
	"rimworld-go/internal/domain/pawn/mood"
	"rimworld-go/internal/domain/pawn/skill"
	"rimworld-go/internal/domain/pawn/trait"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/terrain"
)

// Bill status strings for the read model (craft/bills.go decides them).
const (
	BillActive     = craft.BillActive
	BillNoInput    = craft.BillNoInput
	BillDrying     = craft.BillDrying
	BillFermenting = craft.BillFermenting
	BillNoFuel     = craft.BillNoFuel
	BillNoPower    = craft.BillNoPower
	BillDone       = craft.BillDone
	BillSuspended  = craft.BillSuspended
	BillHaveEnough = craft.BillHaveEnough
)

// The bills read model lives in craft (craft/view.go); these names keep
// it in the game's API.
type (
	RecipeView         = craft.RecipeView
	BillView           = craft.BillView
	BillIngredientView = craft.BillIngredientView
	BillIngredients    = craft.BillIngredients
	WornView           = craft.WornView // PRD-2: PawnView.Worn
)

// CoreRecipes lists the game's own recipes only; bill pickers use RecipesOf (PLG-025).
func CoreRecipes() []RecipeView { return craft.Recipes(recipe.Core()) }

// RecipesOf lists the recipes of a run's content c (PLG-025).
func RecipesOf(c Content) []RecipeView { return craft.Recipes(c.Recipes) }

// stockOf is the colony's count of kind k.
func (g *Game) stockOf(k item.Kind) int {
	n := 0
	for _, id := range g.itemIDs {
		if st := g.stacks.Ref(id); st != nil && st.Kind == k {
			n += st.Qty
		}
	}
	return n
}

// ingredientFor is the nearest free stack that can feed in on its own
// (bills, refuelling, surgery, medicine; craft/gather.go).
func (g *Game) ingredientFor(id entity.EntityID, in recipe.Input) (entity.EntityID, item.Stack) {
	return g.craft.Shop.Nearest(id, in)
}

// dropStackOf places physical stacks at the current content and cell caps,
// preserving the complete payload on each part.
func (g *Game) dropStackOf(st item.Stack, x, y int) {
	if !g.grid.InBounds(x, y) {
		return
	}
	limit := cellCap(g, st.Kind, x, y)
	for left := st.Qty; left > 0; {
		part := st
		part.Qty, part.X, part.Y, part.Carrier = min(left, limit), x, y, 0
		sid, err := g.SpawnStack(part.Kind, part.Qty, x, y)
		if err != nil {
			return
		}
		if part.Kind.IsBook() && part.Book == 0 {
			spawned, _ := g.stacks.Get(sid)
			part.Book = spawned.Book
			if part.Quality == 0 {
				part.Quality = spawned.Quality
			}
		}
		g.mergeOrSet(sid, part)
		left -= part.Qty
	}
}

// craftHost implements craft.Host (craft/deps.go) over the game: one small
// adapter type per role, each a thin view of *Game, so no method is added
// to Game itself (.agents/specs/SOLID_GO.md §10).
type craftHost struct {
	craftBenches
	craftStock
	craftOutput
	craftWorkers
	craftCrafters
	craftMakers
	craftWeather
	craftShop
	craftPrep
	craftPacks
}

var _ craft.Host = craftHost{}

func newCraftHost(g *Game) craftHost {
	return craftHost{craftBenches{g}, craftStock{g}, craftOutput{g}, craftWorkers{g}, craftCrafters{g}, craftMakers{g}, craftWeather{g}, craftShop{g}, craftPrep{g}, craftPacks{g}}
}

type craftBenches struct{ g *Game }

func (h craftBenches) BuildingIDs() []entity.EntityID { return h.g.bldgIDs }
func (h craftBenches) Building(id entity.EntityID) (construction.Building, bool) {
	return h.g.bldgs.Get(id)
}
func (h craftBenches) Bench(id entity.EntityID) (construction.Building, bool) {
	b := h.g.bldgs.Ref(id)
	if b == nil || !construction.DefOf(b.Kind).Bench {
		return construction.Building{}, false
	}
	return *b, true
}
func (h craftBenches) ObjectAt(x, y int) entity.EntityID {
	return h.g.layerBldgAt(x, y, construction.LayerObject)
}
func (h craftBenches) StructVer() uint64               { return h.g.structVer }
func (h craftBenches) Powered(id entity.EntityID) bool { return h.g.powered(id) }
func (h craftBenches) Fuel(id entity.EntityID) int     { return h.g.fuel[id] }
func (h craftBenches) TemperatureAt(x, y int) int      { return int(h.g.temperatureAt(x, y)) }

type craftStock struct{ g *Game }

func (h craftStock) Stock(k item.Kind) int                       { return h.g.stockOf(k) }
func (h craftStock) FreeWood() int                               { return h.g.freeWood() }
func (h craftStock) Stack(id entity.EntityID) (item.Stack, bool) { return h.g.stacks.Get(id) }
func (h craftStock) ItemIDs() []entity.EntityID                  { return h.g.itemIDs }
func (h craftStock) InSource(src uint64, x, y int) bool {
	z, ok := h.g.storageAt(x, y) // RES-1: the bill's storage zone, or a zone of its storage group
	return ok && (uint64(z.ID) == src || uint64(z.Group) == src)
}
func (h craftStock) SourceName(src uint64) string {
	if z, ok := h.g.zones.Zone(zone.ID(src)); ok {
		return mapview.ZoneLabel(z)
	}
	return ""
}
func (h craftStock) Carry(carrier, stack entity.EntityID, take int) entity.EntityID {
	g := h.g
	st, _ := g.stacks.Get(stack)
	if st.Qty <= take {
		st.Carrier = carrier
		g.putStack(stack, st)
		return stack
	}
	st.Qty -= take
	g.putStack(stack, st)
	nid := g.entities.Next()
	g.itemIDs = append(g.itemIDs, nid)
	g.putStack(nid, item.Stack{Kind: st.Kind, Qty: take, X: st.X, Y: st.Y, Carrier: carrier, Rot: st.Rot, Dried: st.Dried,
		Of: st.Of, DiedAt: st.DiedAt, Animal: st.Animal, Quality: st.Quality, Wear: st.Wear, Stuff: st.Stuff, Carcass: st.Carcass,
		Poison: st.Poison, Ingredients: st.Ingredients, IngredientSpecies: st.IngredientSpecies}) // FOOD-4
	return nid
}

type craftOutput struct{ g *Game }

func (h craftOutput) DeleteItem(id entity.EntityID)        { h.g.deleteItem(id) }
func (h craftOutput) DropStack(k item.Kind, qty, x, y int) { h.g.dropStack(k, qty, x, y) }
func (h craftOutput) DropStackOf(st item.Stack, x, y int)  { h.g.dropStackOf(st, x, y) }
func (h craftOutput) DropMeal(cook entity.EntityID, bench construction.Kind, st item.Stack, x, y int) {
	st.Poison = h.g.mealPoison(cook, bench, x, y) // food_poison.go (WS-M); FOOD-4: with its ingredients
	h.g.dropStackOf(st, x, y)
}
func (h craftOutput) Cremate(pyre, body entity.EntityID, d recipe.Def) { h.g.cremate(pyre, body, d) } // burial.go
func (h craftOutput) Message(x, y int, f string, a ...any)             { h.g.message(x, y, f, a...) }

// ButcheredHuman: the butcher's stacking -6 and every other colonist's -6
// (FOOD-3, wiki: Butcher table); cold-hearted and bloodthirsty colonists
// (the psychopath and bloodlust roles) and cannibals (FOOD-4) are immune.
func (h craftOutput) ButcheredHuman(butcher entity.EntityID) {
	g := h.g
	for _, id := range g.pawnIDs {
		if bio, ok := g.personBio(id); ok && (slices.Contains(bio.Traits, trait.ColdHearted) || slices.Contains(bio.Traits, trait.Bloodthirsty) || cannibal(g, id)) {
			continue
		}
		k := mood.ObservedButchery
		if id == butcher {
			k = mood.ButcheredHuman
		}
		g.remember(id, k)
	}
}
func (h craftOutput) Store(carrier entity.EntityID, k item.Kind, x, y int, z uint64) bool {
	g := h.g
	sid := g.itemAt(x, y)
	st, ok := g.stacks.Get(sid)
	if !ok || st.Kind != k {
		return false
	}
	r := g.restrictedRef(carrier) // the bill's zone or its group (STO-2), else the nearest storage in the area; special filters too
	dx, dy, ok := g.storageCell(st, x, y, func(cx, cy int) bool {
		id, _ := g.zones.At(cx, cy)
		return z != 0 && g.zones.SameStore(id, zone.ID(z)) || z == 0 && (r == 0 || g.refContains(r, cx, cy))
	}, noPriority)
	return ok && g.startJob(carrier, job.Record{Kind: job.Haul, Target: sid, TX: x, TY: y, DestX: dx, DestY: dy})
}

type craftWorkers struct{ g *Game }

func (h craftWorkers) PawnIDs() []entity.EntityID                       { return h.g.pawnIDs }
func (h craftWorkers) Job(id entity.EntityID) (job.Record, bool)        { return h.g.jobs.Get(id) }
func (h craftWorkers) SetJob(id entity.EntityID, j job.Record)          { h.g.jobs.Set(id, j) }
func (h craftWorkers) StartJob(id entity.EntityID, rec job.Record) bool { return h.g.startJob(id, rec) }
func (h craftWorkers) PathTo(id entity.EntityID, x, y int) ([]pathing.Point, bool) {
	return h.g.pathTo(id, x, y)
}
func (h craftWorkers) Reachable(id entity.EntityID, x, y int) bool { return h.g.reachable(id, x, y) }
func (h craftWorkers) Claims() craft.Claims                        { return h.g.reserve } // never kept: replaced on load

type craftCrafters struct{ g *Game }

func (h craftCrafters) SkillLevel(id entity.EntityID, sk skill.ID) uint8 {
	return h.g.skillOf(id, sk).Level
}
func (h craftCrafters) BenchWork(id entity.EntityID, sk skill.ID, pct int) int {
	return h.g.workProgressPct(id, sk, true, pct) // skills.go
}
func (h craftCrafters) ButcherYield(id entity.EntityID, qty int) int {
	return h.g.butcherYield(id, qty)
}
func (h craftCrafters) Postponed(id, bench entity.EntityID) bool {
	return h.g.postponedFor(id, job.Bill, bench, 0, 0) // SIM-027
}
func (h craftCrafters) Postpone(id, bench entity.EntityID) {
	h.g.postpone(postpone.Key{Pawn: id, Kind: job.Bill, Target: bench}, job.Unreachable)
}
func (h craftCrafters) RecipeLocked(id recipe.ID) bool { return h.g.recipeLocked(id) }
func (h craftCrafters) Now() uint64                    { return uint64(h.g.clock.Now()) }
func (h craftCrafters) Name(id entity.EntityID) string {
	if !h.g.colonist(id) || !h.g.alive(id) {
		return ""
	}
	return h.g.nameOf(id)
}

// craftMakers: quality dice on the craft stream (never g.rng) and the
// creativity inspiration they spend (mind/inspiration.go, PRD-2).
type craftMakers struct{ g *Game }

func (h craftMakers) Roll(n int) int { return h.g.stream(streamCraft).IntN(n) }

// Crafted tells the plugins of a bill finished on the home map
// (recipe_done; scripts.go): a craft on another map has no cell there.
func (h craftMakers) Crafted(worker entity.EntityID, d recipe.Def, count, x, y int) {
	g := h.g
	if x := g.scripts.ext; x == nil || !x.Subscribed(scripting.RecipeDone) || g.mapState != g.maps[0] {
		return
	}
	emitEvent(g, scripting.Event{Kind: scripting.RecipeDone, Tick: uint64(g.clock.Now()), Recipe: scripting.Craft{
		Key: g.sk.content.Recipes.Key(d.ID), Product: g.sk.content.Items.Key(d.Output), Count: count, Worker: uint64(worker), X: x, Y: y}})
}
func (h craftMakers) UseInspiration(id entity.EntityID) bool {
	return h.g.mind.Inspire.Use(id, mind.Creativity)
}

// craftWeather: what rot, deterioration and worn wear read (PRD-2).
type craftWeather struct{ g *Game }

func (h craftWeather) Exposed(x, y int) bool { return h.g.underSky(x, y) && !h.g.onShelf(x, y) } // PRD-4: shelves shelter
func (h craftWeather) Raining() bool {
	return h.g.weather.Kind.Falling() && !h.g.weather.Kind.Frozen()
}
func (h craftWeather) Wet(x, y int) bool {
	return h.g.isWaterAt(x, y) || h.g.grid.InBounds(x, y) && h.g.terr.At(x, y) == terrain.Marsh
}
func (h craftWeather) SetStack(id entity.EntityID, st item.Stack) { h.g.putStack(id, st) }
func (h craftWeather) Pos(id entity.EntityID) (int, int, bool) {
	p, ok := h.g.positions.Get(id)
	return p.X, p.Y, ok
}
func (h craftWeather) Outfit(id entity.EntityID) craft.Outfit       { return h.g.apparel[id] }
func (h craftWeather) SetOutfit(id entity.EntityID, o craft.Outfit) { h.g.apparel[id] = o }
func (h craftWeather) Asleep(x, y int) bool                         { return activityOf(h.g).Skip(activity.Items, x, y) }

// craftShop: bench light and room, forge fuel and sculptures (PRD-3).
type craftShop struct{ g *Game }

func (h craftShop) Light(x, y int) int { return h.g.cellLightPermil(x, y) } // light.go
func (h craftShop) Cleanliness(x, y int) (int, bool) {
	g, r := h.g, h.g.roomAt(x, y)
	if r < 0 || r >= len(g.rooms) || g.thermo.PsychOutdoors(r) { // TEMP-6 (wiki: Rooms): the room feels outdoors
		return 0, false
	}
	sum, _ := g.roomFilth(r) // rooms.go
	rs := g.rooms[r]
	return rs.tally.Inputs(rs.contents.Cells, rs.contents.Floored-rs.tally.Covered, sum, 0).CleanlinessHundredths, true
}
func (h craftShop) UseFuel(id entity.EntityID) {
	b := h.g.bldgs.Ref(id)
	if b == nil {
		return
	}
	spec, _ := fuelSpec(b.Kind)
	h.g.setFuel(id, max(0, h.g.fuel[id]-spec.WorkBurn)) // light.go
}
func (h craftShop) CanInstall(k construction.Kind, x, y int) bool {
	ok, _ := h.g.canPlaceAt(k, construction.South, x, y)
	return ok
}
func (h craftShop) Install(k construction.Kind, stuff item.Kind, q uint8, x, y int) entity.EntityID {
	return h.g.placeGenerated(construction.Building{Kind: k, Stuff: stuff, X: x, Y: y, Quality: q}) // setup_mapgen.go
}

// craftPrep: the colony's habits around a bill (game/sense, CSE-018, 033, 035).
type craftPrep struct{ g *Game }

func (h craftPrep) Rule(t gameplay.Toggle) bool { return senseOf(h.g).Rules.On(t) }
func (h craftPrep) TidyBench(id, bench entity.EntityID, j job.Record) bool {
	return senseOf(h.g).Tidy.TidyBench(id, bench, j)
}

// StackFirst (CSE-035): a stack outside the work spot's room (or any stack, for
// a spot outdoors or in a room over 160 cells) whose storage lies nearer the pawn
// than the spot does goes there first, at most once per cooldown (ours).
func (h craftPrep) StackFirst(id entity.EntityID, x, y int, stacks []entity.EntityID) bool {
	g, s, now := h.g, senseOf(h.g), uint64(h.g.clock.Now())
	m, _ := g.labor.Get(id)
	if s.HaulAt[id] > now || !m.Enabled(work.Haul) || g.incapableWork(id).Enabled(work.Haul) {
		return false
	}
	pos, _ := g.positions.Get(id)
	r := g.roomAt(x, y)
	open := r < 0 || r >= len(g.rooms) || g.rooms[r].contents.Cells > 160
	for _, sid := range stacks {
		st, ok := g.stacks.Get(sid)
		if !ok || h.g.sk.content.Items.StackLimit(st.Kind) <= 1 || !open && g.roomAt(st.X, st.Y) == r {
			continue
		}
		if dx, dy, ok := g.haulDest(id, st, 0); ok && pathing.Dist(pos.X, pos.Y, dx, dy) < pathing.Dist(pos.X, pos.Y, x, y) {
			s.HaulAt[id] = now + 1500
			return g.haulToStockpile(id, pos, []entity.EntityID{sid}, 0)
		}
	}
	return false
}

// craftPacks: the pack as a bill uses it (game/sense, CSE-029, 030, 040).
type craftPacks struct{ g *Game }

func (h craftPacks) PackRoom(id entity.EntityID) int { return senseOf(h.g).Gear.Room(id) }
func (h craftPacks) Items() item.Book                { return h.g.sk.content.Items }
func (h craftPacks) Stow(id, stack entity.EntityID, n int) (uint32, bool) {
	s := senseOf(h.g)
	st, ok := h.g.stacks.Get(stack)
	if !ok || !s.Gear.Stow(id, stack, n) {
		return 0, false
	}
	p := s.Packs[id]
	p.Items = slices.Clone(p.Items)
	i := slices.IndexFunc(p.Items, func(e inventory.Entry) bool { return item.SameLoad(e.Stack, st) }) // the entry Stow joined
	if i < 0 {
		return 0, false
	}
	p.Items[i].Unload = true
	s.Packs[id] = p
	return p.Items[i].ID, true
}
func (h craftPacks) Unstow(id entity.EntityID, entry uint32, n int) (entity.EntityID, bool) {
	return senseOf(h.g).Gear.TakeOut(id, entry, n)
}
func (h craftPacks) Settled(id entity.EntityID) { delete(senseOf(h.g).FromPack, id) }

// remapSuspendedBill covers tidy-resume records, including older saves
// without BillIdentity. The normal Tidy owner settles removed loads.
func remapSuspendedBill(g *Game, c command.Command, bid entity.EntityID, stamp command.ConfigEdit) {
	if bid == 0 || c.Kind != command.RemoveBill && c.Kind != command.ReorderBill {
		return
	}
	to := stamp.Index
	if c.Kind == command.RemoveBill {
		to = -1
	}
	resumes := senseOf(g).Resume
	for _, id := range g.pawnIDs {
		if j, ok := resumes[id]; ok {
			if next, changed := craft.RemapBillJob(j, bid, g.craft.Bills.Of(bid), c.Index, to); changed {
				if next.BillIndex < 0 {
					// A cancelled bill has no work to resume; settle the held
					// load and claims at the normal interruption boundary.
					if live, ok := g.jobs.Get(id); ok && live.Kind == job.CleanRoom {
						g.interrupt(id, job.TargetGone)
					} else {
						senseOf(g).Tidy.Forget(id)
					}
				} else {
					resumes[id] = next
				}
			}
		}
	}
}
