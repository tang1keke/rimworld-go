// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package scene plays small stories and writes down the observation rows after
// each step. All files but random.go are compiled into the old core as well
// (old/run.sh), so both tell what they see of the same commands.
package scene

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/modapi"
)

// Read is ChangesSince of the home map.
type Read func(epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch

// Scene plays a story. content is what the product plays with, attach gives the
// way to read g once the ground is ready.
type Scene func(out io.Writer, content game.Content, attach func(g *game.Game) Read) error

// Scenes are all stories by name. What the old core tells of one is
// testdata/<name>_old.txt.
var Scenes = map[string]Scene{}

// Whole asks for every family of a facet, of the rows that selector chooses.
func Whole(f modapi.FacetID, selector ...byte) modapi.FacetFamilies {
	return modapi.FacetFamilies{Facet: f, Families: modapi.ObservationFamilyMask(f), Selector: selector}
}

// story is a game and what was told of it so far.
type story struct {
	g      *game.Game
	out    io.Writer
	read   Read
	lanes  []modapi.FacetFamilies
	at     []modapi.ChangeBatch
	known  map[string]map[string]any
	failed error
}

func tell(out io.Writer, g *game.Game, read Read, lanes ...modapi.FacetFamilies) *story {
	return &story{g: g, out: out, read: read, lanes: lanes, at: make([]modapi.ChangeBatch, len(lanes)), known: make(map[string]map[string]any)}
}

// look tells what is new in every lane.
func (s *story) look(what string) {
	fmt.Fprintf(s.out, "== %s\n", what)
	for i, l := range s.lanes {
		lines, err := changes(l, &s.at[i], s.known, s.read)
		if err != nil && s.failed == nil {
			s.failed = fmt.Errorf("%s: %w", what, err)
		}
		for _, l := range lines {
			fmt.Fprintln(s.out, l)
		}
	}
}

func (s *story) do(what string, c command.Command) {
	s.g.Enqueue(c)
	s.g.ApplyPending()
	s.look(what)
}

func (s *story) add(k item.Kind, qty, x, y int) uint64 {
	id, err := s.g.SpawnStack(k, qty, x, y)
	if err != nil && s.failed == nil {
		s.failed = err
	}
	return uint64(id)
}

// changes reads one lane to its end and tells, sorted, how its families are
// answered when that is new, which families of which row came and which values
// differ from the ones known. A read that starts over sends every row: then
// only the values are told.
func changes(lane modapi.FacetFamilies, at *modapi.ChangeBatch, known map[string]map[string]any, read Read) (lines []string, err error) {
	f, reads := fmt.Sprintf("%3d", lane.Facet), []modapi.FacetFamilies{lane}
	if len(lane.Selector) != 0 {
		f += fmt.Sprintf(":%x", lane.Selector)
	}
	first := at.To == 0
	var unknown modapi.FamilyMask
	over := false
	for {
		*at = read(at.Epoch, at.To, reads, 16)
		if at.Epoch == 0 {
			return lines, fmt.Errorf("facet %s: not answered", f)
		}
		if at.From == 0 && !first {
			over = true
		}
		unknown |= at.Unknown[0]
		for _, r := range at.Rows {
			row := fmt.Sprintf("%s %6d", f, r.ID)
			if !over {
				lines = append(lines, fmt.Sprintf("%s families %x gone %v", row, r.Families, r.Tombstone))
			}
			if r.Tombstone {
				delete(known, row)
				continue
			}
			now, err := decode(r.Fields)
			if err != nil {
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
	answer := fmt.Sprintf("%s answers changes of %x, only whole %x, not %x", f, at.WriterFamilies, at.FullOnlyFamilies, unknown)
	if known[f] == nil || known[f][""] != answer {
		known[f] = map[string]any{"": answer}
		lines = append(lines, answer)
	}
	if over {
		lines = append(lines, fmt.Sprintf("%s starts over", f))
	}
	slices.Sort(lines) // the order of one step is not compared
	return lines, nil
}

// decode reads a row. The keys of the maps in it become text, as JSON wants them.
func decode(row []byte) (map[string]any, error) {
	var fields map[string]any
	err := cbor.Unmarshal(row, &fields)
	for path, v := range fields {
		fields[path] = named(v)
	}
	return fields, err
}

func named(v any) any {
	switch v := v.(type) {
	case map[any]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[fmt.Sprint(k)] = named(e)
		}
		return out
	case []any:
		for i, e := range v {
			v[i] = named(e)
		}
	}
	return v
}
