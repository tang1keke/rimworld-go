// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Active Silva typed RGOC v2 decoder + native command authorization tests.

package wasm

import (
	"encoding/binary"
	"reflect"
	"strings"
	"testing"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

func TestTypedCommandV2EveryNativeKindPreservesEveryPublicField(t *testing.T) {
	for kind := command.MovePawn; kind <= behavior.RemovePawnConditions; kind++ {
		c := behavior.Command{
			Kind: kind, Request: 0x0102030405060708, Pawn: 1<<50 + 7, Target: 1<<54 + 2,
			Zone: 1<<55 + 3, Worker: 1<<56 + 4, Map: 7, MapSet: true,
			X: -7654321987, Y: 7654321987, X2: -100000003, Y2: 100000004,
			Count: -88776655, Index: -12345, Radius: 1011, UnpauseAt: -22,
			Work: command.WorkType(13), Order: command.Order(17),
			Build: 78, Facing: 2, Layer: 3, Stuff: 4, Recipe: 18, Mode: 19,
			Store: 5, SkillMin: 6, SkillMax: 20, Enabled: true, Queue: true,
			Name: "line1\nwith\x00nul", Module: "module.example",
			ModKind: 0xabcd, Payload: "\x00\x01\xff\x00binary"}
		b, err := encodeCommandBatchV2([]behavior.Command{c})
		if err != nil {
			t.Fatalf("kind %d encode: %v", kind, err)
		}
		got, err := decodeCommandBatchV2(b, maxBatchCommands, 7, true, func(x uint32) bool { return x == 7 }, false, nil)
		if err != nil {
			t.Fatalf("kind %d decode: %v", kind, err)
		}
		if len(got) != 1 || !reflect.DeepEqual(got[0], c) {
			t.Fatalf("kind %d unequal:\nwant %#v\ngot %#v", kind, c, got)
		}
	}
	// The public modapi.Command is the very same authoritative type, not
	// an alternate guest whitelist of five hard-coded command kinds.
	var same modapi.Command = behavior.Command{Kind: command.DesignateBuild}
	_ = same
	t.Logf("v2 complete struct roundtrip for %d contiguous native public kinds; all public command fields preserved, Provider is host-owned", int(behavior.RemovePawnConditions-command.MovePawn)+1)
}

func TestTypedCommandV2StrictBatchAtomicBoundsAndV1Isolation(t *testing.T) {
	src := []behavior.Command{
		{Kind: command.DesignateBuild, Request: 11, Build: 3, Stuff: 2, Facing: 1, MapSet: true, Map: 0},
		{Kind: command.SetBill, Request: 12, Mode: 2, Count: 11, Index: 3, MapSet: true, Map: 0},
	}
	makeBatch := func(cs []behavior.Command) []byte {
		b, e := encodeCommandBatchV2(cs)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	decode := func(b []byte, remaining int) ([]behavior.Command, error) {
		return decodeCommandBatchV2(b, remaining, 0, true, func(x uint32) bool { return x == 0 }, false, nil)
	}
	b := makeBatch(src)
	got, err := decode(b, 2)
	if err != nil || !reflect.DeepEqual(got, src) {
		t.Fatalf("normal v2: %+v %v", got, err)
	}
	for _, tc := range []struct {
		label  string
		mutate func([]byte)
	}{
		{"bad-version", func(b []byte) { binary.LittleEndian.PutUint32(b[8:12], 4) }},
		{"unknown-kind", func(b []byte) { binary.LittleEndian.PutUint32(b[32+160+40:32+160+44], 255) }},
		{"none-kind", func(b []byte) { binary.LittleEndian.PutUint32(b[32+40:32+44], 0) }},
		{"bad-data-offset", func(b []byte) { binary.LittleEndian.PutUint32(b[20:24], 1) }},
		{"short-total", func(b []byte) { binary.LittleEndian.PutUint32(b[24:28], uint32(len(b)-1)) }},
		{"wrong-stride", func(b []byte) { binary.LittleEndian.PutUint32(b[16:20], 64) }},
		{"unknown-flags", func(b []byte) { b[32+123] = 0xff }},
		{"nonzero-reserved", func(b []byte) { b[32+152] = 1 }},
		{"duplicate-request", func(b []byte) { binary.LittleEndian.PutUint64(b[32+160:32+168], 11) }},
		{"trailing-garbage", func(b []byte) { binary.LittleEndian.PutUint32(b[24:28], uint32(len(b)+1)) }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m := append([]byte(nil), b...)
			tc.mutate(m)
			out, err := decode(m, 2)
			if err == nil || len(out) != 0 {
				t.Fatalf("malformed batch silently accepted: %+v", out)
			}
		})
	}
	if cmds, err := decode(b, 1); err == nil || len(cmds) != 0 {
		t.Fatal("more than remaining allowed")
	}
	for _, invalid := range []uint32{0, 255, 256} {
		m := append([]byte(nil), b...)
		binary.LittleEndian.PutUint32(m[32+40:32+44], invalid)
		if _, err := decode(m, 2); err == nil {
			t.Fatalf("kind %d accepted", invalid)
		}
	}
	if _, err := decodeCommandBatchV2(b, 2, 3, true, func(x uint32) bool { return x == 0 }, false, nil); err == nil {
		t.Fatal("scoped map violation accepted")
	}
	empty, err := encodeCommandBatchV2(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := decode(empty, 0); err != nil || len(c) != 0 {
		t.Fatalf("empty batch %v %+v", err, c)
	}
	large := make([]behavior.Command, maxBatchCommands+1)
	if _, err := encodeCommandBatchV2(large); err == nil {
		t.Fatal("command count over cap accepted")
	}
	oversize := src[0]
	oversize.Name = strings.Repeat("a", maxCommandV2Bytes)
	if _, err := encodeCommandBatchV2([]behavior.Command{oversize}); err == nil {
		t.Fatal("payload over cap accepted")
	}
	m := makeBatch([]behavior.Command{{Kind: command.SetWorkPriority, Request: 8, MapSet: true, Map: 0}})
	if cmds, err := decodeCommandBatchV2(m, 10, 0, true, func(uint32) bool { return true }, true, nil); err != nil || len(cmds) != 1 || cmds[0].Request != 0 {
		t.Fatalf("legacy work-request mapping: %+v %v", cmds, err)
	}
	m = makeBatch([]behavior.Command{{Kind: command.DesignateBuild, Request: 8, MapSet: true, Map: 0}})
	if _, err := decodeCommandBatchV2(m, 10, 0, true, func(uint32) bool { return true }, true, nil); err == nil {
		t.Fatal("legacy work-only identity accepted build")
	}
}

func TestTypedCommandV2CapabilityGateIsAuthoritative(t *testing.T) {
	// The host carries the typed native command. The single Registry
	// capability gate, not host-defined policy, authorizes behavior.
	caps := map[behavior.Capability]bool{behavior.PlaceFrames: true, behavior.ReadWorld: true, behavior.ProposeCommands: true}
	if !behavior.Permits(caps, behavior.Command{Kind: command.DesignateBuild}) {
		t.Fatal("PlaceFrames wrongly rejected")
	}
	if behavior.Permits(caps, behavior.Command{Kind: command.MovePawn}) {
		t.Fatal("ControlTactics bypassed")
	}
	if behavior.Permits(caps, behavior.Command{Kind: behavior.ModCommand}) {
		t.Fatal("provider may not submit a new ModCommand")
	}
	if behavior.Permits(caps, behavior.Command{Kind: command.None}) {
		t.Fatal("None command has capability")
	}
}

func TestTypedCommandV2NativeCapabilityCoverageMap(t *testing.T) {
	caps := []behavior.Capability{
		behavior.PlaceFrames, behavior.SwapMaterials, behavior.DesignateMines,
		behavior.DesignateDeconstructs, behavior.ConfigureBills, behavior.ConfigureHaul,
		behavior.ControlTactics, behavior.ManageCrops, behavior.ManageInfrastructure,
		behavior.PostMessages, behavior.SpawnItemsCap, behavior.ControlMedical,
		behavior.ManageWorkPriorities, behavior.ManagePots, behavior.ManageAnimals,
		behavior.ManageApparel, behavior.ManagePrisoners, behavior.ManageMedical,
		behavior.ManageAreas, behavior.ManageSchedules, behavior.ManageMining,
		behavior.ManageBuilding, behavior.ManageResearch, behavior.ManageExpeditions,
		behavior.ManageTrade, behavior.ControlJobs, behavior.ManageIncidents,
		behavior.ManageFood, behavior.RenamePawns, behavior.ControlPawnFate, behavior.EditPawnBio,
	}
	supported, denied := 0, 0
	for k := command.MovePawn; k <= behavior.RemovePawnConditions; k++ {
		grants := make([]string, 0, 2)
		for _, cap := range caps {
			if behavior.Permits(map[behavior.Capability]bool{cap: true},
				behavior.Command{Kind: k, Order: command.OrderMine}) {
				grants = append(grants, string(cap))
			}
		}
		if len(grants) == 0 {
			denied++
			t.Logf("NATIVE_CAPABILITY_MAP kind=%d wire=RGOC_v2_160B native_proposal=DENIED_BY_CORE", k)
		} else {
			supported++
			t.Logf("NATIVE_CAPABILITY_MAP kind=%d wire=RGOC_v2_160B grants=%s", k, strings.Join(grants, ","))
		}
	}
	if supported+denied != int(behavior.RemovePawnConditions-command.MovePawn)+1 || supported < 100 {
		t.Fatalf("incomplete native Kind coverage: supported=%d core-denied=%d", supported, denied)
	}
	t.Logf("NATIVE_KIND_COVERAGE total=%d signed_fields_lossless=true native_gated=%d native_inbound_or_reserved=%d", supported+denied, supported, denied)
}

func TestTypedCommandV2GatheringCapabilityIsNarrow(t *testing.T) {
	caps := map[behavior.Capability]bool{behavior.ManageGatherings: true}
	for _, tc := range []struct {
		name    string
		cmd     behavior.Command
		allowed bool
	}{
		{"party", behavior.Command{Kind: behavior.FireIncident, Name: "party"}, true},
		{"raid", behavior.Command{Kind: behavior.FireIncident, Name: "raid"}, false},
		{"guarded party", behavior.Command{Kind: behavior.FireIncident, Name: "party", Mode: 1}, false},
		{"payload party", behavior.Command{Kind: behavior.FireIncident, Name: "party", Payload: "{}"}, false},
		{"unrelated command", behavior.Command{Kind: command.DesignateBuild}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.cmd
			c.MapSet = true
			c.Request = 1
			b, e := encodeCommandBatchV2([]behavior.Command{c})
			if e != nil {
				t.Fatal(e)
			}
			got, e := decodeCommandBatchV2(b, 1, 0, true, func(x uint32) bool { return x == 0 }, false, nil)
			if e != nil || len(got) != 1 || !reflect.DeepEqual(got[0], c) {
				t.Fatalf("typed command mismatch: %+v %v", got, e)
			}
			if behavior.Permits(caps, got[0]) != tc.allowed {
				t.Fatalf("narrow gathering authorization: %+v", got[0])
			}
		})
	}
}
