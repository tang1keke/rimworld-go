// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/modapi"
)

func init() { Scenes["kinds"] = Kinds }

// Dropped are the items that only the old core has. They are left out, so that
// all others lie in the same places.
var Dropped = []string{"ambrosia", "chocolate", "devilstrand", "dye", "psychoid leaves"}

// Kinds lays out three of every kind of item, in the open, in a stockpile and
// in a dump, and the site of everything that can be built, and tells what
// facets 3, 74, 82 and 98 say of them. Rows go by name: the cores number their
// kinds in other ways.
func Kinds(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	const side = 120
	g := game.New(game.Config{Seed: 7, Width: side, Height: side, Content: content})
	g.ClearPlants(0, 0, side-1, side-1)
	g.SetGround(0, 0, side-1, side-1, "grass", "", "")
	read := attach(g)
	order := func(c command.Command) {
		g.Enqueue(c)
		g.ApplyPending()
	}
	order(command.Command{Kind: command.DesignateStockpile, X: 0, Y: 6, X2: side - 1, Y2: 11})
	order(command.Command{Kind: command.DesignateStockpile, Build: 1, X: 0, Y: 12, X2: side - 1, Y2: 17})

	var kinds []item.Kind
	for k := item.Kind(1); int(k) < item.NumKinds; k++ {
		if name := k.String(); name != "" && !slices.Contains(Dropped, name) {
			kinds = append(kinds, k)
		}
	}
	slices.SortFunc(kinds, func(a, b item.Kind) int { return cmp.Compare(a.String(), b.String()) })
	names := map[uint64]string{}
	for i, k := range kinds {
		for row, place := range []string{"", " in a stockpile", " in a dump"} {
			id, err := g.SpawnStack(k, 3, i%side, 6*row+i/side)
			if err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			names[uint64(id)] = k.String() + place
		}
	}
	facets := []modapi.FacetID{modapi.ObservationFacetItems, modapi.ObservationFacetStockSource, modapi.ObservationFacetMapStock}
	tell := func(when string) error {
		fmt.Fprintf(out, "== %s\n", when)
		for _, f := range facets {
			rows, err := all(f, read)
			if err != nil {
				return err
			}
			var lines []string
			for id, fields := range rows {
				// The core numbers and places are the scene's, not the kind's.
				for _, place := range []string{"ID", "X", "Y"} {
					delete(fields, place)
				}
				if f != modapi.ObservationFacetMapStock && strings.Contains(names[id], " in a ") {
					continue // one facet is enough to see what a zone takes
				}
				text, err := json.Marshal(fields)
				if err != nil {
					return err
				}
				lines = append(lines, fmt.Sprintf("%d|%s|%s", f, cmp.Or(names[id], "?"), text))
			}
			slices.Sort(lines)
			for _, l := range lines {
				fmt.Fprintln(out, l)
			}
		}
		return nil
	}
	if err := tell("every kind of item"); err != nil {
		return err
	}

	builds := slices.Clone(game.Buildables())
	slices.SortFunc(builds, func(a, b game.BuildableView) int { return cmp.Compare(a.Kind, b.Kind) })
	sites := map[uint64]string{}
	for i, b := range builds {
		var stuff uint8
		if len(b.Stuffs) != 0 {
			stuff, _ = game.StuffID(b.Stuffs[0])
		}
		order(command.Command{Kind: command.DesignateBuild, Build: b.ID, Stuff: stuff, Facing: uint8(construction.South), X: 2 + i%19*6, Y: 26 + i/19*6})
		for _, f := range g.World().Frames {
			if sites[uint64(f.ID)] == "" {
				sites[uint64(f.ID)] = b.Kind
			}
		}
	}
	rows, err := all(modapi.ObservationFacetMaterialFacts, read)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "== every site")
	var lines []string
	for _, fields := range rows {
		frames, _ := fields["Frames"].([]any)
		for _, f := range frames {
			fr := f.(map[string]any)
			id, _ := fr["Frame"].(uint64)
			slots, _ := fr["Slots"].([]any)
			for _, s := range slots {
				delete(s.(map[string]any), "Key")
			}
			text, err := json.Marshal(slots)
			if err != nil {
				return err
			}
			lines = append(lines, fmt.Sprintf("98|%s|%s", cmp.Or(sites[id], "?"), text))
			delete(sites, id)
		}
	}
	for _, kind := range sites {
		lines = append(lines, fmt.Sprintf("98|%s|no site", kind))
	}
	slices.Sort(lines)
	for _, l := range lines {
		fmt.Fprintln(out, l)
	}
	return nil
}

// all reads a facet from the start and leaves out what is nothing.
func all(f modapi.FacetID, read Read) (map[uint64]map[string]any, error) {
	out := map[uint64]map[string]any{}
	var at modapi.ChangeBatch
	for {
		at = read(at.Epoch, at.To, []modapi.FacetFamilies{{Facet: f, Families: modapi.ObservationFamilyMask(f)}}, 128)
		if at.Epoch == 0 || at.Unknown[0] != 0 {
			return nil, fmt.Errorf("facet %d: epoch %d, unknown %v", f, at.Epoch, at.Unknown)
		}
		for _, r := range at.Rows {
			var fields map[string]any
			if err := decoder.Unmarshal(r.Fields, &fields); err != nil {
				return nil, err
			}
			if out[r.ID] == nil {
				out[r.ID] = map[string]any{}
			}
			for path, v := range fields {
				if v = something(v); v != nil {
					out[r.ID][path] = v
				}
			}
		}
		if !at.More {
			return out, nil
		}
	}
}

// something is v without the fields that are nothing, nil if none is left.
func something(v any) any {
	if m, ok := v.(map[string]any); ok {
		for k, x := range m {
			if something(x) == nil {
				delete(m, k)
			}
		}
	}
	if r := reflect.ValueOf(v); v == nil || r.IsZero() || (r.Kind() == reflect.Map || r.Kind() == reflect.Slice) && r.Len() == 0 {
		return nil
	}
	return v
}

// hauling lets somebody carry the stack at x, y into a stockpile and stops at
// each stage of it: the claim, the load on the way, the load laid down.
func hauling(g *game.Game, look func(what string), id uint64, x, y int) error {
	g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: x + 9, Y: y, X2: x + 9, Y2: y})
	g.ApplyPending()
	who, err := g.SpawnNamedPawn(x, y+4, "Bo")
	if err != nil {
		return err
	}
	g.SetNeeds(who, 1<<20, 1<<20)
	g.Enqueue(command.Command{Kind: command.Prioritize, Order: command.OrderHaul, Pawn: uint64(who), X: x, Y: y})
	g.ApplyPending()
	look("somebody comes for a stack")
	until := func(carried bool) error { // a stack that joined another is not carried
		for range 2000 {
			if carried == slices.ContainsFunc(g.World().Items, func(it game.ItemView) bool { return it.ID == entity.EntityID(id) && it.Carried }) {
				return nil
			}
			g.Step(1)
		}
		return fmt.Errorf("stack %d: carried never became %v", id, carried)
	}
	if err := until(true); err != nil {
		return err
	}
	look("they carry it")
	if err := until(false); err != nil {
		return err
	}
	look("it is stored")
	return nil
}
