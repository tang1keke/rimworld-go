// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasm

import (
	"bytes"
	"testing"

	"rimworld-go/api/internal/scripting"
)

// A failed Wasm file stays off across a fresh host and cannot re-enter the
// game on each DB-backed colony reopen. No guest code runs during SaveOff.
func TestPersistDisabledFileWithoutReexecution(t *testing.T) {
	eachEngine(t, func(t *testing.T, o Options) {
		makeTrap := func() []byte {
			g := newGuest()
			g.hook("on_hour", []byte{0x00}) // unreachable trap
			return g.bytes()
		}
		p := plug("p", "scripts/trap.wasm", makeTrap())
		first := newHost(t, o, p)
		res := fire(first, event(scripting.OnHour))
		if len(res.Disabled) != 1 || !first.Stats()[0].Off {
			t.Fatalf("initial trap = %+v stats=%+v", res, first.Stats())
		}
		before := first.Stats()[0]
		blob, err := first.SaveOff("p", "scripts/trap.wasm")
		if err != nil || !IsOffBlob(blob) || len(blob) != blobHeader {
			t.Fatalf("persist disabled envelope %x: %v", blob, err)
		}
		if after := first.Stats()[0]; after != before {
			t.Fatalf("SaveOff executed or changed the trapped VM: %+v -> %+v", before, after)
		}
		fresh := newHost(t, o, p)
		if err := fresh.LoadOff("p", "scripts/trap.wasm", blob); err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			if next := fire(fresh, event(scripting.OnHour)); len(next.Commands) != 0 || len(next.Disabled) != 0 {
				t.Fatalf("restored off guest executed at %d: %+v", i, next)
			}
		}
		if st := fresh.Stats()[0]; !st.Off || st.Calls != 0 || st.Fuel != 0 {
			t.Fatalf("restored off guest statistics %+v", st)
		}
		changed := bytes.Clone(blob)
		changed[8] ^= 1
		another := newHost(t, o, p)
		if err := another.LoadOff("p", "scripts/trap.wasm", changed); err == nil || another.Stats()[0].Off {
			t.Fatal("wrong-version disabled marker accepted")
		}
	})
}
