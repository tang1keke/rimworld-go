// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package scene plays a small story and writes down the observation rows after
// each step. The same file is compiled into the old core (old/run.sh), so both
// tell what they see of the same commands.
package scene

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

// Read is ChangesSince of the home map.
type Read func(epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch

// Stock plays the scene of facets 3, 74, 82 and 98. content is what the
// product plays with, attach gives the way to read g once the ground is ready.
func Stock(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	g := game.New(game.Config{Seed: 7, Width: 40, Height: 30, Content: content})
	g.ClearPlants(0, 0, 39, 29)
	read := attach(g)
	facets := []modapi.FacetID{modapi.ObservationFacetItems, modapi.ObservationFacetStockSource, modapi.ObservationFacetMapStock, modapi.ObservationFacetMaterialFacts}
	at := make([]modapi.ChangeBatch, len(facets))
	known := make(map[string]map[string]any)
	var failed error
	look := func(what string) {
		fmt.Fprintf(out, "== %s\n", what)
		for i, f := range facets {
			lines, err := changes(f, &at[i], known, read)
			if err != nil && failed == nil {
				failed = fmt.Errorf("%s: %w", what, err)
			}
			for _, l := range lines {
				fmt.Fprintln(out, l)
			}
		}
	}
	do := func(what string, c command.Command) {
		g.Enqueue(c)
		g.ApplyPending()
		look(what)
	}
	add := func(k item.Kind, qty, x, y int) uint64 {
		id, err := g.SpawnStack(k, qty, x, y)
		if err != nil && failed == nil {
			failed = err
		}
		return uint64(id)
	}

	wood := add(item.Wood, 30, 8, 8)
	add(item.Meal, 6, 9, 8)
	add(item.HerbalMedicine, 4, 10, 8)
	add(item.MachinePistol, 1, 11, 8)
	add(item.Parka, 1, 12, 8)
	add(item.CorpseAnimal, 1, 13, 8)
	look("start")

	add(item.Steel, 20, 8, 10)
	look("a new stack")
	do("forbid a stack", command.Command{Kind: command.SetForbidden, Target: wood, Enabled: true})
	do("allow it", command.Command{Kind: command.SetForbidden, Target: wood})
	do("haul it urgently", command.Command{Kind: command.HaulUrgently, X: 8, Y: 8, X2: 8, Y2: 8, Enabled: true})
	do("a stockpile under two", command.Command{Kind: command.DesignateStockpile, X: 8, Y: 8, X2: 9, Y2: 8})
	do("its filter without wood", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood"})
	do("with wood again", command.Command{Kind: command.SetStockpileFilter, Target: 1, Name: "wood", Enabled: true})
	do("without its second cell", command.Command{Kind: command.RemoveZoneCells, Target: 1, X: 9, Y: 8, X2: 9, Y2: 8})
	do("without the stockpile", command.Command{Kind: command.DeleteZone, Target: 1})
	do("a wall to build", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 20, Y: 8})
	do("a bed to build", command.Command{Kind: command.DesignateBuild, Build: uint8(construction.Bed), Stuff: uint8(item.Wood), X: 22, Y: 8})
	do("no wall after all", command.Command{Kind: command.DesignateCancel, X: 20, Y: 8, X2: 20, Y2: 8})
	if !g.BuildNow("shelf", "wood", "south", 15, 15) {
		return fmt.Errorf("no shelf")
	}
	add(item.Cloth, 9, 15, 15)
	add(item.Steel, 5, 15, 15)
	look("two stacks on a shelf")
	for _, at := range [][2]int{{8, 9}, {8, 7}, {7, 8}, {9, 8}} {
		g.BuildNow("wall", "wood", "south", at[0], at[1])
	}
	look("walls around the wood")
	g.Step(600)
	look("600 ticks later")

	who, err := g.SpawnNamedPawn(18, 14, "Ada")
	if err != nil {
		return err
	}
	g.Injure(entity.EntityID(who), 1000)
	look("a death")
	if failed == nil {
		failed = hauling(g, look, add(item.Steel, 12, 25, 20), 25, 20)
	}
	return failed
}

// changes reads facet f to its end and tells, sorted, which families of which
// row came and which values differ from the ones known. A read that starts over
// sends every row: then only the values are told.
func changes(f modapi.FacetID, at *modapi.ChangeBatch, known map[string]map[string]any, read Read) (lines []string, err error) {
	reads := []modapi.FacetFamilies{{Facet: f, Families: modapi.ObservationFamilyMask(f)}}
	first := at.To == 0
	over := false
	for {
		*at = read(at.Epoch, at.To, reads, 16)
		if at.Epoch == 0 || at.Unknown[0] != 0 {
			return lines, fmt.Errorf("facet %d: epoch %d, unknown %v", f, at.Epoch, at.Unknown)
		}
		if at.From == 0 && !first {
			over = true
		}
		for _, r := range at.Rows {
			row := fmt.Sprintf("%3d %6d", f, r.ID)
			if !over {
				lines = append(lines, fmt.Sprintf("%s families %x gone %v", row, r.Families, r.Tombstone))
			}
			if r.Tombstone {
				delete(known, row)
				continue
			}
			var now map[string]any
			if err := decoder.Unmarshal(r.Fields, &now); err != nil {
				return lines, err
			}
			if known[row] == nil {
				known[row] = make(map[string]any)
			}
			for path, v := range now {
				if was, ok := known[row][path]; ok && reflect.DeepEqual(was, v) {
					continue
				}
				known[row][path] = v
				text, err := json.Marshal(v)
				if err != nil {
					return lines, err
				}
				lines = append(lines, fmt.Sprintf("%s %s %s", row, path, text))
			}
		}
		if !at.More {
			break
		}
	}
	if over {
		lines = append(lines, fmt.Sprintf("%3d starts over", f))
	}
	slices.Sort(lines) // the order of one step is not compared
	return lines, nil
}

var decoder = func() cbor.DecMode {
	opts := cbor.DecOptions{DefaultMapType: reflect.TypeFor[map[string]any]()}
	mode, err := opts.DecMode()
	if err != nil {
		panic(err)
	}
	return mode
}()
