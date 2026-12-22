// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package item

import (
	"bytes"
	"encoding/gob"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/sim/statehash"
)

// flatStack is the stack saves held before Carcass, in its field order. It
// is history: it never changes.
type flatStack struct {
	Kind              Kind
	Qty               int
	X, Y              int
	Carrier           entity.EntityID
	Rot               int
	Dried             bool
	Of                entity.EntityID
	DiedAt            uint64
	Animal            uint8
	Yield             uint16
	Hatch             int
	Tame              bool
	Forbidden         bool
	Unclaimed         bool
	HaulMarked        bool
	Poison            int16
	Quality           uint8
	Wear              int
	Stuff             Kind
	Ingredients       [MaxIngredients]Kind
	IngredientSpecies [MaxIngredients]uint8
	Building          uint8
	MaterialBasis     MaterialBasis
	Book              uint32
}

// fill sets every field under v to a non-zero value, each number different.
func fill(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	*n++
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int16:
		v.SetInt(int64(*n))
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(*n))
	case reflect.Array:
		for i := range v.Len() {
			fill(t, v.Index(i), n)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			fill(t, v.Field(i), n)
		}
	default:
		t.Fatalf("no value for a %s", v.Type())
	}
}

// filledFlat is a filled flat stack, and the Stack holding the same values.
func filledFlat(t *testing.T) (flatStack, Stack) {
	t.Helper()
	var flat flatStack
	var s Stack
	fill(t, reflect.ValueOf(&flat).Elem(), new(int))
	from, to := reflect.ValueOf(flat), reflect.ValueOf(&s).Elem()
	for i := range from.NumField() {
		to.FieldByName(from.Type().Field(i).Name).Set(from.Field(i))
	}
	return flat, s
}

// TestStackKeepsFlatSavesReadable: gob drops a saved field it finds no
// single promoted match for, without an error, so an older corpse would
// load with no yield.
func TestStackKeepsFlatSavesReadable(t *testing.T) {
	seen := map[string]bool{}
	name := func(n string) {
		if seen[n] {
			t.Errorf("the name %s repeats", n)
		}
		seen[n] = true
	}
	st := reflect.TypeFor[Stack]()
	for i := range st.NumField() {
		f := st.Field(i)
		name(f.Name)
		if !f.Anonymous {
			continue
		}
		if f.Type.Kind() != reflect.Struct {
			t.Errorf("%s is not embedded by value", f.Name)
			continue
		}
		for j := range f.Type.NumField() {
			name(f.Type.Field(j).Name)
		}
	}
	if f, ok := st.FieldByName("Carcass"); !ok || !f.Anonymous {
		t.Error("Carcass is not embedded")
	}
}

func TestFlatStackLoadsEveryField(t *testing.T) {
	flat, want := filledFlat(t)
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode([]flatStack{flat}); err != nil {
		t.Fatal(err)
	}
	var got []Stack
	if err := gob.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got[0] != want || reflect.ValueOf(flat).NumField() != len(hashOrder) {
		t.Fatalf("loaded %+v, want %+v", got[0], want)
	}
}

func TestStackHashesAsTheFlatStack(t *testing.T) {
	flat, s := filledFlat(t)
	hash := func(v any) uint64 { return statehash.OfFields(map[string]any{"a": v}) }
	if hash(s) != hash(flat) || hash([]Stack{{}}) != hash([]flatStack{{}}) || statehash.Of(s) != statehash.Of(flat) {
		t.Fatal("a stack hashes differently from its flat form")
	}
	var full Stack
	fill(t, reflect.ValueOf(&full).Elem(), new(int))
	want := map[string]bool{}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Stack]()) {
		if !f.Anonymous {
			want[f.Name] = true
		}
	}
	base, dense := hash(full), statehash.Of(full)
	kept, added := full.HashFields()
	for _, f := range slices.Concat(kept, added) {
		if !want[f.Name] {
			t.Errorf("%s is hashed twice or is no field", f.Name)
		}
		delete(want, f.Name)
		changed := full
		reflect.ValueOf(&changed).Elem().FieldByIndex(f.Index).SetZero()
		if hash(changed) == base || statehash.Of(changed) == dense {
			t.Errorf("changing %s does not move the hash", f.Name)
		}
	}
	if len(want) != 0 {
		t.Errorf("fields not hashed: %v", want)
	}
}
