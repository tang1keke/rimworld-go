// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

//go:build pre_silva_native_host

// Old env-import TinyGo fixtures. Rebuild to six rimworld imports before
// re-enabling the selected-provider fleet integration suite.

package wasmhost_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zeebo/xxh3"

	"rimworld-go/api/headless"
	"rimworld-go/api/wasmhost"
	"rimworld-go/pkg/modapi"
)

type guestCase struct {
	tag, namespace string
	kind           modapi.CommandKind
	cap            modapi.Capability
}

var sixGuests = []guestCase{
	{"spawn", "w8spawn", modapi.ScriptSpawn, modapi.SpawnItemsCap},
	{"spawn_alt", "w8spawn_alt", modapi.ScriptSpawn, modapi.SpawnItemsCap},
	{"stock", "w8stock", modapi.DesignateStockpile, modapi.ConfigureHaul},
	{"wall", "w8wall", modapi.DesignateBuild, modapi.PlaceFrames},
	{"message", "w8note", modapi.ScriptMessage, modapi.PostMessages},
	{"message_alt", "w8note_alt", modapi.ScriptMessage, modapi.PostMessages},
}

func wasmGuests(t *testing.T, selected []guestCase) []wasmhost.Guest {
	t.Helper()
	out := make([]wasmhost.Guest, 0, len(selected))
	for _, g := range selected {
		file := filepath.Join("..", "internal", "wasm", "testdata", "typedgo", g.tag+".wasm")
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		spec := wasmhost.Spec{
			Namespace:  g.namespace,
			ProviderID: g.namespace + ".run",
			ABIVersion: wasmhost.ABI, StateVersion: 1,
			AssetVersion: "tinygo-0.44-typed-v2",
			AssetSize:    len(b), AssetXXH3: xxh3.Hash(b),
			FuelPerCall: 2 << 20, MemoryPages: 256,
			Capabilities: []modapi.Capability{
				modapi.ReadWorld, modapi.ProposeCommands,
				modapi.SubscribeEvents, g.cap,
			},
			Cadences: []modapi.Cadence{{Name: "on", Scope: modapi.ScopeMap, Interval: 1}},
			Events:   []modapi.EventKind{modapi.CommandResult},
		}
		out = append(out, wasmhost.Guest{Spec: spec, Bytes: b})
	}
	return out
}

func TestNativeHeadlessSixIndependentTinyGoGuestsTypedCommandsAndFreshRestore(t *testing.T) {
	assets := wasmGuests(t, sixGuests)
	fleet, err := wasmhost.OpenFleet(context.Background(), nil, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer fleet.Close()
	if len(fleet.Hosts) != 6 || len(fleet.Modules) != 6 {
		t.Fatalf("missing independent TinyGo guests: hosts=%d modules=%d", len(fleet.Hosts), len(fleet.Modules))
	}
	for i, m := range fleet.Modules {
		if len(m.Providers) != 1 || m.Providers[0] != modapi.Provider(fleet.Hosts[i]) {
			t.Fatalf("native fallback or duplicate selected %s", m.ID)
		}
	}
	session, err := headless.New(headless.Config{Seed: 45, Width: 80, Height: 50, Modules: fleet.Modules})
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string][]headless.CommandReceiptObservation{}
	session.ObserveCommandReceipts(func(o headless.CommandReceiptObservation) {
		recorded[o.Provider] = append(recorded[o.Provider], o)
	})
	for i := 0; i < 8; i++ {
		if err := session.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("real native tick=%d guest hosts=%d receiptProviders=%d failures=%v",
		session.Tick(), len(fleet.Hosts), len(recorded), session.Failures())
	for _, g := range sixGuests {
		id := g.namespace + ".run"
		rec := recorded[id]
		if len(rec) != 1 || !rec[0].Receipt.Applied || rec[0].Receipt.Kind != g.kind {
			t.Fatalf("guest %s actual native receipt missing/wrong: %+v", id, rec)
		}
		state, ok := session.ProviderState(id)
		if !ok || len(state) < 8 || !bytes.HasPrefix(state, []byte("RGWS")) {
			t.Fatalf("Wasm provider %s did not own saved state", id)
		}
		runs := binary.LittleEndian.Uint32(state[len(state)-8 : len(state)-4])
		seen := binary.LittleEndian.Uint32(state[len(state)-4:])
		if runs != 1 || seen != 1 {
			t.Fatalf("guest %s was not executed and notified: runs=%d guestReceipts=%d", id, runs, seen)
		}
		t.Logf("GUEST_EXEC %s nativeRegistration=0 guestRuns=%d request=%d kind=%d receiptApplied=true receiptCreated=%d guestReceipts=%d",
			id, runs, rec[0].Receipt.Request, rec[0].Receipt.Kind, rec[0].Receipt.Created, seen)
	}
	if len(session.Failures()) != 0 {
		t.Fatalf("unexpected guest failures %+v", session.Failures())
	}
	view := session.ReadView()
	if len(view.ItemIDs(0)) == 0 {
		t.Fatal("native Game did not spawn actual item")
	}
	area, ok := view.(interface {
		Stockpiles(uint32) []modapi.Stockpile
	})
	if !ok || len(area.Stockpiles(0)) == 0 {
		t.Fatal("native Game lacks actual stockpile from Wasm")
	}
	frames, ok := view.(interface{ Frames(uint32) []modapi.Frame })
	if !ok || len(frames.Frames(0)) == 0 {
		t.Fatal("native Game lacks frame from Wasm DesignateBuild")
	}
	if len(session.World().Messages) < 2 {
		t.Fatalf("Wasm messages not native world events: %v", session.World().Messages)
	}
	hash := session.StateHash()
	saved, err := session.Checkpoint("typed-fleet")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := wasmhost.OpenFleet(context.Background(), nil, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	reloaded, err := headless.Resume(saved, fresh.Modules, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.StateHash() != hash {
		t.Fatalf("fresh TinyGo VM lost native Game/guest state %x %x", hash, reloaded.StateHash())
	}
	for i := 0; i < 5; i++ {
		if err := session.Step(1); err != nil {
			t.Fatal(err)
		}
		if err := reloaded.Step(1); err != nil {
			t.Fatal(err)
		}
		if session.StateHash() != reloaded.StateHash() {
			t.Fatalf("fresh Wasm continued Game divergence at tick %d: %x != %x", session.Tick(), session.StateHash(), reloaded.StateHash())
		}
	}
	if len(reloaded.Failures()) > 0 {
		t.Fatalf("fresh guests failed %v", reloaded.Failures())
	}
	t.Logf("real headless Game six separate compiled TinyGo binaries, six distinct provider receipts, items+stockpile+frame+messages, fresh Wasm Save/Load and 5 continuous ticks StateHash PASS")
}

func TestNativeHeadlessTypedV2DeniedGuestDoesNotBlockOtherModule(t *testing.T) {
	guests := wasmGuests(t, []guestCase{
		{"stock", "w8denied", modapi.DesignateStockpile, modapi.SpawnItemsCap},
		{"message", "w8allowed", modapi.ScriptMessage, modapi.PostMessages},
	})
	fleet, err := wasmhost.OpenFleet(context.Background(), nil, guests)
	if err != nil {
		t.Fatal(err)
	}
	defer fleet.Close()
	s, err := headless.New(headless.Config{Seed: 72, Width: 80, Height: 50, Modules: fleet.Modules})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string][]headless.CommandReceiptObservation{}
	s.ObserveCommandReceipts(func(x headless.CommandReceiptObservation) {
		seen[x.Provider] = append(seen[x.Provider], x)
	})
	for i := 0; i < 6; i++ {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	denied := seen["w8denied.run"]
	allowed := seen["w8allowed.run"]
	if len(denied) == 0 || len(allowed) != 1 {
		t.Fatalf("missing accepted/denied native receipts denied=%+v allowed=%+v", denied, allowed)
	}
	if denied[0].Receipt.Applied || denied[0].Receipt.Kind != modapi.DesignateStockpile ||
		denied[0].Receipt.Reason != "capability_denied" {
		t.Fatalf("bad gate denial=%+v", denied[0])
	}
	if !allowed[0].Receipt.Applied || allowed[0].Receipt.Kind != modapi.ScriptMessage {
		t.Fatalf("valid neighbor was blocked: %+v", allowed[0])
	}
	if len(s.World().Messages) == 0 {
		t.Fatal("authorized neighbor did not change real Game world")
	}
	r, ok := s.ReadView().(interface {
		Stockpiles(uint32) []modapi.Stockpile
	})
	if !ok || len(r.Stockpiles(0)) != 0 {
		t.Fatalf("denied Wasm stockpile was partially applied: %+v", r)
	}
	for _, f := range s.Failures() {
		if f.ID != "w8denied.run" {
			t.Fatalf("other provider suffered denied guest: %+v", f)
		}
	}
	saved, err := s.Checkpoint("denied-isolated")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := wasmhost.OpenFleet(context.Background(), nil, guests)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	loaded, err := headless.Resume(saved, fresh.Modules, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != s.StateHash() {
		t.Fatal("denied guest changed state on restore")
	}
	t.Logf("native capability gate denied stockpile with authoritative receipt, no stockpile made, independent Wasm message applied and saved hash kept")
}

func TestNativeHeadlessWasmCustomModCommandBinaryPayloadAndReceipt(t *testing.T) {
	cases := wasmGuests(t, []guestCase{{
		"mod", "w8custom", modapi.ScriptMessage, modapi.PostMessages,
	}})
	cases[0].Spec.ModCommands = true
	f, err := wasmhost.OpenFleet(context.Background(), nil, cases)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := headless.New(headless.Config{Seed: 25, Width: 60, Height: 30, Modules: f.Modules})
	if err != nil {
		t.Fatal(err)
	}
	var seen []headless.CommandReceiptObservation
	s.ObserveCommandReceipts(func(r headless.CommandReceiptObservation) { seen = append(seen, r) })
	// Application-owned Module/Name/ModKind/Payload pass the native
	// registry, then the guest gets EXACT byte-frozen custom arguments.
	cmd := modapi.Command{
		Kind: modapi.ModCommand, Module: "w8custom", Name: "w8custom.run",
		ModKind: 77, Payload: "bin\x00\xff", Map: 0, MapSet: true,
	}
	if err := s.ApplyNow(cmd); err != nil {
		t.Fatalf("registered guest ModCommand refused: %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 1 || seen[0].Provider != "w8custom.run" ||
		!seen[0].Receipt.Applied || seen[0].Receipt.Kind != modapi.ScriptMessage {
		t.Fatalf("custom payload not translated into authoritative native command/receipt: %+v failures=%+v", seen, s.Failures())
	}
	if len(s.World().Messages) == 0 {
		t.Fatal("custom ModCommand did not change real Game world")
	}
	// The native owner adds its ordinary refusal notice for a malformed
	// payload, but cannot apply a second guest-generated message command.
	baseline := len(s.World().Messages)
	deniedCommand := cmd
	deniedCommand.Payload = "wrong"
	if err := s.ApplyNow(deniedCommand); err == nil {
		t.Fatal("corrupt custom ModCommand silently accepted")
	}
	if len(s.World().Messages) != baseline+1 ||
		!strings.Contains(s.World().Messages[baseline].Text, "dropped a command") ||
		len(seen) != 1 {
		t.Fatalf("bad payload changed authoritative guest action instead of only a native refusal notice: messages=%+v receipts=%+v", s.World().Messages, seen)
	}

	b, ok := s.ProviderState("w8custom.run")
	if !ok || len(b) < 8 || binary.LittleEndian.Uint32(b[len(b)-8:]) != 1 {
		t.Fatalf("custom guest did not execute: state=%x", b)
	}
	if got := s.Failures(); len(got) != 1 || got[0].ID != "w8custom.run" {
		t.Fatalf("expected one native Registry failure for rejected malformed custom input: %+v", got)
	}
	saved, err := s.Checkpoint("custom-binary")
	if err != nil {
		t.Fatal(err)
	}
	again, err := wasmhost.OpenFleet(context.Background(), nil, cases)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	loaded, err := headless.Resume(saved, again.Modules, nil)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != s.StateHash() {
		t.Fatal("custom handler state lost on VM restore")
	}
	t.Logf("native ModCommand kind=77 payload bytes=5 including NUL and 0xff, real guest generated ScriptMessage command, one applied receipt; Save/load StateHash PASS")
}

func TestNativeHeadlessMeteredTrapIsolatedToOneTinyGoProvider(t *testing.T) {
	assets := wasmGuests(t, []guestCase{
		sixGuests[0],
		{"trap", "w8trap", modapi.ScriptSpawn, modapi.SpawnItemsCap},
	})
	f, err := wasmhost.OpenFleet(context.Background(), nil, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := headless.New(headless.Config{Seed: 52, Width: 80, Height: 50, Modules: f.Modules})
	if err != nil {
		t.Fatal(err)
	}
	applied := map[string]int{}
	s.ObserveCommandReceipts(func(r headless.CommandReceiptObservation) {
		if r.Receipt.Applied {
			applied[r.Provider]++
		}
	})
	for i := 0; i < 4; i++ {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	if applied["w8spawn.run"] != 1 || applied["w8trap.run"] != 0 {
		t.Fatalf("trap affected honest guest submission %v", applied)
	}
	var trapped bool
	for _, f := range s.Failures() {
		if f.ID == "w8trap.run" && strings.Contains(f.Cause, "fuel") {
			trapped = true
		}
		if f.ID != "w8trap.run" {
			t.Fatalf("unrelated guest failed: %+v", f)
		}
	}
	if !trapped {
		t.Fatalf("deliberately unbounded TinyGo guest escaped deterministic fuel: %+v", s.Failures())
	}
	if len(s.ReadView().ItemIDs(0)) == 0 {
		t.Fatal("other Wasm guest did not create real item")
	}
	saved, err := s.Checkpoint("trap-isolated")
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := wasmhost.OpenFleet(context.Background(), nil, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	next, err := headless.Resume(saved, fresh.Modules, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.StateHash() != next.StateHash() {
		t.Fatal("trap impacted canonical Save/Load hash")
	}
	if err := s.Step(1); err != nil {
		t.Fatal(err)
	}
	if err := next.Step(1); err != nil {
		t.Fatal(err)
	}
	if s.StateHash() != next.StateHash() {
		t.Fatal("trap changed fresh Guest's continuation")
	}
	t.Logf("fuel-exhausted guest w8trap native applied=0, w8spawn applied=1, other world progressed, fresh Wasm SaveRestore hash held")
}

func TestFleetExplicitlyAddsTwoWasmOnlyProvidersWithinExistingSelectedModule(t *testing.T) {
	guests := wasmGuests(t, sixGuests[:2])
	for i := range guests {
		guests[i].Spec.Namespace = "w8selected"
		guests[i].Spec.ProviderID = "w8selected." + sixGuests[i].tag
		guests[i].AddToSelectedModule = true
	}
	base := []modapi.Module{{ID: "w8selected", Name: "selected", Version: 17,
		Game: []string{"0.1"}, Release: "1.0"}}
	fleet, err := wasmhost.OpenFleet(context.Background(), base, guests)
	if err != nil {
		t.Fatal(err)
	}
	defer fleet.Close()
	if len(fleet.Modules) != 1 || len(fleet.Modules[0].Providers) != 2 ||
		fleet.Modules[0].Version != 17 || len(base[0].Providers) != 0 {
		t.Fatalf("Wasm-only module injection duplicated native registration %+v", fleet.Modules)
	}
	for i, p := range fleet.Modules[0].Providers {
		if p != modapi.Provider(fleet.Hosts[i]) ||
			p.Manifest().ID != guests[i].Spec.ProviderID {
			t.Fatal("Wasm-only selected module provider was replaced or reordered")
		}
	}
	session, err := headless.New(headless.Config{Seed: 87, Width: 70, Height: 40, Modules: fleet.Modules})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	session.ObserveCommandReceipts(func(r headless.CommandReceiptObservation) {
		if r.Receipt.Applied {
			seen[r.Provider]++
		}
	})
	for i := 0; i < 4; i++ {
		if err := session.Step(1); err != nil {
			t.Fatal(err)
		}
	}
	for _, g := range guests {
		if seen[g.Spec.ProviderID] != 1 {
			t.Fatalf("Wasm-only S1 module-like provider %s got %d real receipts", g.Spec.ProviderID, seen[g.Spec.ProviderID])
		}
	}
	if len(session.Failures()) != 0 {
		t.Fatal(session.Failures())
	}
	t.Logf("one existing selected module, two new Wasm-only provider IDs, native registrations zero, real Game receipts 2")
}

func TestFleetRejectsMissingTrustedReplacementAndPins(t *testing.T) {
	cases := wasmGuests(t, sixGuests[:1])
	if _, err := wasmhost.OpenFleet(context.Background(), nil, []wasmhost.Guest{cases[0], cases[0]}); err == nil {
		t.Fatal("duplicate guest identity accepted")
	}
	wrong := cases[0]
	wrong.Spec.AssetVersion = "wrong-bundle"
	wrong.Spec.AssetXXH3 = 0
	if _, err := wasmhost.OpenFleet(context.Background(), nil, []wasmhost.Guest{wrong}); err == nil {
		t.Fatal("unsigned/unpinned guest accepted")
	}
	if _, err := wasmhost.OpenFleet(context.Background(), []modapi.Module{{
		ID: wrong.Spec.Namespace, Version: 1,
		Providers: []modapi.Provider{},
	}}, cases); err == nil || !strings.Contains(err.Error(), "no selected native provider") {
		t.Fatalf("unapproved auto-append into trusted native module: %v", err)
	}
}
