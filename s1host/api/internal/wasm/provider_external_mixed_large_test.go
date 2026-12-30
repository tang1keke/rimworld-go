package wasm

import (
	"bytes"
	"reflect"
	"testing"

	"rimworld-go/api/headless"
	"rimworld-go/pkg/modapi"
)

// A real native PlayerCommand and a 204035-byte external journal inbound
// share the canonical Game input journal, independent of the Go planner.
// The same exact old Game (and a fresh saved native Game+Silva ModState)
// replay every tick to the original StateHash; the replay Host has NO worker.
func TestW15GenericLargeInputMixedPlayerJournalSaveFreshVMAllTickHashes(t *testing.T) {
	name := "third.party.feed"
	payload := w15Payload(204035)
	code := w15LargeGuest(t, payload)
	spec := w15LargeSpec(name, 0)
	newGame := func(host *Host) *headless.Session {
		t.Helper()
		s, err := headless.New(headless.Config{Seed: 20261122, Width: 32, Height: 32,
			Colony: true, StartNames: []string{"W15 Founder"},
			Modules: []modapi.Module{host.Module()}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	live := w15OpenLarge(t, spec, code, false)
	s := newGame(live)
	s.AttachModState(externalW15ModStateSource{live})
	residents := s.Residents()
	if len(residents) != 1 {
		t.Fatalf("must have one real native player pawn, got %d", len(residents))
	}
	work, ok := headless.WorkColumn(0)
	if !ok {
		t.Fatal("native work column 0 missing")
	}
	cmd := headless.Command{Kind: headless.SetWorkPriority, Pawn: uint64(residents[0].ID), Work: work, Count: 2}
	hashes := []uint64{s.StateHash()}
	exactStart, err := s.Checkpoint("w15-mixed-exact-initial")
	if err != nil {
		t.Fatal(err)
	}
	if s.StateHash() != hashes[0] {
		t.Fatal("saving exact replay initial changed Native Game")
	}
	s.Submit(cmd)
	for range 2 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, s.StateHash())
	}
	outbound := live.DrainExternalRequests()
	if len(outbound) != 1 || !bytes.Equal(outbound[0].OutboundBytes, payload) {
		t.Fatalf("no original large typed selected Guest request: count=%d", len(outbound))
	}
	k := s.Tick()
	if j := s.Journal(); len(j) != 1 || j[0].Command != cmd || j[0].Tick != k-2 {
		t.Fatalf("original manual command was not recorded at first native tick: %+v", j)
	}
	cp, err := live.ExternalCheckpoint()
	if err != nil || len(cp.Pending) != 1 {
		t.Fatalf("no checkpoint for large external request: %v %+v", err, cp)
	}
	saved, err := s.Checkpoint("w15-mixed-original-204035")
	if err != nil {
		t.Fatal(err)
	}
	savedNativeHash := s.StateHash()
	incoming := bytes.Clone(payload)
	for i := range incoming {
		incoming[i] ^= 0x3c
	}
	record := w15InputFrom(outbound[0], k, incoming)
	if err := live.StageExternalInbound(record, false); err != nil {
		t.Fatal(err)
	}
	savedJournal := s.Journal()
	if len(savedJournal) != 1 || savedJournal[0].Command != cmd {
		t.Fatal("player journal changed")
	}
	if staged, err := live.ExternalCheckpoint(); err != nil || len(staged.Incoming) != 1 || !bytes.Equal(staged.Incoming[0].InboundBytes, incoming) {
		t.Fatal("runtime lost exact external reply", err)
	}
	for range 4 {
		if err := s.Step(1); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, s.StateHash())
	}
	if !hasExternalMessage(s) {
		t.Fatal("original large inbound did not reach native typed gate")
	}

	// Full replay from original start: no external worker is installed,
	// and player command plus original K-tick opaque bytes are replayed.
	replayHost := w15OpenLarge(t, spec, code, true)
	replay, err := headless.Resume(exactStart, []modapi.Module{replayHost.Module()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	initialBlobs, initialNotes := replay.TakeLoadedModState()
	if len(initialNotes) != 0 || len(initialBlobs) != 1 {
		t.Fatalf("initial Silva state missing %+v %+v", initialBlobs, initialNotes)
	}
	if err := replayHost.Load(initialBlobs[0].Plugin, initialBlobs[0].File, initialBlobs[0].Data); err != nil {
		t.Fatal(err)
	}
	if replay.StateHash() != hashes[0] {
		t.Fatalf("exact initial Core Save StateHash differs %x/%x", replay.StateHash(), hashes[0])
	}
	at := 0
	for step := 1; step < len(hashes); step++ {
		now := replay.Tick()
		if now == k {
			if err := replayHost.StageExternalInbound(record, true); err != nil {
				t.Fatal(err)
			}
		}
		for at < len(savedJournal) && savedJournal[at].Tick == now {
			if err := replay.Replay([]headless.JournalEntry{savedJournal[at]}); err != nil {
				t.Fatal(err)
			}
			at++
		}
		if err := replay.Step(1); err != nil {
			t.Fatal(err)
		}
		if got := replay.StateHash(); got != hashes[step] {
			t.Fatalf("original replay mismatch step%d tick%d got=%x want=%x", step, replay.Tick(), got, hashes[step])
		}
	}
	if at != len(savedJournal) || !reflect.DeepEqual(savedJournal, replay.Journal()) ||
		len(replayHost.DrainExternalRequests()) != 0 || !hasExternalMessage(replay) {
		t.Fatal("replayed original mixed journal required a Go Planner or changed action/bytes")
	}

	// Fresh Game+Silva VM from Save before K. No original PlayerCommand is
	// reissued because its effect is already inside the saved native Game.
	recoveredHost := w15OpenLarge(t, spec, code, true)
	loaded, err := headless.Resume(saved, []modapi.Module{recoveredHost.Module()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs, problems := loaded.TakeLoadedModState()
	if len(problems) != 0 || len(blobs) != 1 {
		t.Fatalf("Silva saved state missing: %d %+v", len(blobs), problems)
	}
	if err := recoveredHost.Load(blobs[0].Plugin, blobs[0].File, blobs[0].Data); err != nil {
		t.Fatal(err)
	}
	loaded.AttachModState(externalW15ModStateSource{recoveredHost})
	if err := recoveredHost.RestoreExternalCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if loaded.StateHash() != savedNativeHash || loaded.Tick() != k {
		t.Fatalf("fresh Game->VM Native state not restored, got=%x want=%x", loaded.StateHash(), savedNativeHash)
	}
	again, err := loaded.Checkpoint("w15-mixed-original-204035")
	if err != nil || !bytes.Equal(again.Core, saved.Core) || !reflect.DeepEqual(again.Modules, saved.Modules) {
		t.Fatalf("the restored session gives another checkpoint: %v", err)
	}
	if err := recoveredHost.StageExternalInbound(record, true); err != nil {
		t.Fatalf("fresh pending K external journal input refused: %v", err)
	}
	for i := range 4 {
		if err := loaded.Step(1); err != nil {
			t.Fatal(err)
		}
		if got := loaded.StateHash(); got != hashes[3+i] {
			t.Fatalf("fresh native Game + recorded journal divergence at K+%d got=%x want=%x", i+1, got, hashes[3+i])
		}
	}
	if len(recoveredHost.DrainExternalRequests()) != 0 || !hasExternalMessage(loaded) ||
		len(loaded.Journal()) != 0 {
		t.Fatal("recovered Guest triggered new external planner, dropped typed command or journal")
	}
	oldBlob, err := live.Save("guestmod", "scripts/guestmod.external.wasm")
	if err != nil {
		t.Fatal(err)
	}
	restoredBlob, err := recoveredHost.Save("guestmod", "scripts/guestmod.external.wasm")
	if err != nil || !bytes.Equal(oldBlob, restoredBlob) {
		t.Fatal("same journal and input bytes gave different native Silva ModState")
	}
	t.Logf("W15_MIXED_LARGE_PLAYER_REPLAY playerTick=%d outboundBytes=%d arrivalTick=%d replayTicks=%d freshModStateBytes=%d livePlannerCalls=0 replayPlannerCalls=0",
		k-2, len(outbound[0].OutboundBytes), k, len(hashes)-1, len(blobs[0].Data))
}
