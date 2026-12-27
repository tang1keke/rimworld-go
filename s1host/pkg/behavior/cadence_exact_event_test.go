// SPDX-License-Identifier: GPL-3.0-only

package behavior

import (
	"errors"
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

type exactWakeProvider struct {
	manifest Manifest
	exact    bool
	calls    []DueReason
	events   []Event
	fail     bool
}

func (p *exactWakeProvider) Manifest() Manifest       { return p.manifest }
func (p *exactWakeProvider) PreserveWakeEvents() bool { return p.exact }
func (p *exactWakeProvider) OnDue(c DueContext) (Proposal, error) {
	p.calls = append(p.calls, c.Reason)
	if c.Event != nil {
		p.events = append(p.events, *c.Event)
		if p.fail {
			return Proposal{}, errors.New("original event admission refused")
		}
	}
	return Proposal{}, nil
}
func (p *exactWakeProvider) OnEvents(_ ReadView, _ []byte, _ []Event) (Proposal, error) {
	return Proposal{}, errors.New("original subscriber admission refused")
}
func (p *exactWakeProvider) Propose(ReadView, []byte) (Proposal, error) { return Proposal{}, nil }
func (p *exactWakeProvider) HandleCommand(ReadView, []byte, uint16, []byte) (Proposal, error) {
	return Proposal{}, errors.New("original command admission refused")
}

func TestExactWakePreservesOriginalEventsAfterInterval(t *testing.T) {
	for _, exact := range []bool{false, true} {
		p := &exactWakeProvider{exact: exact, manifest: dueManifest(Cadence{
			Name: "hourly", Scope: ScopeMap, Interval: 5, WakeOn: []EventKind{PlayerEdit},
		})}
		p.manifest.Events = []EventKind{PlayerEdit}
		r := NewRegistry()
		if err := r.Register(p); err != nil {
			t.Fatal(err)
		}
		v := &registryReadView{tick: 10}
		query := func() ReadView { return v }
		submit := func(string, []command.Command) error { return nil }
		r.Due(p.manifest.ID, "hourly", 10, 0, 0, v, submit)
		for _, tick := range []uint64{9, 10} {
			r.Deliver(Event{Kind: PlayerEdit, Tick: tick, Subject: tick}, query, submit)
		}
		r.Due(p.manifest.ID, "hourly", 10, 0, 0, v, submit)
		if exact {
			if !slices.Equal(p.calls, []DueReason{DueInterval, DueEvent, DueEvent}) ||
				len(p.events) != 2 || p.events[0].Tick != 9 || p.events[1].Tick != 10 ||
				p.events[0].Sequence+1 != p.events[1].Sequence ||
				p.events[0].Subject != 9 || p.events[1].Subject != 10 {
				t.Fatalf("lost or restamped original events: %v %+v", p.calls, p.events)
			}
		} else if !slices.Equal(p.calls, []DueReason{DueInterval}) {
			t.Fatalf("legacy cadence changed: %v", p.calls)
		}
		if len(r.Failures()) != 0 {
			t.Fatalf("duplicated subscriber delivery: %+v", r.Failures())
		}
	}
}

func TestOriginalCallbackFailureSurvivesSameDispatchTick(t *testing.T) {
	for _, path := range []string{"wake", "subscriber", "command"} {
		t.Run(path, func(t *testing.T) {
			p := &exactWakeProvider{exact: true, fail: true, manifest: dueManifest(Cadence{Name: "hourly", Scope: ScopeMap, Interval: 5})}
			p.manifest.EveryTicks = 5
			if path == "wake" {
				p.manifest.Cadences[0].WakeOn = []EventKind{PlayerEdit}
			} else {
				p.manifest.Events = []EventKind{PlayerEdit}
			}
			r := NewRegistry()
			if err := r.Register(p); err != nil {
				t.Fatal(err)
			}
			v := &registryReadView{tick: 10}
			query := func() ReadView { return v }
			submit := func(string, []command.Command) error { return nil }
			if path == "command" {
				if err := r.HandleModCommand("test", p.manifest.ID, 10, 1, nil, query, submit); err == nil {
					t.Fatal("command accepted")
				}
			} else {
				r.Deliver(Event{Kind: PlayerEdit, Tick: 9, Subject: 1}, query, submit)
			}
			before := r.Failures()
			if len(before) != 1 {
				t.Fatalf("missing original failure: %+v", before)
			}
			r.Propose(p.manifest.ID, 10, v, submit)
			if !slices.Equal(before, r.Failures()) {
				t.Fatalf("same-K success erased failure: before=%+v after=%+v", before, r.Failures())
			}
			v.tick = 11
			r.Propose(p.manifest.ID, 11, v, submit)
			if len(r.Failures()) != 0 {
				t.Fatalf("next tick retained stale diagnostics: %+v", r.Failures())
			}
		})
	}
}
