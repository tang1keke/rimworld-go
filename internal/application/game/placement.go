// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"cmp"
	"slices"
	"strings"

	"rimworld-go/internal/application/game/axview"
	"rimworld-go/internal/application/game/pathstage"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/terrain"
)

// Placement reasons are player-facing strings shown by the build preview.
const (
	ReasonOutside  = "outside the map"
	ReasonBlocked  = "blocked by a wall"
	ReasonOccupied = "already built here"
	ReasonPlanned  = "already planned here"
	ReasonItem     = "items in the way"
	ReasonUnknown  = "unknown building"
	// ReasonFogged: the tile is unexplored (fog of war, MAPGEN-2).
	ReasonFogged = "unexplored"
	// Bridges (MAPGEN-3).
	ReasonNotBridgeable = "needs water, marsh or mud"
	ReasonOpenSea       = "too deep to bridge (open sea)"
	ReasonNoSupport     = "needs firmer ground than a bridge"
	ReasonBridgeInUse   = "remove what stands on it first"
	ReasonRock          = "rock in the way"
	ReasonTree          = "tree in the way"
	ReasonStuff         = "cannot be built from that"
	ReasonSpot          = "work spot is blocked"
	// Electricity (PLAY-021).
	ReasonNeedsVent = "needs a steam vent"
	ReasonNeedsWall = "must stand in a wall"
	// ReasonSame: the same piece in the same material is already here
	// (a neutral refusal: the Architect skips it silently, PLAY-011).
	ReasonSame = "already that material"
)

// BuildableView is one buildable definition (game/axview).
type BuildableView = axview.Buildable

// Buildables lists every buildable in catalog order.
func Buildables() []BuildableView { return axview.Buildables() }

// StuffID is the command value (command.Command.Stuff) for a material name.
func StuffID(name string) (uint8, bool) {
	if k, ok := stuffByName(name); ok {
		return uint8(k), true
	}
	k, ok := item.ParseKind(name)
	if !ok || !k.IsCarpet() && !construction.OnlyStuff(k) { // AX-3: hay, silver, gold, cloth floors
		return 0, false
	}
	return uint8(k), true
}

// CanPlace reports whether a south-facing blueprint of kind could be
// placed with its top-left at (x, y) now, and why not.
func (g *Game) CanPlace(kind string, x, y int) (bool, string) {
	k, ok := construction.Parse(kind)
	if !ok {
		return false, ReasonUnknown
	}
	return g.canPlaceAt(k, construction.South, x, y)
}

// CanPlaceAt is the full placement rule the Architect preview and
// DesignateBuild share: material, facing and every footprint cell.
func (g *Game) CanPlaceAt(kind, stuff, facing string, x, y int) (bool, string) {
	k, ok := construction.Parse(kind)
	if !ok {
		return false, ReasonUnknown
	}
	s, ok := item.ParseKind(stuff)
	if !ok || !construction.StuffOK(k, s) {
		return false, ReasonStuff
	}
	if p := g.lab.LockedBy("build:" + k.String()); p != "" {
		return false, "needs research: " + p
	}
	return g.canPlaceStuffAt(k, s, parseFacingName(facing), x, y)
}

func parseFacingName(f string) construction.Facing {
	for v := construction.South; v <= construction.West; v++ {
		if v.String() == f {
			return v
		}
	}
	return construction.South
}

// noStuff: no material given (CanPlace, BuildNow, arrivals): the same
// kind on a built piece is then never a swap, only occupied.
const noStuff = item.Kind(255)

// canPlaceAt is canPlaceStuffAt without a material.
func (g *Game) canPlaceAt(k construction.Kind, f construction.Facing, x, y int) (bool, string) {
	return g.canPlaceStuffAt(k, noStuff, f, x, y)
}

// canPlaceStuffAt is the full footprint rule for kind k in stuff facing f
// at (x, y). The same piece in another material is an in-place swap: its
// cells skip the occupied and blocked checks; in the same material it is
// the neutral ReasonSame (PLAY-011).
func (g *Game) canPlaceStuffAt(k construction.Kind, stuff item.Kind, f construction.Facing, x, y int) (bool, string) {
	swap, same := g.swapCheck(k, stuff, f, x, y)
	if same {
		return false, ReasonSame
	}
	cells, spot, hasSpot := construction.Footprint(k, f, x, y)
	for i, c := range cells { // a watermill's wheel goes in the water (game/industry, AX-4)
		if ok, r := g.canPlaceCell(k, stuff, c[0], c[1], swap != 0); !ok && (r != ReasonWater || !construction.WheelCell(k, i)) {
			return false, r
		}
	}
	if k == construction.GeothermalGenerator && !g.ventOrigin(x, y) {
		return false, ReasonNeedsVent // exactly over a steam vent, nowhere else
	} else if ok, r := g.br.ind.Mill(industryHost{g}).Place(k, f, x, y); !ok {
		return false, r // the wheel wholly in a river's moving water
	}
	if k.WallHung() && !hangsOn(g, f, x, y) {
		return false, ReasonNeedsWall // A2: a wall torch or lamp hangs on the wall behind it
	}
	if swap != 0 {
		return true, "" // the piece already stands there, spot and all
	}
	if hasSpot {
		sx, sy := spot[0], spot[1]
		if !g.grid.InBounds(sx, sy) || !g.grid.Walkable(sx, sy) || g.blockingFrameAt(sx, sy) != 0 {
			return false, ReasonSpot
		}
	}
	// a new blocker must not cover an existing bench's work spot
	if construction.DefOf(k).BlocksMove {
		for _, c := range cells {
			if g.isWorkSpot(c[0], c[1]) {
				return false, ReasonSpot
			}
		}
	}
	return true, ""
}

func (g *Game) isWorkSpot(x, y int) bool {
	check := func(k construction.Kind, f construction.Facing, bx, by int) bool {
		_, s, ok := construction.Footprint(k, f, bx, by)
		return ok && s[0] == x && s[1] == y
	}
	for _, id := range g.bldgIDs {
		if b, ok := g.bldgs.Get(id); ok && check(b.Kind, b.Facing, b.X, b.Y) {
			return true
		}
	}
	for _, id := range g.frameIDs {
		if fr, ok := g.frames.Get(id); ok && check(fr.Kind, fr.Facing, fr.X, fr.Y) {
			return true
		}
	}
	return false
}

// canPlace is the one-cell rule for a new piece of kind k at (x, y).
func (g *Game) canPlace(k construction.Kind, x, y int) (bool, string) {
	return g.canPlaceCell(k, noStuff, x, y, false)
}

// canPlaceCell is the one-cell rule for kind k in stuff (noStuff: its
// default); swap: the cell holds the piece an in-place swap converts, so
// it is neither occupied nor blocked.
func (g *Game) canPlaceCell(k construction.Kind, stuff item.Kind, x, y int, swap bool) (bool, string) {
	if !g.grid.InBounds(x, y) {
		return false, ReasonOutside
	}
	if g.fogged(x, y) { // fog.go: nothing is built in the dark
		return false, ReasonFogged
	}
	if g.scenarioForbids(k) { // setup.go: the scenario disallows it (NG-1)
		return false, ReasonScenario
	}
	// a geothermal generator is built over a steam vent (PLAY-021), the one
	// piece that may stand on a natural feature
	onVent := k == construction.GeothermalGenerator && g.ventCovers(x, y)
	if g.naturalAt(x, y) && !onVent { // setup_mapgen.go: nothing else goes on a steam vent
		return false, ReasonNatural
	}
	def := construction.DefOf(k)
	layer := def.Layer
	rep := g.replaceTarget(k, x, y) // a door or gate may stand where a wall or fence does
	if swap {
		rep = g.layerBldgAt(x, y, layer) // the swapped piece stands here (PLAY-011)
	}
	if occ := g.layerBldgAt(x, y, layer); rep == 0 && occ != 0 && !(onVent && g.naturalBldg(occ)) {
		return false, ReasonOccupied
	}
	if g.layerFrameAt(x, y, layer) != 0 {
		return false, ReasonPlanned
	}
	if terrain.IsRockWall(g.terr.At(x, y)) {
		return false, ReasonRock
	}
	if def.Foundation { // bridge.go: a bridge goes over water, marsh or mud, never the sea
		if ok, r := g.bridgePlacement(x, y); !ok {
			return false, r
		}
	} else if wades := k == construction.WaterproofConduit && g.terr.At(x, y) == terrain.ShallowWater; wades {
		// AX-4: a waterproof conduit runs over shallow water
	} else if ok, r := g.waterPlacement(x, y); !ok { // water.go: nothing but a bridge is built on water
		return false, r
	} else if ok, r := g.supportPlacement(k, stuff, x, y); !ok { // bridge.go: a deck holds light things only
		return false, r
	}
	if def.Foundation {
		if g.layerBlockerAt(x, y) != 0 { // never under a standing wall
			return false, ReasonBlocked
		}
	} else if layer == construction.LayerConduit {
		// conduits run under walls, doors and benches on a layer of their
		// own (PLAY-021): the walkability a piece on the object layer needs
		// does not apply. Rock, water and natural features were refused
		// above.
	} else if layer == construction.LayerFloor {
		// floors go under furniture, even benches that block the way, but
		// never into a wall, a fence post or a grave (SIM-028)
		if g.floorBarrierAt(x, y) {
			return false, ReasonBlocked
		}
	} else if rep == 0 && !g.grid.Walkable(x, y) {
		return false, ReasonBlocked
	}
	if k.WallMounted() && rep == 0 && !g.wallGapAt(x, y) {
		return false, ReasonNeedsWall // a cooler or vent fills a wall (or a gap in one), like a door
	}
	if pid := g.plantAt(x, y); pid != 0 {
		if p, _ := g.plants.Get(pid); plant.DefOf(p.Species).Trunk && p.Species != plant.Cactus {
			return false, ReasonTree
		}
	}
	if construction.DefOf(k).BlocksMove && g.itemAt(x, y) != 0 {
		return false, ReasonItem
	}
	return true, ""
}

// replaceTarget is the wall, fence, door or gate a door or gate of kind
// k placed at (x, y) would replace (0: none). Same kind over same kind
// is not a replacement. A cooler or vent (WallMounted) fills a wall the
// same way, and replaces nothing but a wall.
func (g *Game) replaceTarget(k construction.Kind, x, y int) entity.EntityID {
	if !k.IsDoor() && k != construction.FenceGate && !k.WallMounted() {
		return 0
	}
	bid := g.layerBldgAt(x, y, construction.LayerObject)
	b, ok := g.bldgs.Get(bid)
	if !ok || b.Kind == k {
		return 0
	}
	switch {
	case k.WallMounted():
		if b.Kind == construction.Wall {
			return bid
		}
	case b.Kind == construction.Wall, b.Kind == construction.Fence, b.Kind.IsDoor(), b.Kind == construction.FenceGate:
		return bid
	}
	return 0
}

// wallGapAt reports (x, y) set between two solid pieces on one axis (walls,
// doors, fences, gates or rock, built or planned): a gap in a wall line.
func (g *Game) wallGapAt(x, y int) bool {
	return g.solidAt(x-1, y) && g.solidAt(x+1, y) || g.solidAt(x, y-1) && g.solidAt(x, y+1)
}

// ventCovers reports a steam vent covering (x, y).
func (g *Game) ventCovers(x, y int) bool {
	sz := construction.DefOf(construction.SteamVent).Size
	for _, v := range g.ventList() { // vents.go: cached top-left cells
		if x >= v[0] && x < v[0]+sz[0] && y >= v[1] && y < v[1]+sz[1] {
			return true
		}
	}
	return false
}

// ventOrigin reports a steam vent whose top-left cell is (x, y): a
// geothermal generator of the vent's size placed there covers it exactly.
func (g *Game) ventOrigin(x, y int) bool {
	for _, v := range g.ventList() {
		if v[0] == x && v[1] == y {
			return true
		}
	}
	return false
}

// naturalBldg reports building id is a natural feature (a steam vent).
func (g *Game) naturalBldg(id entity.EntityID) bool {
	b, ok := g.bldgs.Get(id)
	return ok && isNatural(b.Kind)
}

// AutoFacingAt is the facing a piece of kind placed at (x, y) with the
// player's facing would get (doors and gates face along their walls and
// fences, PLAY-011); read-only, for the Architect ghost.
func (g *Game) AutoFacingAt(kind, facing string, x, y int) string {
	k, ok := construction.Parse(kind)
	if !ok || !autoOriented(k) {
		return facing
	}
	return g.autoFacing(k, x, y, parseFacingName(facing)).String()
}

// autoOriented: doors and fence gates face along their walls or fences; a
// cooler (PLAY-021) or vent (TEMP-0) faces across its wall (WallFacing).
func autoOriented(k construction.Kind) bool {
	return k.IsDoor() || k == construction.FenceGate || k.WallMounted() || k.WallHung()
}

// orientPiece: a piece a door or gate lines up with (wall, door, fence,
// gate).
func orientPiece(k construction.Kind) bool {
	switch k {
	case construction.Wall, construction.Door, construction.Autodoor, construction.Fence, construction.FenceGate,
		construction.OrnateDoor, construction.AnimalFlap:
		return true
	}
	return false
}

// solidAt reports a neighbour a door or gate lines up with: a wall, door,
// fence or gate on the object layer, built or planned, or natural rock.
func (g *Game) solidAt(x, y int) bool {
	if !g.grid.InBounds(x, y) {
		return false
	}
	if terrain.IsRockWall(g.terr.At(x, y)) {
		return true
	}
	if bid := g.layerBldgAt(x, y, construction.LayerObject); bid != 0 {
		if b, ok := g.bldgs.Get(bid); ok && orientPiece(b.Kind) {
			return true
		}
	}
	if fid := g.layerFrameAt(x, y, construction.LayerObject); fid != 0 {
		if fr, ok := g.frames.Get(fid); ok && orientPiece(fr.Kind) {
			return true
		}
	}
	return false
}

// autoFacing is the facing a door or gate of kind k at (x, y) takes: it
// spans the axis with more solid neighbours (east+west: south, art "ew";
// north+south: east, art "ns"). A tie keeps prefer, the current facing,
// so a piece never flips back and forth (hysteresis). Other kinds keep
// prefer. Neighbours are read in fixed N, E, S, W order; no RNG.
func (g *Game) autoFacing(k construction.Kind, x, y int, prefer construction.Facing) construction.Facing {
	if !autoOriented(k) {
		return prefer
	}
	for i := 0; i < 4 && k.WallHung() && !hangsOn(g, prefer, x, y); i++ { // A2: it faces away from its wall
		prefer = (prefer + 1) % 4
	}
	if k.WallHung() {
		return prefer
	}
	h, v := 0, 0
	if g.solidAt(x, y-1) {
		v++
	}
	if g.solidAt(x+1, y) {
		h++
	}
	if g.solidAt(x, y+1) {
		v++
	}
	if g.solidAt(x-1, y) {
		h++
	}
	if k.WallMounted() {
		return construction.WallFacing(h, v, prefer)
	}
	switch {
	case h > v:
		return construction.South
	case v > h:
		return construction.East
	}
	return prefer
}

// reorientAround re-evaluates the doors and gates (built and planned) on
// the four orthogonal neighbours of (x, y) after that cell changed; O(1).
func (g *Game) reorientAround(x, y int) {
	for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} { // N, E, S, W
		g.reorientAt(x+d[0], y+d[1])
	}
}

// reorientAt re-faces the door or gate building and frame on (x, y); a
// piece is written only when its facing changes.
func (g *Game) reorientAt(x, y int) {
	if !g.grid.InBounds(x, y) {
		return
	}
	if bid := g.layerBldgAt(x, y, construction.LayerObject); bid != 0 {
		if b, ok := g.bldgs.Get(bid); ok && autoOriented(b.Kind) {
			if f := g.autoFacing(b.Kind, x, y, b.Facing); f != b.Facing {
				b.Facing = f
				g.bldgs.Set(bid, b)
				g.structVer++ // SIM-029: link/autotile caches
			}
		}
	}
	if fid := g.layerFrameAt(x, y, construction.LayerObject); fid != 0 {
		if fr, ok := g.frames.Get(fid); ok && autoOriented(fr.Kind) {
			if f := g.autoFacing(fr.Kind, x, y, fr.Facing); f != fr.Facing {
				fr.Facing = f
				g.frames.Set(fid, fr)
				g.structVer++
			}
		}
	}
}

// reorientFootprint calls reorientAround for every cell of a wall, door,
// fence or gate of kind k that appeared or went away (other kinds change
// nothing a door lines up with).
func (g *Game) reorientFootprint(k construction.Kind, f construction.Facing, x, y int) {
	if !orientPiece(k) {
		return
	}
	cells, _, _ := construction.Footprint(k, f, x, y)
	for _, c := range cells {
		g.reorientAround(c[0], c[1])
	}
}

// orientDoors gives every door (built or planned) of an older save the
// facing of its neighbours, once on load; a tie keeps the stored south.
// Gates keep their player-chosen facing.
func (g *Game) orientDoors() {
	for _, id := range g.bldgIDs {
		if b, ok := g.bldgs.Get(id); ok && b.Kind.IsDoor() {
			if f := g.autoFacing(b.Kind, b.X, b.Y, b.Facing); f != b.Facing {
				b.Facing = f
				g.bldgs.Set(id, b)
			}
		}
	}
	for _, id := range g.frameIDs {
		if fr, ok := g.frames.Get(id); ok && fr.Kind.IsDoor() {
			if f := g.autoFacing(fr.Kind, fr.X, fr.Y, fr.Facing); f != fr.Facing {
				fr.Facing = f
				g.frames.Set(id, fr)
			}
		}
	}
}

// ReplacesAt names what a piece of kind in stuff would replace at (x, y):
// a door or gate over a wall or fence gives its name ("wall"); the same
// piece in another material gives the swap ("wood wall → steel",
// PLAY-011); "" otherwise. Read-only, for the Architect ghost.
func (g *Game) ReplacesAt(kind, stuff string, x, y int) string {
	k, ok := construction.Parse(kind)
	if !ok {
		return ""
	}
	if bid := g.replaceTarget(k, x, y); bid != 0 {
		b, _ := g.bldgs.Get(bid)
		return construction.DefOf(b.Kind).Name
	}
	s, ok := item.ParseKind(stuff)
	if !ok || !g.grid.InBounds(x, y) {
		return ""
	}
	b, ok := g.bldgs.Get(g.layerBldgAt(x, y, construction.DefOf(k).Layer))
	if !ok {
		return ""
	}
	if swap, _ := g.swapCheck(k, s, b.Facing, x, y); swap != 0 {
		return stuffWord(b.Stuff) + " " + construction.DefOf(b.Kind).Name + " → " + construction.SwapTo(b.Kind, k, stuffWord(s))
	}
	return ""
}

// stuffWord is a material's short label: "granite" for granite blocks,
// "cloth" for a cloth carpet.
func stuffWord(s item.Kind) string {
	w := strings.TrimSuffix(s.String(), " carpet")
	return strings.TrimSuffix(w, " blocks")
}

// swapCheck: the same piece of kind k already stands at origin (x, y)
// with the same footprint (and facing, for a multi-tile kind; doors and
// gates face automatically), alone on its cells and with no frame
// planned there. swap is that building when stuff is another valid
// material; same reports it is already of stuff. A missing material
// (noStuff) is neither.
func (g *Game) swapCheck(k construction.Kind, stuff item.Kind, f construction.Facing, x, y int) (swap entity.EntityID, same bool) {
	if stuff == noStuff || !k.Valid() || !g.grid.InBounds(x, y) {
		return 0, false
	}
	def := construction.DefOf(k)
	bid := g.layerBldgAt(x, y, def.Layer)
	b, ok := g.bldgs.Get(bid)
	if !ok || !construction.Replaces(b.Kind, k) || b.X != x || b.Y != y { // AX-3: a floor over any floor
		return 0, false
	}
	if !def.Rotatable {
		f = construction.South
	}
	if multiTile(k) && b.Facing != f {
		return 0, false
	}
	cells, _, _ := construction.Footprint(k, b.Facing, x, y)
	for _, c := range cells {
		if g.layerBldgAt(c[0], c[1], def.Layer) != bid || g.layerFrameAt(c[0], c[1], def.Layer) != 0 {
			return 0, false
		}
	}
	if construction.SameFloor(b.Kind, b.Stuff, k, stuff) {
		return 0, true
	}
	if construction.StuffOK(k, stuff) {
		return bid, false
	}
	return 0, false
}

// multiTile: kind k covers more than one cell.
func multiTile(k construction.Kind) bool {
	s := construction.DefOf(k).Size
	return s[0] > 1 || s[1] > 1
}

// swapFrameFor is the pending swap frame that converts building bid (0:
// none); O(1) through the frame index at its origin.
func (g *Game) swapFrameFor(bid entity.EntityID) entity.EntityID {
	b, ok := g.bldgs.Get(bid)
	if !ok {
		return 0
	}
	fid := g.layerFrameAt(b.X, b.Y, construction.DefOf(b.Kind).Layer)
	if fr, ok := g.frames.Get(fid); ok && fr.Swaps == bid {
		return fid
	}
	return 0
}

// releaseSwap turns the swap frame of building bid into an ordinary
// blueprint, because the building is going away (deconstructed, smashed or
// moved): it will be built new, components and all.
func (g *Game) releaseSwap(bid entity.EntityID) {
	fid := g.swapFrameFor(bid)
	if fid == 0 {
		return
	}
	fr, _ := g.frames.Get(fid)
	fr.Swaps, fr.SwapNewRecipe = 0, false
	fr.CompNeed = construction.ComponentCost(fr.Kind)
	g.frames.Set(fid, fr)
}

// completeSwap finishes swap frame id: the same building takes the new
// material at full hit points, keeping its facing, owners, bills and
// contents; the old material is refunded as a deconstruction would.
func (g *Game) completeSwap(id entity.EntityID, fr construction.Frame, b construction.Building) {
	g.frames.Delete(id)
	kept := g.frameIDs[:0]
	for _, fid := range g.frameIDs {
		if fid != id {
			kept = append(kept, fid)
		}
	}
	g.frameIDs = kept
	old := b
	b.Kind, b.Stuff, b.Tint, b.Damage, b.Ruin, b.Ancient = fr.Kind, fr.Stuff, fr.Tint, 0, false, false
	b.MaterialBasis.Primary = item.MaterialCurrent
	if old.Kind != fr.Kind {
		b.MaterialBasis.Secondary = item.MaterialCurrent
		refundSecondary(g, old)
	}
	g.bldgs.Set(fr.Swaps, b)
	g.markRoomsDirty() // stone walls change beauty and impressiveness
	g.structVer++      // SIM-029: the tint changes
	r := refundOf(old) // setup_mapgen.go: a ruin gives half
	if r <= 0 {
		return
	}
	g.dropStack(refundStuff(old), r, old.X, old.Y)
	if !construction.DefOf(old.Kind).BlocksMove {
		return
	}
	cells, _, _ := construction.Footprint(old.Kind, old.Facing, old.X, old.Y)
	g.clearItemsFrom(old.X, old.Y, cells) // defense.go: not inside the wall
	if g.itemAt(old.X, old.Y) != 0 {
		g.message(old.X, old.Y, "No room to drop the %s from the old %s.", refundStuff(old), construction.DefOf(old.Kind).Name)
	}
}

// fillSwapView sets a building view's pending swap: the new material and
// the percent of its work done.
func (g *Game) fillSwapView(bv *BuildingView, id entity.EntityID) {
	fr, ok := g.frames.Get(g.swapFrameFor(id))
	if !ok {
		return
	}
	total := max(1, construction.WorkFor(fr.Kind, fr.Stuff))
	bv.SwapTo = construction.SwapToName(bv.Kind, fr.Kind, fr.Stuff) // AX-3: or the new floor
	bv.SwapPct = min(100, max(0, (total-fr.WorkLeft)*100/total))
}

// replacedStanding is the piece frame fr replaces while it still stands
// (0: none, the frame may be built).
func (g *Game) replacedStanding(fr construction.Frame) entity.EntityID {
	if fr.Replaces == 0 {
		return 0
	}
	if g.bldgs.Has(fr.Replaces) {
		return fr.Replaces
	}
	cells, _, _ := construction.Footprint(fr.Kind, fr.Facing, fr.X, fr.Y)
	for _, c := range cells[1:] { // A2: an ornate door's second cell
		if bid := g.layerBldgAt(c[0], c[1], construction.LayerObject); bid != 0 {
			return bid
		}
	}
	return 0
}

// hangsOn reports a wall (built or planned) or rock behind a wall-hung
// piece facing f at (x, y) (A2).
func hangsOn(g *Game, f construction.Facing, x, y int) bool {
	bx, by := construction.Behind(f, x, y)
	if !g.grid.InBounds(bx, by) || terrain.IsRockWall(g.terr.At(bx, by)) {
		return g.grid.InBounds(bx, by)
	}
	b, _ := g.bldgs.Get(g.layerBldgAt(bx, by, construction.LayerObject))
	fr, _ := g.frames.Get(g.layerFrameAt(bx, by, construction.LayerObject))
	return g.layerBldgAt(bx, by, construction.LayerObject) != 0 && b.Kind == construction.Wall ||
		g.layerFrameAt(bx, by, construction.LayerObject) != 0 && fr.Kind == construction.Wall
}

// replaceWhy is the build refusal while the old piece stands ("" when
// the frame is free to build).
func (g *Game) replaceWhy(fr construction.Frame) string {
	bid := g.replacedStanding(fr)
	if bid == 0 {
		return ""
	}
	b, _ := g.bldgs.Get(bid)
	return "The " + construction.DefOf(b.Kind).Name + " must come down first"
}

// unmarkReplaced clears the deconstruct mark a replacing frame set, when
// the frame is cancelled.
func (g *Game) unmarkReplaced(fr construction.Frame) {
	if !fr.ReplaceMarked || fr.Replaces == 0 {
		return
	}
	if b, ok := g.bldgs.Get(fr.Replaces); ok && b.Deconstruct {
		b.Deconstruct = false
		g.bldgs.Set(fr.Replaces, b)
	}
}

// cancelReplacing cancels the frame that replaces building bid (its
// deconstruct mark was cleared).
func (g *Game) cancelReplacing(bid entity.EntityID) {
	for _, fid := range append([]entity.EntityID(nil), g.frameIDs...) {
		if fr, ok := g.frames.Get(fid); ok && fr.Replaces == bid {
			g.cancelFrame(fid)
		}
	}
}

// floorBarrierAt: (x, y) holds, or is planned to hold, an object no
// floor goes under: a wall, cooler, vent, fence or gate, or a dug grave
// (construction.Kind.FloorBarrier).
func (g *Game) floorBarrierAt(x, y int) bool {
	barrier := construction.Kind.FloorBarrier
	if bid := g.layerBldgAt(x, y, construction.LayerObject); bid != 0 {
		if b, _ := g.bldgs.Get(bid); barrier(b.Kind) {
			return true
		}
	}
	if fid := g.layerFrameAt(x, y, construction.LayerObject); fid != 0 {
		if fr, _ := g.frames.Get(fid); barrier(fr.Kind) {
			return true
		}
	}
	return false
}

func (g *Game) placeFrame(kind construction.Kind, x, y int) {
	g.placeFrameStuff(kind, item.Wood, construction.South, x, y)
}

// CanPlaceStuff is CanPlace plus the material check.
func (g *Game) CanPlaceStuff(kind, stuff string, x, y int) (bool, string) {
	k, ok := construction.Parse(kind)
	if !ok {
		return false, ReasonUnknown
	}
	s, ok := item.ParseKind(stuff)
	if !ok || !construction.StuffOK(k, s) {
		return false, ReasonStuff
	}
	swap, same := g.swapCheck(k, s, construction.South, x, y)
	if same {
		return false, ReasonSame
	}
	return g.canPlaceCell(k, s, x, y, swap != 0)
}

func (g *Game) placeFrameStuff(kind construction.Kind, stuff item.Kind, f construction.Facing, x, y int) {
	if !kind.Valid() || kind.Planned() || construction.DefOf(kind).Unbuildable || !construction.StuffOK(kind, stuff) { // AX-0 gate
		return
	}
	if !construction.DefOf(kind).Rotatable && !kind.IsDoor() {
		f = construction.South // a door's facing is stored: it follows its walls (PLAY-011)
	}
	f = g.autoFacing(kind, x, y, f) // the player's facing only breaks a tie
	if ok, _ := g.canPlaceStuffAt(kind, stuff, f, x, y); !ok {
		return
	}
	swap, _ := g.swapCheck(kind, stuff, f, x, y)
	if b, ok := g.bldgs.Get(swap); ok {
		f = b.Facing // a swap keeps the piece as it stands
	}
	id := g.entities.Next()
	g.frameIDs = append(g.frameIDs, id)
	fr := construction.Frame{
		Kind:     kind,
		Stuff:    stuff,
		Facing:   f,
		X:        x,
		Y:        y,
		Need:     construction.CostFor(kind, stuff), // A2: ten times for a silver, gold or jade wall
		CompNeed: construction.ComponentCost(kind),  // delivered after the material (haul_route.go)
		WorkLeft: construction.WorkFor(kind, stuff),
	}
	if swap != 0 {
		fr.Swaps = swap // converted in place: nothing comes down (PLAY-011)
		old, _ := g.bldgs.Get(swap)
		fr = construction.SetSwapRecipe(fr, old)
	} else if cells, _, _ := construction.Footprint(kind, f, x, y); len(cells) > 0 {
		for i, c := range cells { // A2: a 2-wide ornate door takes down a piece per cell
			if rep := g.replaceTarget(kind, c[0], c[1]); rep != 0 {
				if b, _ := g.bldgs.Get(rep); !b.Deconstruct {
					b.Deconstruct, b.WorkLeft = true, construction.DeconstructTicks(b.Kind)
					g.bldgs.Set(rep, b)
					fr.ReplaceMarked = fr.ReplaceMarked || i == 0
				}
				fr.Replaces = cmp.Or(fr.Replaces, rep) // the old piece comes down first
			}
		}
	}
	g.frames.Set(id, fr)
	g.noteFrame(id)                    // indexes.go
	g.reorientFootprint(kind, f, x, y) // a planned wall already turns the doors beside it
	if kind.Instant() {
		g.completeFrame(id, fr) // a marking: nothing to haul or build
	}
}

// ejectCreatures moves every creature standing on cells, a footprint that
// just became blocked, out of it (pathstage.StepOut), over ground it can
// walk (displacedQuery).
func (g *Game) ejectCreatures(cells [][2]int) {
	for _, c := range cells {
		g.within(c[0], c[1], 0, ckAll, func(id entity.EntityID, p Position) {
			x, y, ok := pathstage.StepOut(displacedQuery(g, id), p.X, p.Y, cells)
			if !ok { // fenced in on every side: onto the fence rather than into the wall
				x, y, ok = pathstage.StepOut(g.grid, p.X, p.Y, cells)
			}
			if ok {
				displace(g, id, Position{X: x, Y: y})
			}
		})
	}
}

// displacedQuery is the ground creature id may be moved to off a cell that
// is gone: livestock stay behind fences and raiders out of doors, people
// keep off animal flaps. A carried animal goes where its carrier goes.
func displacedQuery(g *Game, id entity.EntityID) pathing.Query {
	if a := g.animals.Ref(id); a != nil && g.care.Carry.Carrier(id) == 0 {
		return g.animalPathQuery(g.gatesOpen(id, a.SnapshotRef()), false)
	}
	if g.isRaider(id) {
		return g.hostileMap()
	}
	return colonistGrid(g)
}

// displace puts creature id on to, off ground that is gone. Its old path
// does not start there: an animal drops it, a raider or visitor walks on
// from to. Known: a colonist pushed out in mid-walk keeps its path (SIM-176).
// The creature index allows for one step a tick, not for this on top of it.
func displace(g *Game, id entity.EntityID, to Position) {
	g.positions.Set(id, to)
	g.invalidateCreatures()
	if a, ok := g.animals.Get(id); ok {
		a.Path, a.PathI = nil, 0
		g.animals.Set(id, a)
	} else if j, _ := g.jobs.Get(id); j.State == job.Goto && j.PathI < len(j.Path) && !slices.Contains(g.pawnIDs, id) {
		tx, ty := walkTarget(j)
		path, ok := g.pathTo(id, tx, ty)
		g.jobs.Set(id, pathstage.Rewalk(j, path, ok))
	}
}

func (g *Game) markDeconstruct(x1, y1, x2, y2 int, on bool) {
	minX, minY, maxX, maxY := normalizeRect(x1, y1, x2, y2)
	markDeconstructWhere(g, minX, minY, maxX, maxY, on, anyLayer)
}

// anyLayer: markDeconstructWhere takes every layer.
const anyLayer = construction.Layer(255)

// markDeconstructWhere marks the pieces of layer (anyLayer: all; AX-1
// remove floor: floors) in the normalized rectangle.
func markDeconstructWhere(g *Game, minX, minY, maxX, maxY int, on bool, layer construction.Layer) {
	var erase []entity.EntityID
	defer func() {
		for _, id := range erase {
			g.removeBuilding(id) // markings are simply erased
		}
	}()
	for _, id := range g.bldgIDs {
		b, ok := g.bldgs.Get(id)
		if !ok || b.X < minX || b.X > maxX || b.Y < minY || b.Y > maxY || g.fogged(b.X, b.Y) || layer != anyLayer && construction.DefOf(b.Kind).Layer != layer {
			continue
		}
		if b.Deconstruct == on || on && b.Hostile { // MAP-13: a settlement's turret only comes down by force
			continue
		}
		if on && isNatural(b.Kind) {
			g.refuseNatural(b) // setup_mapgen.go: a steam vent stays
			continue
		}
		if on && b.Kind.Instant() && !construction.DefOf(b.Kind).Placed { // a pod shell is salvaged, not erased
			erase = append(erase, id)
			continue
		}
		if on && g.graveFilled(id) {
			continue // someone lies there (burial.go)
		}
		if on && g.bridgeInUse(b) {
			g.refuseBridge(b) // bridge_remove.go: clear the deck first
			continue
		}
		b.Deconstruct, b.Uninstall = on, b.Uninstall && !on // AX-1: a deconstruct mark replaces an uninstall one
		if on {
			b.WorkLeft = construction.DeconstructTicks(b.Kind)
			if b.Occupant != 0 {
				b.WorkLeft = casketOpenWork // casket.go: a sealed casket is opened first
			}
		}
		g.bldgs.Set(id, b)
		if !on {
			g.cancelReplacing(id) // a door or gate waiting for this piece is dropped
		}
	}
}

func normalizeRect(x1, y1, x2, y2 int) (int, int, int, int) {
	return min(x1, x2), min(y1, y2), max(x1, x2), max(y1, y2)
}

// removeBuilding deletes a completed building, refunds wood and frees
// its tile and bed claim.
func (g *Game) removeBuilding(id entity.EntityID) { g.removeBuildingAs(id, true) }

// removeBuildingAs is removeBuilding; refund false gives nothing back (a
// piece lost with the bridge under it, bridge_remove.go).
func (g *Game) removeBuildingAs(id entity.EntityID, refund bool) {
	b, ok := g.bldgs.Get(id)
	if !ok {
		return
	}
	if roomWall(b.Kind) || b.Kind == construction.Column {
		noteRoofLoss(g, b.X, b.Y)
	}
	g.releaseSwap(id) // a pending material change becomes a new build
	if carrier, held := g.reserve.EntityOwner(id); held {
		if j, ok := g.jobs.Get(carrier); ok && j.Kind == job.Rescue && j.Dest == id {
			g.interrupt(carrier, job.TargetGone)
		}
	}
	g.bldgs.Delete(id)
	g.reserve.ReleaseTarget(id) // RES-1: its claimants' jobs find it gone
	delete(g.fuel, id)
	delete(g.banked, id)
	if g.tanks != nil {
		g.tanks.Gone(id, b.X, b.Y) // game/aqua (FISH-*)
	}
	if b.Kind == construction.DryingRack || b.Kind == construction.FermentingBarrel { // PRD-4: the barrel's wort too
		_, spot, _ := construction.Footprint(b.Kind, b.Facing, b.X, b.Y)
		g.craft.Drying.Empty(id, spot[0], spot[1])
	}
	kept := g.bldgIDs[:0]
	for _, bid := range g.bldgIDs {
		if bid != id {
			kept = append(kept, bid)
		}
	}
	g.bldgIDs = kept
	if construction.DefOf(b.Kind).BlocksMove {
		cells, _, _ := construction.Footprint(b.Kind, b.Facing, b.X, b.Y)
		for _, c := range cells {
			g.grid.SetWalkable(c[0], c[1], g.cellWalkable(c[0], c[1]))
			g.fogOpen(c[0], c[1]) // fog.go: a wall taken down may open a sealed room
		}
	}
	if construction.DefOf(b.Kind).Foundation {
		g.foundationGone(b) // bridge_remove.go: footing, creatures and loose things
	}
	g.craft.Bills.Forget(id)
	g.liftShelf(b) // zones.go (PRD-4): a shelf's storage goes with it
	g.markRoomsDirty()
	g.structVer++ // SIM-029: link/autotile caches
	g.reorientFootprint(b.Kind, b.Facing, b.X, b.Y)
	travelOf(g).Gone(id, b) // game/travel (AX-9): a casket breaks open, a pod spills
	for _, c := range []uint64{b.Claimant, b.Claimant2} {
		if c != 0 {
			delete(g.sleptAt, entity.EntityID(c))
		}
	}
	if !refund {
		return
	}
	if r := refundOf(b); r > 0 { // setup_mapgen.go: a ruin gives half
		x, y := g.refundCell(b, refundStuff(b))
		g.dropStack(refundStuff(b), r, x, y)
	}
	refundSecondary(g, b)
}

// refundSecondary refunds only the old recipe's verified paid inputs.
func refundSecondary(g *Game, b construction.Building) {
	components, extras := construction.PaidSecondary(b)
	if n := components / 2; n > 0 {
		x, y := g.refundCell(b, item.Components)
		g.dropStack(item.Components, n, x, y)
	}
	if b.Kind != construction.Flagstone {
		for _, c := range extras {
			if c.N/2 > 0 {
				g.dropStack(c.Item, c.N/2, b.X, b.Y)
			}
		}
	}
}

// refundCell is where the refund of a removed building b lands: its own
// cell, except for a conduit taken down from under a wall or bench (the
// cell stays blocked, PLAY-021), whose refund spills to the nearest free
// cell beside it instead of lying inside the wall.
func (g *Game) refundCell(b construction.Building, k item.Kind) (int, int) {
	if construction.DefOf(b.Kind).Layer != construction.LayerConduit || g.grid.Walkable(b.X, b.Y) {
		return b.X, b.Y
	}
	if x, y, ok := g.spillTile(k, b.X, b.Y); ok { // tick.go: the nearest dry walkable cell with room
		return x, y
	}
	return b.X, b.Y
}

// migrateConstructionBasis is invoked on each restored old map before
// indexes are warmed. Frame progress and physical deliveries are retained.
func migrateConstructionBasis(g *Game, version int) {
	construction.MigrateMaterialBasis(version, g.frames, g.bldgs, g.stacks, g.frameIDs, g.bldgIDs, g.itemIDs)
}
