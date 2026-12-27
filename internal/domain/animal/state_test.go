// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package animal

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal/training"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/sim/statehash"
)

// flatState is the animal record saves held before the groups, in its field
// order. It is history: it never changes.
type flatState struct {
	Species           Species
	Injury            int
	Mode              Mode
	Target            entity.EntityID
	Attacker          entity.EntityID
	FleeUntil         uint64
	Hunger            uint64
	Designated        bool
	NextThink         uint64
	Cooldown          int
	Path              []pathing.Point
	PathI             int
	GoalX             int
	GoalY             int
	Tame              bool
	Name              string
	TameMark          bool
	TameRetry         uint64
	Manhunter         uint64
	Dormant           bool
	NoFollow          bool
	RetryAt           uint64
	Food, Rest        int
	Female            bool
	HasSex            bool
	Born              uint64
	Pregnant          uint64
	Mated             int
	Product           int
	Feed              FeedTarget
	FeedLeft          int
	NextFeed          uint64
	Starving          uint64
	HuntSince         uint64
	Herd              uint32
	ExitX             int
	ExitY             int
	NextDecide        uint64
	Leaving           bool
	Mate              entity.EntityID
	MateLeft          int
	MateUntil         uint64
	ChargeSince       uint64
	NextCharge        uint64
	Master            uint64
	Bond              uint64
	Trained           [training.LegacySkills]uint8
	TrainDecay        uint64
	NextBondCheck     uint64
	ConfusedUntil     uint64
	Mother            uint64
	ChaseWarnedAt     uint64
	ChaseWarnedTarget entity.EntityID
	FeedClaim         entity.EntityID
	Body              *body.Body
	Errand            bool
	StepGait          Gait
	Downed            bool
	DownedTick        uint64
}

// fill sets every field of the struct v to a non-zero value, each number
// different, by its place in the struct.
func fill(t *testing.T, v reflect.Value) {
	t.Helper()
	for i := range v.NumField() {
		f, n := v.Field(i), i+1
		switch f.Kind() {
		case reflect.Bool:
			f.SetBool(true)
		case reflect.String:
			f.SetString(fmt.Sprint("animal ", n))
		case reflect.Int:
			f.SetInt(int64(n))
		case reflect.Uint8, reflect.Uint32, reflect.Uint64:
			f.SetUint(uint64(n))
		case reflect.Array:
			for j := range f.Len() {
				f.Index(j).SetUint(uint64(n + j))
			}
		case reflect.Slice:
			f.Set(reflect.ValueOf([]pathing.Point{{X: n, Y: n + 100}}))
		case reflect.Struct:
			f.Set(reflect.ValueOf(FeedTarget{Kind: FeedItem, ID: entity.EntityID(n), X: n + 100, Y: n + 200}))
		case reflect.Pointer:
			f.Set(reflect.ValueOf(&body.Body{BloodLoss: int32(n)}))
		default:
			t.Fatalf("no value for %s (%s)", v.Type().Field(i).Name, f.Kind())
		}
		if f.IsZero() {
			t.Fatalf("%s is still zero", v.Type().Field(i).Name)
		}
	}
}

// filledFlat is a filled flat record, and the State holding the same values.
func filledFlat(t *testing.T) (flatState, State) {
	t.Helper()
	var flat flatState
	var s State
	from, to := reflect.ValueOf(&flat).Elem(), reflect.ValueOf(&s).Elem()
	fill(t, from)
	for i := range from.NumField() {
		to.FieldByName(from.Type().Field(i).Name).Set(from.Field(i))
	}
	return flat, s
}

// TestStateKeepsFlatSavesReadable: gob drops a saved field it finds no
// single promoted match for, without an error, so an old animal would load
// with it zero.
func TestStateKeepsFlatSavesReadable(t *testing.T) {
	st := reflect.TypeFor[State]()
	owner := map[string]string{}
	for i := range st.NumField() {
		g := st.Field(i)
		if !g.Anonymous || g.Type.Kind() != reflect.Struct {
			t.Errorf("%s is not a group embedded by value", g.Name)
			continue
		}
		if o := owner[g.Name]; o != "" {
			t.Errorf("group %s shares its name with a field of %s", g.Name, o)
		}
		owner[g.Name] = "State"
	}
	for i := range st.NumField() {
		g := st.Field(i)
		if g.Type.Kind() != reflect.Struct {
			continue
		}
		for j := range g.Type.NumField() {
			f := g.Type.Field(j)
			if o := owner[f.Name]; o != "" {
				t.Errorf("%s.%s: the name is already in %s", g.Name, f.Name, o)
			}
			if f.Anonymous || !f.IsExported() {
				t.Errorf("%s.%s is embedded or unexported", g.Name, f.Name)
			}
			owner[f.Name] = g.Name
		}
	}
}

func TestFlatRecordLoadsEveryField(t *testing.T) {
	flat, want := filledFlat(t)
	type flatBeast struct {
		ID    int
		State flatState
		Ptr   *flatState
	}
	type beast struct {
		ID    int
		State State
		Ptr   *State
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode([]flatBeast{{ID: 9, State: flat, Ptr: &flat}}); err != nil {
		t.Fatal(err)
	}
	var got []beast
	if err := gob.NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatal(err)
	}
	from := reflect.ValueOf(flat)
	for i := range from.NumField() {
		name := from.Type().Field(i).Name
		for _, s := range []State{got[0].State, *got[0].Ptr} {
			if v := reflect.ValueOf(s).FieldByName(name).Interface(); !reflect.DeepEqual(v, from.Field(i).Interface()) {
				t.Errorf("%s loaded as %v, saved %v", name, v, from.Field(i))
			}
		}
	}
	if !reflect.DeepEqual(got[0].State, want) {
		t.Errorf("loaded %+v, want %+v", got[0].State, want)
	}
}

func TestStateHashesAsTheFlatRecord(t *testing.T) {
	flat, s := filledFlat(t)
	hash := func(v any) uint64 { return statehash.OfFields(map[string]any{"a": v}) }
	if hash(s) != hash(flat) || hash(&s) != hash(&flat) || statehash.Of(s) != statehash.Of(flat) {
		t.Fatal("a filled animal hashes differently from its flat record")
	}
	if hash([]State{{}}) != hash([]flatState{{}}) {
		t.Fatal("a zero animal hashes differently from its flat record")
	}
	want := map[string]bool{}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[State]()) {
		if !f.Anonymous {
			want[f.Name] = true
		}
	}
	var full State
	groups := reflect.ValueOf(&full).Elem()
	for i := range groups.NumField() {
		fill(t, groups.Field(i))
	}
	base := hash(full)
	kept, added := full.HashFields()
	for _, f := range slices.Concat(kept, added) {
		if !want[f.Name] {
			t.Errorf("%s is hashed twice or is no field", f.Name)
		}
		delete(want, f.Name)
		changed := full
		reflect.ValueOf(&changed).Elem().FieldByIndex(f.Index).SetZero()
		if hash(changed) == base {
			t.Errorf("changing %s does not move the hash", f.Name)
		}
	}
	if len(want) != 0 {
		t.Errorf("fields not hashed: %v", want)
	}
}

func TestLiveKeepsEveryField(t *testing.T) {
	_, want := filledFlat(t)
	var s State
	live := &Live{Identity: &s.Identity, Vitals: &s.Vitals, Intent: &s.Intent, Motion: &s.Motion, Threat: &s.Threat,
		Feeding: &s.Feeding, Handling: &s.Handling, Reproduction: &s.Reproduction, Medical: &s.Medical}
	for _, w := range []State{want, {}} {
		live.AssignState(w)
		if got := live.State(); !reflect.DeepEqual(got, w) {
			t.Fatalf("assigned %+v, read %+v", w, got)
		}
	}
}
