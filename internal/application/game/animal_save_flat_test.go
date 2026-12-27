// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"cmp"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/animal/training"
	"rimworld-go/internal/domain/sim/entity"
)

// TestFlatAnimalSaveLoads loads a save the flat animal.State wrote (format
// 0, before the groups were embedded): one filled animal on the map, in the
// stash, in a pod, in a caravan, in flight and on a rope.
func TestFlatAnimalSaveLoads(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/historical-v21-flat-animals.sav")
	if err != nil {
		t.Fatal(err)
	}
	g, info, err := Load(bytes.NewReader(raw))
	if err != nil || info.Version != 21 {
		t.Fatalf("flat save: version %d, error %v", info.Version, err)
	}
	checkFilledAnimals(t, g)
	checkFilledAnimals(t, saveLoad(t, g)) // and rewritten in groups
}

// flatAnimalFields is how many fields the flat animal.State had. They lead
// the frozen hash order.
const flatAnimalFields = 60

// filledAnimal is a husky with every field of the flat record set, each
// number different. The flat save was written from it, so its values are
// fixed; a field added since is zero there.
func filledAnimal(base int) animal.State {
	var a animal.State
	v := reflect.ValueOf(&a).Elem()
	kept, _ := a.HashFields()
	fields := slices.Clone(kept[:flatAnimalFields])
	slices.SortFunc(fields, func(a, b reflect.StructField) int { return cmp.Compare(a.Name, b.Name) })
	for i, field := range fields {
		f, n := v.FieldByIndex(field.Index), base+i+1
		switch f.Kind() {
		case reflect.Bool:
			f.SetBool(true)
		case reflect.String:
			f.SetString(fmt.Sprint("animal ", n))
		case reflect.Int:
			f.SetInt(int64(n))
		case reflect.Uint8, reflect.Uint32, reflect.Uint64:
			f.SetUint(uint64(n))
		}
	}
	a.Species, a.Mode, a.StepGait = animal.Husky, animal.Rest, animal.GaitWalk
	a.Path = []pathing.Point{{X: base + 1, Y: base + 2}}
	a.Feed = animal.FeedTarget{Kind: animal.FeedItem, ID: entity.EntityID(base + 3), X: base + 4, Y: base + 5}
	a.Trained = [training.LegacySkills]uint8{3, 2, 1}
	a.Body = animal.NewBody(a.Species)
	a.Body.BloodLoss = int32(base + 6)
	return a
}

// checkFilledAnimals compares every field of filledAnimals' six animals.
func checkFilledAnimals(t *testing.T, g *Game) {
	t.Helper()
	if len(g.animalIDs) != 1 || g.worldSt == nil || len(g.worldSt.stashed) != 1 {
		t.Fatalf("animals moved: map %v, world %+v", g.animalIDs, g.worldSt)
	}
	s := g.worldSt.ax9.Export()
	for i, c := range []struct {
		place string
		got   animal.State
	}{
		{"map", animalOf(g, g.animalIDs[0])}, {"stash", *g.worldSt.stashed[0].Beast},
		{"pod", s.Holds[0].Hold.Animals[0].State}, {"caravan", s.Cargo[0].Hold.Animals[0].State},
		{"flight", s.Flights[0].Load.Animals[0].State}, {"rope", s.Roped[0].Beast.State},
	} {
		a := filledAnimal(100 * i)
		if c.place == "map" {
			a.Hunger = 0 // loading turns the pre-needs counter into Food
		}
		got, want := reflect.ValueOf(c.got), reflect.ValueOf(a)
		for _, f := range reflect.VisibleFields(got.Type()) {
			if g, w := got.FieldByIndex(f.Index), want.FieldByIndex(f.Index); !f.Anonymous && !reflect.DeepEqual(g.Interface(), w.Interface()) {
				t.Errorf("%s: %s is %v, want %v", c.place, f.Name, g, w)
			}
		}
	}
}
