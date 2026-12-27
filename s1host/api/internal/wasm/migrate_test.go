// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/api/internal/scripting"
	"rimworld-go/api/internal/wasm/wasmtest"
)

const (
	migPath  = "scripts/mig.wasm"
	markerAt = outAt + 16 // migrate writes 777 here; only a live migrate would leave it
)

var (
	i32x2  = []byte{wasmtest.I32, wasmtest.I32}
	i32r   = []byte{wasmtest.I32}
	i32Eq  = []byte{wasmtest.OpI32Eq}
	i32And = []byte{0x71}
	i32Mul = []byte{wasmtest.OpI32Mul}
	ifI32  = []byte{wasmtest.OpIf, wasmtest.I32}
	elseOp = []byte{wasmtest.OpElse}
	endOp  = []byte{wasmtest.OpEnd}
)

func localGet(i byte) []byte { return []byte{wasmtest.OpLocalGet, i} }

// okMigrate is a v1 -> v2 migrate: a 4-byte v1 state (the counter) becomes
// the 8-byte v2 state (counter + 100*from, tag 2). It also writes 777 at
// markerAt, which the live instance must never show. Any other length
// returns -1.
var okMigrate = cat(
	localGet(1), i32c(4), i32Eq, ifI32,
	i32c(bufAt+4), i32c(2), i32St,
	i32c(bufAt), i32c(bufAt), i32Ld, localGet(0), i32c(100), i32Mul, i32Add, i32St,
	i32c(markerAt), i32c(777), i32St,
	i32c(8),
	elseOp, i32c(-1), endOp)

// migGuest keeps a counter at outAt: on_hour adds 1 and spawns core.wood
// by it. Its state, version v, is 8 bytes: the counter, then the tag 2.
// mig is the body of migrate(from, len) -> i32; nil exports none.
func migGuest(v int64, mig []byte) []byte {
	g := newGuest()
	wood := g.str("core.wood")
	g.hook("on_hour",
		i32c(outAt), i32c(outAt), i32Ld, i32c(1), i32Add, i32St,
		call("spawn", false, wood, i32c(outAt), i32Ld))
	g.export("state_version", nil, i32r, i32c(v))
	g.export("save", nil, i32r,
		i32c(bufAt), i32c(outAt), i32Ld, i32St,
		i32c(bufAt+4), i32c(2), i32St,
		i32c(8))
	g.export("load", i32r, i32r,
		localGet(0), i32c(8), i32Eq, i32c(bufAt+4), i32Ld, i32c(2), i32Eq, i32And, ifI32,
		i32c(outAt), i32c(bufAt), i32Ld, i32St, i32c(0),
		elseOp, i32c(1), endOp)
	if mig != nil {
		g.export("migrate", i32x2, i32r, mig)
	}
	return g.bytes()
}

// stateBlob is a save blob of the given state version holding the words.
func stateBlob(version uint32, words ...uint32) []byte {
	le := binary.LittleEndian
	b := le.AppendUint32(append([]byte(nil), blobMagic...), ABIVersion)
	b = le.AppendUint32(b, version)
	b = le.AppendUint32(b, uint32(4*len(words)))
	for _, w := range words {
		b = le.AppendUint32(b, w)
	}
	return b
}

func liveMem(h *Host) []byte {
	m := h.mods[0]
	b, _ := m.mem.Read(0, m.mem.Size())
	return bytes.Clone(b)
}

// C1: migrate is optional, needs the three state exports, has one
// signature and is bound as module.migrate (again after Reset).
func TestMigrateExportChecks(t *testing.T) { eachEngine(t, migrateExportChecks) }

func migrateExportChecks(t *testing.T, o Options) {
	h := newHost(t, o,
		plug("with", migPath, migGuest(2, okMigrate)),
		plug("without", migPath, migGuest(2, nil)))
	if ps := h.Problems(); len(ps) != 0 || len(h.mods) != 2 {
		t.Fatalf("Problems = %+v", ps)
	}
	if h.mods[0].migrate == nil || h.mods[1].migrate != nil {
		t.Errorf("migrate bound: with %v, without %v", h.mods[0].migrate != nil, h.mods[1].migrate != nil)
	}
	h.Reset()
	if h.mods[0].migrate == nil || h.mods[1].migrate != nil {
		t.Error("Reset dropped the migrate binding")
	}

	const needs, sig = "migrate needs state_version, save and load", "migrate has the wrong signature"
	alone := newGuest().export("migrate", i32x2, i32r, i32c(0)).bytes()
	partial := newGuest().export("state_version", nil, i32r, i32c(1)).export("migrate", i32x2, i32r, i32c(0)).bytes()
	oneParam := newGuest()
	oneParam.export("state_version", nil, i32r, i32c(1))
	oneParam.export("save", nil, i32r, i32c(0))
	oneParam.export("load", i32r, i32r, i32c(0))
	oneParam.export("migrate", i32r, i32r, i32c(0))
	noResult := newGuest()
	noResult.export("state_version", nil, i32r, i32c(1))
	noResult.export("save", nil, i32r, i32c(0))
	noResult.export("load", i32r, i32r, i32c(0))
	noResult.export("migrate", i32x2, nil, []byte{wasmtest.OpNop})
	for name, c := range map[string]struct {
		wasm []byte
		want string
	}{
		"alone":     {alone, needs},
		"partial":   {partial, needs},
		"one param": {oneParam.bytes(), sig},
		"no result": {noResult.bytes(), sig},
	} {
		h := newHost(t, o, plug("p", migPath, c.wasm))
		ps := h.Problems()
		if len(ps) != 1 || !strings.Contains(ps[0].Msg, c.want) || len(h.Stats()) != 0 {
			t.Errorf("%s: Problems = %+v, Stats = %+v, want %q", name, ps, h.Stats(), c.want)
		}
	}
}

// C2: a v1 blob saved by the Rust state fixture goes through migrate on a
// copy, then the live load; the run then equals one that loaded the
// migrated v2 data directly: same memory (so migrate never ran live), same
// Stats (only the live load counted) and the same hours after.
func TestStateMigrateOnLoad(t *testing.T) {
	eachEngine(t, func(t *testing.T, o Options) {
		old := newHost(t, o, fixture(t, "p", "state"))
		hours(old, 3)
		v1, err := old.Save("p", statePath)
		if err != nil {
			t.Fatal(err)
		}
		if want := stateBlob(1, 3); !bytes.Equal(v1, want) {
			t.Fatalf("v1 blob = %x, want %x", v1, want)
		}

		wasm := migGuest(2, okMigrate)
		h := newHost(t, o, plug("p", migPath, wasm))
		if err := h.Load("p", migPath, v1); err != nil {
			t.Fatal(err)
		}
		direct := newHost(t, o, plug("p", migPath, wasm))
		if err := direct.Load("p", migPath, stateBlob(2, 103, 2)); err != nil {
			t.Fatal(err)
		}

		if a, b := h.Stats()[0], direct.Stats()[0]; a != b || a.Calls != 1 || a.Off {
			t.Errorf("Stats after migrate+load %+v, direct load %+v", a, b)
		}
		if a, b := liveMem(h), liveMem(direct); !bytes.Equal(a, b) {
			t.Error("live memory differs from a direct load of the migrated data")
		}
		if got := binary.LittleEndian.Uint32(liveMem(h)[markerAt:]); got != 0 {
			t.Errorf("migrate ran on the live instance: marker = %d", got)
		}
		for i := 0; i < 3; i++ {
			a, b := fire(h, event(scripting.OnHour)), fire(direct, event(scripting.OnHour))
			if !reflect.DeepEqual(a, b) || len(a.Commands) != 1 || a.Commands[0].Count != 104+i {
				t.Errorf("hour %d: migrated %v, direct %v", i, counts(a), counts(b))
			}
		}
		saved, err := h.Save("p", migPath)
		if err != nil || !bytes.Equal(saved, stateBlob(2, 106, 2)) {
			t.Errorf("Save after the migrated run = %x, %v", saved, err)
		}
	})
}

// C5: Stat.Version is state_version() (as uint32) for a state module, and
// 0 for one without state.
func TestStatsReportStateVersion(t *testing.T) { eachEngine(t, statsReportStateVersion) }

func statsReportStateVersion(t *testing.T, o Options) {
	h := newHost(t, o,
		fixture(t, "rust", "state"),
		plug("v2", migPath, migGuest(2, okMigrate)),
		plug("top", migPath, migGuest(-1, nil)),
		fixture(t, "hooks", "hooks"))
	want := map[string]uint32{"rust": 1, "v2": 2, "top": 0xFFFFFFFF, "hooks": 0}
	st := h.Stats()
	if len(st) != len(want) {
		t.Fatalf("Stats = %+v", st)
	}
	for _, s := range st {
		if s.Version != want[s.Plugin] || s.State != (want[s.Plugin] != 0) {
			t.Errorf("%s: Version %d State %v, want %d", s.Plugin, s.Version, s.State, want[s.Plugin])
		}
	}
}
