// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behaviorhost

import (
	"rimworld-go/api/internal/facet"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/area"
	"rimworld-go/pkg/behavior"
)

type receiptScripts struct{ events []scripting.Event }

func (r *receiptScripts) Fire(ev scripting.Event, _ scripting.World, _ ...scripting.PawnReader) scripting.Result {
	r.events = append(r.events, ev)
	return scripting.Result{}
}

func (r *receiptScripts) receipts(t *testing.T) []scripting.CommandReceipt {
	t.Helper()
	var got []scripting.CommandReceipt
	for _, ev := range r.events {
		if ev.Hook == scripting.OnCommandResult {
			got = append(got, ev.Receipt)
		}
	}
	return got
}

func receiptCommand(t *testing.T, h *Runner, sink *receiptScripts, c behavior.Command) (string, scripting.CommandReceipt) {
	t.Helper()
	sink.events = nil
	c.Provider, c.Request = "test.provider", 77
	reason := h.ApplyNow(c)
	receipts := sink.receipts(t)
	if len(receipts) != 1 {
		t.Fatalf("one receipt expected; got %+v", sink.events)
	}
	rc := receipts[0]
	if rc.Provider != c.Provider || rc.Request != c.Request || rc.Kind != c.Kind ||
		rc.Reason != reason || rc.Applied != (reason == "") {
		t.Fatalf("receipt %+v differs from authoritative command %+v, refusal %q", rc, c, reason)
	}
	for _, ev := range sink.events {
		if ev.Hook == scripting.OnPlayerCommand || ev.Hook == scripting.OnPlayerEdit {
			t.Fatalf("provider command was delivered as a player event: %+v", ev)
		}
	}
	return reason, rc
}

func TestAuthoritativeReceiptsUseNewObjectIDs(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 1, Width: 30, Height: 20}, sink)

	reason, placed := receiptCommand(t, h, sink, behavior.Command{
		Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: 5, Y: 4,
	})
	if reason != "" || placed.Created == 0 || !receiptHasFrame(g, placed.Created) {
		t.Fatalf("new frame receipt = %+v, reason = %q", placed, reason)
	}
	reason, refused := receiptCommand(t, h, sink, behavior.Command{
		Kind: command.DesignateBuild, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: -1, Y: -1,
	})
	if reason != "placement_refused" || refused.Applied || refused.Created != 0 {
		t.Fatalf("bad placement receipt = %+v, reason = %q", refused, reason)
	}

	_, storage := receiptCommand(t, h, sink, behavior.Command{Kind: command.DesignateStockpile, X: 2, Y: 10, X2: 3, Y2: 11})
	if storage.Created == 0 {
		t.Fatal("stockpile creation returned zero ID")
	}
	if !receiptHasZone(g, storage.Created) {
		t.Fatalf("new stockpile ID %d does not exist", storage.Created)
	}
	_, repeat := receiptCommand(t, h, sink, behavior.Command{Kind: command.DesignateStockpile, X: 2, Y: 10, X2: 3, Y2: 11})
	if repeat.Created != 0 {
		t.Fatalf("repaint returned existing ID %d as newly created", repeat.Created)
	}

	_, spawned := receiptCommand(t, h, sink, behavior.Command{Kind: command.ScriptSpawn, Name: "core.wood", Count: 5})
	if spawned.Created == 0 {
		t.Fatal("spawned item has no actual creation ID")
	}
	foundStack := false
	for _, st := range g.World().Items {
		foundStack = foundStack || uint64(st.ID) == spawned.Created
	}
	if !foundStack {
		t.Fatalf("spawn receipt referenced missing stack: %+v", spawned)
	}

	_, food := receiptCommand(t, h, sink, behavior.Command{Kind: command.EditFoodPolicy, Mode: command.FoodPolicyCreate, Index: -1, Name: "Night rations"})
	if food.Created == 0 {
		t.Fatalf("new food policy ID missing: %+v", food)
	}
	foundFood := false
	for _, p := range facet.BehaviorDiets(g) {
		foundFood = foundFood || uint64(p.ID) == food.Created && p.Name == "Night rations"
	}
	if !foundFood {
		t.Fatalf("food policy %d absent from authoritative book", food.Created)
	}

	_, apparel := receiptCommand(t, h, sink, behavior.Command{Kind: command.EditApparelPolicy, Mode: command.ApparelPolicyCreate, Index: -1, Name: "Night patrol"})
	if apparel.Created == 0 {
		t.Fatalf("new apparel policy ID missing: %+v", apparel)
	}
	foundApparel := false
	for _, p := range g.World().Gear.Policies {
		foundApparel = foundApparel || uint64(p.ID) == apparel.Created && p.Name == "Night patrol"
	}
	if !foundApparel {
		t.Fatalf("apparel policy %d absent from authoritative book", apparel.Created)
	}

	_, areaReceipt := receiptCommand(t, h, sink, behavior.Command{Kind: command.CreateArea, Name: "Animal lane"})
	if areaReceipt.Created == 0 || !receiptHasArea(g, areaReceipt.Created) {
		t.Fatalf("created area ID invalid: %+v", areaReceipt)
	}
	for len(g.Areas()) < area.MaxAreas {
		receiptCommand(t, h, sink, behavior.Command{Kind: command.CreateArea})
	}
	reason, over := receiptCommand(t, h, sink, behavior.Command{Kind: command.CreateArea})
	if reason != "area_limit" || over.Applied || over.Created != 0 {
		t.Fatalf("area cap receipt = %+v, reason = %q", over, reason)
	}
}

func TestRejectedPolicyEditHasFailedReceipt(t *testing.T) {
	sink := &receiptScripts{}
	_, h := listenedGame(t, game.Config{Seed: 7, Width: 24, Height: 16}, sink)
	for _, c := range []behavior.Command{
		{Kind: command.SetFoodPolicy, Pawn: 123456, Index: 1},
		{Kind: command.EditApparelPolicy, Mode: command.ApparelPolicyRename, Index: 999, Name: "missing"},
	} {
		reason, rc := receiptCommand(t, h, sink, c)
		if reason != "invalid_policy" || rc.Applied || rc.Created != 0 {
			t.Fatalf("invalid policy action falsely accepted: %+v, reason %q", rc, reason)
		}
	}
}

func TestPlayerOriginalValuesAndNoOpEditOrdering(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 4, Width: 24, Height: 16}, sink)
	pawn, err := g.SpawnNamedPawn(4, 4, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	c := behavior.Command{Kind: command.SetSchedule, Pawn: uint64(pawn), Index: 4, Mode: 0, MapSet: true, Map: uint32(g.ViewedMap())}
	if reason := h.ApplyNow(c); reason != "" {
		t.Fatalf("schedule refused: %q", reason)
	}
	if len(sink.events) != 2 || sink.events[0].Hook != scripting.OnPlayerCommand || sink.events[1].Hook != scripting.OnPlayerEdit {
		t.Fatalf("pre-apply / post-apply order wrong: %+v", sink.events)
	}
	pre := sink.events[0].PlayerCommand
	edit := sink.events[1].Edit
	if pre.Kind != c.Kind || pre.Map != c.Map || pre.Command != c || edit.Command != c {
		t.Fatalf("original command lost: pre=%+v edit=%+v", pre, edit)
	}
	sink.events = nil
	if reason := h.ApplyNow(c); reason != "" || len(sink.events) != 2 {
		t.Fatalf("same-value manual edit missed: refusal=%q events=%+v", reason, sink.events)
	}
	mine := behavior.Command{Kind: command.DesignateMine, X: 7, Y: 8, X2: 9, Y2: 8}
	sink.events = nil
	if reason := h.ApplyNow(mine); reason != "" || len(sink.events) != 2 ||
		sink.events[0].PlayerCommand.Command != mine || sink.events[1].Edit.Command != mine {
		t.Fatalf("mining manual event incorrect: refusal=%q events=%+v", reason, sink.events)
	}
}

func TestInvalidWorkAndMissingPawnRefusedWithoutPostEdit(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 5, Width: 24, Height: 16}, sink)
	before := g.StateHash()
	for _, tc := range []struct {
		c    behavior.Command
		want string
	}{
		{behavior.Command{Kind: command.SetWorkEnabled, Pawn: 9999, Work: command.WorkType(255), Enabled: true}, "invalid_work"},
		{behavior.Command{Kind: command.SetWorkPriority, Pawn: 9999, Work: command.WorkType(255), Count: 1}, "invalid_work"},
		{behavior.Command{Kind: command.SetSchedule, Pawn: 9999, Index: 4, Mode: 1}, "unknown_pawn"},
	} {
		sink.events = nil
		if reason := h.ApplyNow(tc.c); reason != tc.want {
			t.Fatalf("%+v: got refusal %q, want %q", tc.c, reason, tc.want)
		}
		if len(sink.events) != 1 || sink.events[0].Hook != scripting.OnPlayerCommand ||
			sink.events[0].PlayerCommand.Command != tc.c {
			t.Fatalf("refused command emitted a post-edit: %+v", sink.events)
		}
	}
	if after := g.StateHash(); after != before {
		t.Fatalf("refused player commands mutated authoritative state: %x -> %x", before, after)
	}
}

func receiptHasFrame(g *game.Game, id uint64) bool {
	for _, f := range g.World().Frames {
		if uint64(f.ID) == id {
			return true
		}
	}
	return false
}
func receiptHasZone(g *game.Game, id uint64) bool {
	for _, z := range g.World().Zones {
		if uint64(z.ID) == id {
			return true
		}
	}
	return false
}
func receiptHasArea(g *game.Game, id uint64) bool {
	for _, a := range g.Areas() {
		if uint64(a.ID) == id {
			return true
		}
	}
	return false
}

func TestCancelPendingProviderCommandsExactOrderAndReceipts(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 31, Width: 30, Height: 20}, sink)
	// The player and similarly prefixed providers must remain queued.
	cmd := func(provider string, request uint64, x int) behavior.Command {
		return behavior.Command{Provider: provider, Request: request, Kind: command.DesignateBuild,
			MapSet: true, Map: 0, Build: uint8(construction.Wall), Stuff: uint8(item.Wood), X: x, Y: 4}
	}
	for _, c := range []behavior.Command{cmd("test.off", 1, 5), cmd("", 2, 6), cmd("test.off.other", 3, 7), cmd("test.off", 4, 8), cmd("test.on", 5, 9)} {
		h.Enqueue(c)
	}
	k := g.Tick()
	if n := h.CancelPendingProviderCommands(""); len(n) != 0 {
		t.Fatal(n)
	}
	if n := h.CancelPendingProviderCommands("test.off"); len(n) != 2 || n[0] != cmd("test.off", 1, 5) || n[1] != cmd("test.off", 4, 8) {
		t.Fatal(n)
	}
	if g.Tick() != k || len(g.World().Frames) != 0 {
		t.Fatal("cancellation applied commands or advanced tick")
	}
	rc := sink.receipts(t)
	if len(rc) != 2 {
		t.Fatal(rc)
	}
	for i, req := range []uint64{1, 4} {
		if rc[i].Provider != "test.off" || rc[i].Request != req || rc[i].Applied || rc[i].Reason != "provider_canceled" || rc[i].Created != 0 {
			t.Fatal(rc)
		}
	}
	if n := h.CancelPendingProviderCommands("test.off"); len(n) != 0 {
		t.Fatal(n)
	}
	h.ApplyPending()
	rc = sink.receipts(t)
	if len(rc) != 4 || rc[2].Request != 3 || rc[3].Request != 5 || !rc[2].Applied || !rc[3].Applied {
		t.Fatal(rc)
	}
	f := g.World().Frames
	if len(f) != 3 {
		t.Fatal(f)
	}
	for i, x := range []int{6, 7, 9} {
		if f[i].X != x {
			t.Fatal(f)
		}
	}
}

type cancelReceiptProvider struct {
	w0cRecordedInputProvider
	receipts []behavior.CommandReceiptFacts
}

func (p *cancelReceiptProvider) Manifest() behavior.Manifest {
	m := p.w0cRecordedInputProvider.Manifest()
	m.Events = []behavior.EventKind{behavior.CommandResult}
	m.Capabilities = append(m.Capabilities, behavior.SubscribeEvents)
	return m
}

func (p *cancelReceiptProvider) OnEvents(_ behavior.ReadView, _ []byte, events []behavior.Event) (behavior.Proposal, error) {
	for _, e := range events {
		if e.Receipt == nil {
			continue
		}
		p.receipts = append(p.receipts, *e.Receipt)
		if e.Receipt.Reason == "provider_canceled" {
			c := wallFrame(0, 7, 7)
			c.Request = 17
			return behavior.Proposal{Commands: []behavior.Command{c}}, nil
		}
	}
	return behavior.Proposal{}, nil
}

func TestCancelPendingProviderCommandsRecordedInputCannotRequeueFromReceipt(t *testing.T) {
	g := game.New(game.Config{Seed: 17, Width: 32, Height: 32})
	p := &cancelReceiptProvider{}
	h, err := attachProviders(g, p)
	if err != nil {
		t.Fatal(err)
	}
	g.Step(3)
	k := uint64(g.Tick())
	if err := h.DeliverRecordedModInput("test", k, func() error { p.chosen = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if n := h.CancelPendingProviderCommands(p.Manifest().ID); len(n) != 1 {
		t.Fatal(n)
	}
	if uint64(g.Tick()) != k || len(g.World().Frames) != 0 {
		t.Fatal("cancellation advanced or applied native commands")
	}
	if len(p.receipts) != 2 || p.receipts[0].Reason != "provider_canceled" || p.receipts[0].Applied || p.receipts[1].Request != 17 || p.receipts[1].Applied {
		t.Fatal(p.receipts)
	}
	g.Step(1)
	if len(g.World().Frames) != 0 {
		t.Fatal("receipt callback requeued canceled work")
	}
	// This is not a permanent disable. A later independently admitted input
	// must still be able to submit native commands.
	if err := h.DeliverRecordedModInput("test", uint64(g.Tick()), func() error { p.chosen = true; return nil }); err != nil {
		t.Fatal(err)
	}
	g.Step(1)
	if f := g.World().Frames; len(f) != 1 || f[0].X != 6 {
		t.Fatal(f)
	}
}

func TestCancelPendingProviderExactRequestSubset(t *testing.T) {
	sink := &receiptScripts{}
	_, h := listenedGame(t, game.Config{Seed: 31, Width: 30, Height: 20}, sink)
	first := wallFrame(0, 5, 7)
	first.Provider = "test"
	first.Request = 1
	other := wallFrame(0, 6, 7)
	other.Provider = "test"
	other.Request = 2
	h.Enqueue(first)
	h.Enqueue(other)
	if canceled := h.CancelPendingProviderCommands("test", first.Request); len(canceled) != 1 || canceled[0] != first {
		t.Fatal(canceled)
	}
	h.ApplyPending()
	r := sink.receipts(t)
	if len(r) != 2 || r[0].Request != 1 || r[0].Applied || r[1].Request != 2 || !r[1].Applied {
		t.Fatal(r)
	}
}

func TestApplyPendingProviderExactRequestSubset(t *testing.T) {
	sink := &receiptScripts{}
	g, h := listenedGame(t, game.Config{Seed: 31, Width: 30, Height: 20}, sink)
	cmd := func(provider string, request uint64, x int) behavior.Command {
		c := wallFrame(0, x, 7)
		c.Provider = provider
		c.Request = request
		return c
	}
	for _, c := range []behavior.Command{cmd("test", 1, 5), cmd("", 2, 6), cmd("test.other", 3, 7), cmd("test", 4, 8), cmd("test", 5, 9)} {
		h.Enqueue(c)
	}
	k := g.Tick()
	if err := h.ApplyPendingProviderRequests("test", []uint64{1, 99}); err == nil {
		t.Fatal("accepted absent request")
	}
	if len(sink.receipts(t)) != 0 || len(g.World().Frames) != 0 {
		t.Fatal("failed selection mutated queue")
	}
	if err := h.ApplyPendingProviderRequests("test", []uint64{4, 1}); err != nil {
		t.Fatal(err)
	}
	r := sink.receipts(t)
	if len(r) != 2 || r[0].Request != 1 || r[1].Request != 4 || !r[0].Applied || !r[1].Applied || g.Tick() != k {
		t.Fatal(r)
	}
	if len(g.World().Frames) != 2 {
		t.Fatal("no actual frames")
	}
	h.ApplyPending()
	r = sink.receipts(t)
	if len(r) != 4 || r[2].Request != 3 || r[3].Request != 5 || !r[2].Applied || !r[3].Applied || len(g.World().Frames) != 5 {
		t.Fatal(r)
	}
}
