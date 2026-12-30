// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func init() { Scenes["paths"] = Paths }

func opinionPairSelector(pairs ...[2]uint64) []byte {
	var b []byte
	for _, p := range pairs {
		b = binary.LittleEndian.AppendUint64(b, p[0])
		b = binary.LittleEndian.AppendUint64(b, p[1])
	}
	return b
}

func pathRequestSelector(reach uint32, withReach bool, reqs ...modapi.PawnPathRequest) []byte {
	var b []byte
	if withReach {
		b = binary.LittleEndian.AppendUint32(b, reach)
	}
	for _, r := range reqs {
		b = binary.LittleEndian.AppendUint64(b, r.Pawn)
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Destination.X))
		b = binary.LittleEndian.AppendUint32(b, uint32(r.Destination.Y))
	}
	return b
}

func exitAccessSelector(sel modapi.ExitAccessSelection) ([]byte, error) {
	mode, err := cbor.CanonicalEncOptions().EncMode()
	if err != nil {
		return nil, err
	}
	return mode.Marshal(sel)
}

// Paths plays the scene of facets 95, 97, 101, 102, 108 and 109: a mined cell,
// a mine mark, ore that comes into view, a wall, a roof, a door locked on the
// way, two people who insult each other, a path to a closed room, a sapper
// hole in a wall, a fire and a threat beside the way.
func Paths(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	if !g.SetGround(0, 0, 39, 29, "soil", "", "") {
		return fmt.Errorf("soil")
	}
	// Rocks: one plain granite rock near home, one steel ore near home, one gold ore far from home.
	if !g.SetGround(14, 10, 14, 10, "rock", "granite", "") ||
		!g.SetGround(15, 10, 15, 10, "rock", "slate", "steel") ||
		!g.SetGround(32, 22, 32, 22, "rock", "marble", "gold") {
		return fmt.Errorf("rocks")
	}
	ada, err := g.SpawnNamedPawn(10, 10, "Ada")
	if err != nil {
		return err
	}
	bo, err := g.SpawnNamedPawn(11, 10, "Bo")
	if err != nil {
		return err
	}
	g.SetNeeds(ada, 1<<20, 1<<20)
	g.SetNeeds(bo, 1<<20, 1<<20)
	g.SetWork(ada, work.Mine, true)
	g.SetWork(bo, work.Construct, true)

	// A loose chunk gives tactical cover in Ada's block.
	if _, err := g.SpawnStack(item.ChunkOf(geology.Granite), 1, 12, 10); err != nil {
		return err
	}

	// Build a closed room at x=20..24, y=8..12 with a door at (20, 10).
	for y := 8; y <= 12; y++ {
		for x := 20; x <= 24; x++ {
			if x != 20 && x != 24 && y != 8 && y != 12 {
				continue
			}
			kind := "wall"
			if x == 20 && y == 10 {
				kind = "door"
			}
			if !g.BuildNow(kind, "wood", "south", x, y) {
				return fmt.Errorf("build %s at %d,%d", kind, x, y)
			}
		}
	}
	var doorID, wallID uint64
	for _, b := range g.World().Buildings {
		if b.X == 20 && b.Y == 10 {
			doorID = uint64(b.ID)
		}
		if b.X == 20 && b.Y == 9 {
			wallID = uint64(b.ID)
		}
	}
	if doorID == 0 || wallID == 0 {
		return fmt.Errorf("missing door %d or wall %d", doorID, wallID)
	}

	mineRadius := binary.LittleEndian.AppendUint32(nil, 10)
	opinionSel := opinionPairSelector([2]uint64{uint64(ada), uint64(bo)}, [2]uint64{uint64(bo), uint64(ada)})
	pathReqs := []modapi.PawnPathRequest{
		{Pawn: uint64(ada), Destination: modapi.Cell{X: 12, Y: 12}},
		{Pawn: uint64(ada), Destination: modapi.Cell{X: 22, Y: 10}},
	}
	pathSel := pathRequestSelector(0, false, pathReqs...)
	prospSel := pathRequestSelector(12, true, pathReqs...)
	exitSel, err := exitAccessSelector(modapi.ExitAccessSelection{
		Requests: []modapi.PawnPathRequest{
			{Pawn: uint64(ada), Destination: modapi.Cell{X: 22, Y: 10}},
			{Pawn: uint64(ada), Destination: modapi.Cell{X: 12, Y: 12}},
		},
		BlockIDs: []uint64{doorID, wallID},
	})
	if err != nil {
		return err
	}

	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetTacticalCells),
		Whole(modapi.ObservationFacetMiningSites),
		Whole(modapi.ObservationFacetMiningSites, mineRadius...),
		Whole(modapi.ObservationFacetPawnOpinions, opinionSel...),
		Whole(modapi.ObservationFacetPawnPaths, pathSel...),
		Whole(modapi.ObservationFacetProspectivePawnPaths, prospSel...),
		Whole(modapi.ObservationFacetExitAccess, exitSel...),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetExitAccess, Families: 1 << 0, Selector: exitSel},
	)
	look, do := s.look, s.do
	look("start")

	// Mine marks: one near home, one outside radius 10 entering and leaving scope.
	do("mine mark", command.Command{Kind: command.DesignateMine, X: 14, Y: 10, X2: 14, Y2: 10, Enabled: true})
	do("far mine mark", command.Command{Kind: command.DesignateMine, X: 32, Y: 22, X2: 32, Y2: 22, Enabled: true})
	do("unmark far mine", command.Command{Kind: command.Undesignate, Order: command.OrderMine, X: 32, Y: 22})

	// Ada mines the granite rock at (14, 10).
	g.SetNeeds(ada, 1<<20, 1<<20)
	do("miner claims rock", command.Command{Kind: command.Prioritize, Pawn: uint64(ada), Order: command.OrderMine, X: 14, Y: 10})
	mined := false
	for range 4000 {
		g.Step(1)
		if g.TerrainAt(14, 10) != "rock" {
			mined = true
			break
		}
	}
	if !mined {
		return fmt.Errorf("rock at (14,10) was not mined")
	}
	look("mined cell")

	// A new wall inside chunk 1, then a roof over the room.
	if !g.BuildNow("wall", "wood", "south", 7, 7) {
		return fmt.Errorf("wall at 7,7")
	}
	look("new wall")
	do("plan roof", command.Command{Kind: command.DesignateRoof, X: 21, Y: 9, X2: 23, Y2: 11})
	g.RoofRooms()
	look("roof built")

	// Lock the door so the room is closed to Ada.
	do("door locked", command.Command{Kind: command.SetForbidden, Target: doorID, Enabled: true})

	// Two people who insult each other (and have a relationship).
	if !g.DevAddOpinionMemory(ada, bo, "insulted") || !g.DevAddOpinionMemory(bo, ada, "insulted") || !g.DevSetPair(ada, bo, "lover") {
		return fmt.Errorf("social setup failed")
	}
	look("insults")

	// Sapper hole punched through wall (20, 9) opens the closed room again.
	g.DamageAt(20, 9, 10000)
	look("sapper hole")

	do("fire", command.Command{Kind: command.DevStartFire, X: 5, Y: 20})

	if s.failed != nil {
		return s.failed
	}

	if err := threatByTheWay(out, content, attach); err != nil {
		return err
	}
	// Ore that comes into view: hidden rock and hidden ore behind a fog boundary.
	return fogOpensMining(out, content, attach)
}

// threatByTheWay has Ada run for somebody's blood beside the way of Bo.
func threatByTheWay(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	g.SetGround(0, 0, 39, 29, "soil", "", "")
	ada, err := g.SpawnNamedPawn(15, 15, "Ada")
	if err != nil {
		return err
	}
	bo, err := g.SpawnNamedPawn(16, 15, "Bo")
	if err != nil {
		return err
	}
	g.SetNeeds(ada, 1<<20, 1<<20)
	g.SetNeeds(bo, 1<<20, 1<<20)
	way := modapi.PawnPathRequest{Pawn: uint64(bo), Destination: modapi.Cell{X: 24, Y: 15}}
	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetPawnPaths, pathRequestSelector(0, false, way)...),
		Whole(modapi.ObservationFacetProspectivePawnPaths, pathRequestSelector(18, true, way)...),
	)
	s.look("both calm")
	g.ForceBreak(ada, mentalbreak.MurderousRage)
	s.look("Ada out for blood")
	return s.failed
}

func fogOpensMining(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	def, _ := scenario.Builtin("broken_hull")
	def.People, def.Arrival = 1, scenario.Standing
	setup := &game.Setup{
		Scenario: def, Storyteller: "steady", Preset: difficulty.Settled, Difficulty: difficulty.Of(difficulty.Settled),
		Site: site.Site{
			Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate,
			Hills: site.LargeHills, Caves: true,
			Stones: []geology.Stone{geology.Granite, geology.Marble},
		},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(11)),
		MapSize:  40, Season: game.SeasonSpring, Seed: 11,
	}
	setup.Colonists = game.NewCandidatePool(11, def.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: setup, Seed: 11, Width: 40, Height: 40, Content: content})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	g := b.Game()
	g.ClearPlants(0, 0, 39, 39)
	// Find a visible rock tile bordering open ground and fogged ground.
	var wall, hidden [2]int
	found := false
	for y := 2; y < 38 && !found; y++ {
		for x := 2; x < 38 && !found; x++ {
			if g.Fogged(x, y) || g.TerrainAt(x, y) != "rock" {
				continue
			}
			var open, dark bool
			var darkAt [2]int
			for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				nx, ny := x+d[0], y+d[1]
				if g.Fogged(nx, ny) {
					dark, darkAt = true, [2]int{nx, ny}
				} else if g.TerrainAt(nx, ny) != "rock" {
					open = true
				}
			}
			if open && dark {
				wall, hidden, found = [2]int{x, y}, darkAt, true
			}
		}
	}
	if !found {
		return fmt.Errorf("no fogged rock boundary found")
	}
	// Normalize generated stone/ore veins while keeping the rock and fog boundary intact.
	for y := range 40 {
		for x := range 40 {
			if g.TerrainAt(x, y) == "rock" {
				g.SetGround(x, y, x, y, "rock", "granite", "")
			}
		}
	}
	// Place hidden steel ore right behind the boundary wall.
	if !g.SetGround(hidden[0], hidden[1], hidden[0], hidden[1], "rock", "granite", "steel") {
		return fmt.Errorf("hidden ore")
	}
	if !g.Fogged(hidden[0], hidden[1]) {
		return fmt.Errorf("hidden ore was not fogged")
	}
	// Read TacticalCells and MiningSites (without Workers whose pawn IDs differ between cores).
	mineNoWorkers := modapi.ObservationFamilyMask(modapi.ObservationFacetMiningSites) &^ (1 << 7)
	s := tell(out, g, attach(g),
		Whole(modapi.ObservationFacetTacticalCells),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetMiningSites, Families: mineNoWorkers},
	)
	s.look("fog closed")
	g.SetGround(wall[0], wall[1], wall[0], wall[1], "soil", "", "")
	if g.Fogged(hidden[0], hidden[1]) {
		return fmt.Errorf("fog did not reveal hidden ore")
	}
	s.look("ore into view")
	return s.failed
}
