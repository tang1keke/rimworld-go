// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/api/internal/facts"
	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// orderProvider handles module commands and notes how many frames stand then.
type orderProvider struct {
	testProvider
	seen *[]string
}

func (p orderProvider) HandleCommand(v behavior.ReadView, _ []byte, _ uint16, payload []byte) (behavior.Proposal, error) {
	g := v.(*nativeReadView).host.g
	*p.seen = append(*p.seen, fmt.Sprintf("%s after %d frames", payload, len(g.World().Frames)))
	if string(payload) == "bad" {
		return behavior.Proposal{}, errors.New("no")
	}
	return behavior.Proposal{}, nil
}

// A command the core queued, one for a module and one of a provider run in the
// order they were queued, in one phase.
func TestCoreAndHostCommandsKeepOneOrder(t *testing.T) {
	var seen []string
	g, h, err := newWithModules(game.Config{Seed: 5, Width: 32, Height: 24},
		modapi.Module{ID: "mod", Version: 1, Providers: []modapi.Provider{orderProvider{testProvider{id: "mod.p", deny: true}, &seen}}})
	if err != nil {
		t.Fatal(err)
	}
	mod := func(text string) behavior.Command {
		return behavior.Command{Kind: behavior.ModCommand, Module: "mod", Payload: text}
	}
	wall := func(x int) command.Command { return coreCommand(wallFrame(0, x, 4)) }
	h.Enqueue(mod("first"))
	g.Enqueue(wall(5))
	h.Enqueue(mod("second"))
	h.Enqueue(wallFrame(0, 7, 4))
	h.Enqueue(mod("bad"))
	g.Enqueue(wall(9))
	h.Enqueue(mod("last"))
	g.Step(1)
	want := []string{"first after 0 frames", "second after 1 frames", "bad after 2 frames", "last after 3 frames"}
	if !slices.Equal(seen, want) {
		t.Fatalf("order %q, want %q", seen, want)
	}
	if len(h.queued) != 0 || h.due != nil {
		t.Fatalf("left behind: %+v %+v", h.queued, h.due)
	}
}

// The core unfolds one command for several pawns into one for each. None of them
// takes the place of a command that waits behind it.
func TestAGroupCommandLeavesTheOnesBehindItAlone(t *testing.T) {
	var seen []string
	g, h, err := newWithModules(game.Config{Seed: 5, Width: 32, Height: 24},
		modapi.Module{ID: "mod", Version: 1, Providers: []modapi.Provider{orderProvider{testProvider{id: "mod.p", deny: true}, &seen}}})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range 3 {
		id, err := g.SpawnNamedPawn(3+i, 3, "P")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, fmt.Sprint(uint64(id)))
	}
	g.Enqueue(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyFood, Count: 155, Name: strings.Join(ids, ",")})
	for i := range 3 {
		g.Enqueue(coreCommand(wallFrame(0, 5+2*i, 6)))
		h.Enqueue(behavior.Command{Kind: behavior.ModCommand, Module: "mod", Payload: fmt.Sprint(i)})
	}
	g.Step(1)
	want := []string{"0 after 1 frames", "1 after 2 frames", "2 after 3 frames"}
	if !slices.Equal(seen, want) {
		t.Fatalf("order %q, want %q", seen, want)
	}
	if len(h.queued) != 0 || h.due != nil {
		t.Fatalf("left behind: %+v %+v", h.queued, h.due)
	}
}

// The queue and who sent its commands come back from a save together.
func TestQueuedHostCommandsSurviveASave(t *testing.T) {
	var seen []string
	mod := modapi.Module{ID: "mod", Version: 1, Providers: []modapi.Provider{orderProvider{testProvider{id: "mod.p", deny: true}, &seen}}}
	g, h, err := newWithModules(game.Config{Seed: 5, Width: 32, Height: 24}, mod)
	if err != nil {
		t.Fatal(err)
	}
	provided := wallFrame(0, 7, 4)
	provided.Provider, provided.Request = "mod.p", 9
	h.Enqueue(provided)
	g.Enqueue(coreCommand(wallFrame(0, 5, 4)))
	h.Enqueue(behavior.Command{Kind: behavior.ModCommand, Module: "mod", Payload: "kept"})
	loaded, l, err := loadWithModules(mustStore(t, h), mod)
	if err != nil {
		t.Fatal(err)
	}
	var got []CommandReceiptObservation
	l.ObserveCommandReceipts(func(r CommandReceiptObservation) { got = append(got, r) })
	loaded.Step(1)
	if !slices.Equal(seen, []string{"kept after 2 frames"}) {
		t.Fatalf("the module command was lost: %q", seen)
	}
}

func TestCommandsOfAClosedMapAreAnsweredInOrder(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 5, Width: 32, Height: 24}, sink)
	for i, id := range []uint32{0, 44, 45, 0, 46} {
		c := wallFrame(id, 5+i, 4)
		c.Provider, c.Request = "test.p", uint64(i+1)
		h.Enqueue(c)
	}
	g.Enqueue(command.Command{Kind: command.DesignateWall, X: 1, Y: 1, Map: 47, MapSet: true})
	g.Step(1)
	var got []string
	for _, r := range sink.receipts(t) {
		got = append(got, fmt.Sprint(r.Request, r.Reason))
	}
	if want := []string{"1", "2map_closed", "3map_closed", "4", "5map_closed"}; !slices.Equal(compact(got), want) {
		t.Fatalf("receipts %q, want %q", got, want)
	}
	c := wallFrame(44, 5, 4)
	if why := h.ApplyNow(c); why != "map_closed" {
		t.Fatalf("a direct command for a closed map: %q", why)
	}
}

func compact(s []string) []string {
	for i := range s {
		s[i] = strings.ReplaceAll(s[i], " ", "")
	}
	return s
}

// What no owner takes yet is refused, not dropped and not done as something else.
func TestCommandsWithoutAnOwnerAreRefused(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 5, Width: 32, Height: 24}, sink)
	before := g.StateHash()
	for _, c := range []behavior.Command{
		{Kind: behavior.StashPawn, Pawn: 1}, {Kind: behavior.BehaviorCrops}, {Kind: behavior.DesignateModBuild},
		{Kind: command.Prioritize, Mode: behavior.PrioritizeMixedHaul}, {Kind: command.DeleteZone, Mode: behavior.DeleteZoneGuarded},
		{Kind: command.DesignateBuild, Enabled: true}, {Kind: command.ProposeTrade, Mode: 1},
		{Kind: command.SetPenSettings, Target: 3}, {Kind: command.AddBill, Target: 9},
	} {
		if why, _ := receiptCommand(t, h, sink, c); why != ReasonUnsupported {
			t.Errorf("%+v: %q", c, why)
		}
	}
	if g.StateHash() != before {
		t.Error("a refused command changed the game")
	}
}

// Every field that both command types have reaches the core.
func TestCoreCommandKeepsEverySharedField(t *testing.T) {
	var in behavior.Command
	v := reflect.ValueOf(&in).Elem()
	for i := range v.NumField() {
		switch f := v.Field(i); f.Kind() {
		case reflect.Bool:
			f.SetBool(true)
		case reflect.String:
			f.SetString("x")
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			f.SetInt(int64(i + 1))
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			f.SetUint(uint64(i + 1))
		default:
			t.Fatalf("field %s of a new kind", v.Type().Field(i).Name)
		}
	}
	out := reflect.ValueOf(coreCommand(in))
	for i := range out.NumField() {
		name := out.Type().Field(i).Name
		if slices.Contains([]string{"Tick", "Seq", "Quote", "ExactLots"}, name) {
			continue // the queue's own, and trade options the contract has not got
		}
		if a, b := out.Field(i).Interface(), v.FieldByName(name).Interface(); a != b {
			t.Errorf("%s: %v became %v", name, b, a)
		}
	}
}

// queueFacts is the fact side of a host: a real queue that the test fills.
type queueFacts struct {
	event.Queue
	calls []string
}

func (f *queueFacts) Subscribe(wants func(event.Kind) bool) { f.Reset(); f.Want = wants }
func (f *queueFacts) Fact(e game.S1Fact)                    { f.calls = append(f.calls, "fact "+e.Name) }
func (f *queueFacts) Working(entity.EntityID, string)       {}
func (f *queueFacts) Orders() []facts.Order                 { return nil }
func (f *queueFacts) SetOrders([]facts.Order)               {}
func (f *queueFacts) BeginCommand(id uint32, c behavior.Command) {
	f.calls = append(f.calls, fmt.Sprintf("begin %d %s/%d", id, c.Provider, c.Request))
}
func (f *queueFacts) EndCommand(applied bool) {
	f.calls = append(f.calls, fmt.Sprintf("end %v", applied))
}
func (f *queueFacts) EndTick(uint64) (out []event.Event) {
	f.Each(func(e event.Event) { out = append(out, e) })
	f.Reset()
	return out
}

// rawFacts keeps the queue's own numbers, as a script would see them.
type rawFacts struct{ got []event.Event }

func (r *rawFacts) Fire(ev scripting.Event, _ scripting.World, _ ...scripting.PawnReader) scripting.Result {
	r.got = append(r.got, ev.Facts...)
	return scripting.Result{}
}

type sourceSequenceProvider struct {
	id     string
	kind   behavior.EventKind
	events []behavior.Event
}

func (p *sourceSequenceProvider) Manifest() behavior.Manifest {
	return behavior.Manifest{ID: p.id, StateVersion: 1, EveryTicks: 5000, Events: []behavior.EventKind{p.kind},
		Capabilities: []behavior.Capability{behavior.ReadWorld, behavior.ProposeCommands, behavior.SubscribeEvents}}
}
func (p *sourceSequenceProvider) Propose(behavior.ReadView, []byte) (behavior.Proposal, error) {
	return behavior.Proposal{}, nil
}
func (p *sourceSequenceProvider) OnEvents(_ behavior.ReadView, _ []byte, es []behavior.Event) (behavior.Proposal, error) {
	p.events = append(p.events, es...)
	return behavior.Proposal{}, nil
}

// Two subscriptions share the facts of a tick. The numbers of the queue start
// again each tick, the registry counts deliveries across ticks.
func TestNativeSourceSequenceAndGoDeliverySequenceAreDistinctContracts(t *testing.T) {
	g := game.New(game.Config{Seed: 98, Width: 32, Height: 24})
	items := &sourceSequenceProvider{id: "test.sequence_items", kind: behavior.EventKind(event.KindItemAdded)}
	builds := &sourceSequenceProvider{id: "test.sequence_builds", kind: behavior.EventKind(event.KindBuildingConstructed)}
	facts := &queueFacts{}
	facts.Clock = func() uint64 { return uint64(g.Tick()) }
	h, err := Attach(g, Sources{Facts: facts}, nil, testModule(items, builds))
	if err != nil {
		t.Fatal(err)
	}
	raw := &rawFacts{}
	h.host = scripting.InOrder([]string{"test", "raw"}, append(h.Entries(), scripting.Entry{Plugin: "raw", Host: raw})...)
	facts.Thing(event.Thing{Verb: event.KindItemAdded, ID: 3, What: "wood"})
	facts.Zone(event.Zone{Verb: event.KindZoneAdded}) // nobody asked for it
	g.Step(1)
	if len(items.events) != 1 || len(raw.got) != 1 {
		t.Fatalf("first tick: items=%+v raw=%+v", items.events, raw.got)
	}
	warmup, before := items.events[0].Sequence, uint64(g.Tick())
	facts.Thing(event.Thing{Verb: event.KindItemAdded, ID: 4, What: "steel"})
	facts.BuildingConstructed(event.BuildingConstructed{BuildingID: 5, BuildingKind: "bed", X: 12, Y: 10})
	raw.got = nil
	g.Step(1)
	if len(items.events) != 2 || len(builds.events) != 1 || len(raw.got) != 2 {
		t.Fatalf("a subscription lost a fact: items=%+v builds=%+v raw=%+v", items.events, builds.events, raw.got)
	}
	item, build := items.events[1], builds.events[0]
	if item.Subject != 4 || item.Tick != before || build.Tick != before || item.Sequence <= warmup || build.Sequence <= item.Sequence {
		t.Fatalf("deliveries out of order: warmup=%d item=%+v build=%+v", warmup, item, build)
	}
	a, b := raw.got[0], raw.got[1]
	if a.Kind() != event.KindItemAdded || b.Kind() != event.KindBuildingConstructed || a.Meta().Sequence != 1 ||
		b.Meta().Sequence <= 1 || a.Meta().Tick != before || b.Meta().Tick != before {
		t.Fatalf("the queue's own numbers: %+v %+v", a.Meta(), b.Meta())
	}
	if item.Sequence == a.Meta().Sequence || build.Sequence == b.Meta().Sequence || len(h.Failures()) != 0 {
		t.Fatalf("a delivery number is not a source number: (%d,%d) (%d,%d), failures %v",
			item.Sequence, build.Sequence, a.Meta().Sequence, b.Meta().Sequence, h.Failures())
	}
}

// A provider's command is enclosed for the facts, the core's facts pass
// through, and an incident is told at once.
func TestFactsLearnWhoseCommandRuns(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 32, Height: 24})
	facts := &queueFacts{}
	told := &sourceSequenceProvider{id: "test.incidents", kind: behavior.IncidentFired}
	h, err := Attach(g, Sources{Facts: facts}, nil, testModule(told))
	if err != nil {
		t.Fatal(err)
	}
	c := wallFrame(0, 5, 4)
	h.Enqueue(c)
	c.Provider, c.Request, c.X = "test.incidents", 4, 7
	h.Enqueue(c)
	c.X, c.Request = -3, 5
	h.Enqueue(c)
	h.ApplyPending()
	if want := []string{"begin 0 test.incidents/4", "end true", "begin 0 test.incidents/5", "end false"}; !slices.Equal(facts.calls, want) {
		t.Fatalf("calls %q, want %q", facts.calls, want)
	}
	h.Fact(game.S1Fact{Kind: game.S1FactIncident, Tick: 3, Name: "cold_snap", Reason: "weather"})
	if len(told.events) != 1 || told.events[0].Name != "cold_snap" || told.events[0].Category != "weather" || facts.calls[4] != "fact cold_snap" {
		t.Fatalf("incident %+v, facts %q", told.events, facts.calls)
	}
}

type calendarProvider struct{ sourceSequenceProvider }

func (p *calendarProvider) Manifest() behavior.Manifest {
	m := p.sourceSequenceProvider.Manifest()
	m.Events = []behavior.EventKind{behavior.HourTick, behavior.DayTick}
	return m
}

func TestHourAndDayComeAtTheirFirstTick(t *testing.T) {
	g := game.New(game.Config{Seed: 5, Width: 24, Height: 16})
	p := &calendarProvider{sourceSequenceProvider{id: "test.calendar"}}
	if _, err := attachProviders(g, p); err != nil {
		t.Fatal(err)
	}
	g.Step(2500*25 + 1)
	hours, days := 0, 0
	for i, e := range p.events {
		if e.Tick%2500 != 0 {
			t.Fatalf("%s at tick %d", e.Kind, e.Tick)
		}
		if e.Kind == behavior.DayTick {
			days++
			if n := p.events[i+1]; n.Kind != behavior.HourTick || n.Tick != e.Tick {
				t.Fatalf("the day is not told before its hour: %+v", n)
			}
		} else {
			hours++
		}
	}
	if hours < 25 || days < 1 || days > 2 {
		t.Fatalf("%d hours, %d days", hours, days)
	}
}
