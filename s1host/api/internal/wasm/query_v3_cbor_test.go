// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva
package wasm

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
)

func TestC4CBORModeSchemaTagsNilEmptyNumericsBytesAndUnsupportedRaw(t *testing.T) {
	type inner struct {
		Bool     bool    `json:"bool"`
		Positive uint64  `json:"positive"`
		Negative int64   `json:"negative"`
		Floating float64 `json:"floating"`
	}
	type sample struct {
		Inner    inner          `json:"inner"`
		RawBytes []byte         `json:"raw_bytes"`
		Text     string         `json:"text"`
		NilSlice []string       `json:"nil_slice"`
		NilMap   map[string]int `json:"nil_map"`
		Empty    []int          `json:"empty"`
		Omitted  string         `json:"absent,omitempty"`
		Zero     int            `json:"zero"`
	}
	source := sample{Inner: inner{true, 1 << 55, -17, -0.125}, RawBytes: []byte{0, 255, 0x81}, Text: "\x00string-with-NUL", Empty: []int{}, Zero: 0}
	a, err := queryV3MarshalCanonicalCBOR(source)
	if err != nil {
		t.Fatal(err)
	}
	b, err := queryV3MarshalCanonicalCBOR(source)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatal("nondeterministic CoreDet CBOR writer")
	}
	type decoded struct {
		Inner    inner          `cbor:"inner"`
		RawBytes []byte         `cbor:"raw_bytes"`
		Text     string         `cbor:"text"`
		NilSlice []string       `cbor:"nil_slice"`
		NilMap   map[string]int `cbor:"nil_map"`
		Empty    []int          `cbor:"empty"`
		Omitted  string         `cbor:"absent"`
		Zero     int            `cbor:"zero"`
	}
	var d decoded
	if err := cbor.Unmarshal(a, &d); err != nil || !reflect.DeepEqual(d.RawBytes, source.RawBytes) || d.Inner.Positive != source.Inner.Positive || d.Inner.Negative != source.Inner.Negative || d.Inner.Floating != source.Inner.Floating || d.Text != source.Text {
		t.Fatalf("CBOR lost native numeric/text/binary semantics d=%+v err=%v", d, err)
	}
	var m map[string]any
	if err := cbor.Unmarshal(a, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"inner", "raw_bytes", "text", "nil_slice", "nil_map", "empty", "zero"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing explicit field %q", k)
		}
	}
	if _, present := m["absent"]; present {
		t.Fatal("omitempty JSON tag was lost in canonical CBOR")
	}
	if reflect.TypeOf(m["raw_bytes"]).Kind() != reflect.Slice || reflect.TypeOf(m["text"]).Kind() != reflect.String {
		t.Fatal("binary []byte was replaced with text string")
	}
	if len(d.NilSlice) != 0 || len(d.NilMap) != 0 || len(d.Empty) != 0 {
		t.Fatal("NilContainerAsEmpty policy not satisfied")
	}
	var dup any
	reject, _ := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF}).DecMode()
	if err := reject.Unmarshal([]byte{0xa2, 0x61, 'a', 1, 0x61, 'a', 2}, &dup); err == nil {
		t.Fatal("duplicate-key CBOR was accepted")
	}
	if _, err := queryV3MarshalCanonicalCBOR(nil); err == nil {
		t.Fatal("missing original typed source invented CBOR")
	}
	t.Logf("C4_CANONICAL_CBOR_SCHEMA_PASS bytes=%d coreDet=true nilContainersEmpty=true omittedMissing=true zeroIncluded=true negativeAndFloatExact=true binaryNotText=true duplicateKeyRejected=true", len(a))
}

func TestC4SelectedRGOQ3RawSharedAndUnknownBitRejectWithoutGameMutation(t *testing.T) {
	g := game.NewColony(game.Config{Seed: 20261120, Width: 250, Height: 250})
	r, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	v := r.ReadView()
	before := g.StateHash()
	for _, tc := range []struct {
		name         string
		facet, limit uint32
	}{
		{"raw_shared_no_typed_schema", QueryFacetShared, QueryV3RequestCBORFlag | 1},
		{"extra_reserved_bit", QueryFacetSummary, QueryV3RequestCBORFlag | 1<<29 | 1},
		{"legacy_invalid_limit", QueryFacetSummary, 1<<29 | 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := c0V3Open(t, c0V3Guest("rimworld", tc.facet, 0, tc.limit, 0, c0V3Capacity))
			_, e := h.OnDue(behavior.DueContext{Tick: v.Tick(), MapID: 0, View: v})
			if e == nil || !h.Stats()[0].Off || g.StateHash() != before {
				t.Fatalf("reserved limit/raw CBOR passed policy: %v stats=%+v", e, h.Stats())
			}
			t.Logf("C4_FORMAT_NEGATIVE_PASS name=%s reason=%v", tc.name, e)
		})
	}
	if QueryV3ResponseRawFlag&QueryV3ResponseCBORFlag != 0 {
		t.Fatal("Raw and CBOR flags overlap")
	}
}

// The original application-owned opaque SharedReadSource is deliberately
// NOT a CBOR typed facet. It remains byte-exact legacy RAW=1 and cannot
// acquire a fake schema, binary wrapper or different source authorization.
type c4OpaqueSharedReader struct{ Calls int }

func (r *c4OpaqueSharedReader) ReadShared(v behavior.ReadView, mapID uint32, name string) ([]byte, error) {
	if v == nil || mapID != 0 || name != "original-opaque" {
		return nil, fmt.Errorf("foreign shared source")
	}
	r.Calls++
	return []byte{0xff, 0x00, 0x81, 0x73, 0xf6}, nil
}
func TestC4OriginalSharedRawFlag1ByteExactAndSelectedCBORDeniedWithoutRead(t *testing.T) {
	g := namedColony(t, game.Config{Seed: 20261120, Width: 250, Height: 250}, []string{"A", "B"}...)
	r, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	v := r.ReadView()
	src := &c4OpaqueSharedReader{}
	getHost := func(t *testing.T) *Host {
		t.Helper()
		h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "c4.shared.real", StateVersion: 1, MemoryPages: 20, FuelPerCall: 1 << 29, SharedSource: src}, c4QueryGuest())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = h.Close() })
		return h
	}
	run := func(t *testing.T, h *Host, cborSelected bool) ([]byte, error) {
		t.Helper()
		channel := []byte("original-opaque")
		req := make([]byte, 24+len(channel))
		put32(req[4:8], QueryVersionFacets)
		put32(req[8:12], QueryFacetShared)
		limit := uint32(1)
		if cborSelected {
			limit |= QueryV3RequestCBORFlag
		}
		put32(req[16:20], limit)
		put32(req[20:24], uint32(len(channel)))
		copy(req[24:], channel)
		if !h.mods[0].mem.Write(c0V3RequestPtr, req) {
			t.Fatal("shared raw channel could not be written into selected Guest")
		}
		_, err := h.OnDue(behavior.DueContext{Tick: v.Tick(), MapID: 0, View: v})
		if err != nil {
			return nil, err
		}
		hdr, ok := h.mods[0].mem.Read(c0V3RequestPtr, queryV3Header)
		if !ok || get32(hdr[40:44]) != QueryV3ResponseRawFlag || get32(hdr[8:12]) != QueryFacetShared || get64(hdr[16:24]) != v.Tick() {
			t.Fatalf("original raw header changed %x", hdr)
		}
		_, _, _, out := c0V3Response(t, h)
		return out, nil
	}
	baseline := g.StateHash()
	raw, err := run(t, getHost(t), false)
	if err != nil || !bytes.Equal(raw, []byte{0xff, 0x00, 0x81, 0x73, 0xf6}) || src.Calls != 1 {
		t.Fatalf("legacy raw source changed bytes or callback %x %v calls=%d", raw, err, src.Calls)
	}
	h := getHost(t)
	if _, err := run(t, h, true); err == nil || !h.Stats()[0].Off || src.Calls != 1 || g.StateHash() != baseline {
		t.Fatalf("selected CBOR wrapped arbitrary raw bytes/ran shared source err=%v calls=%d off=%v", err, src.Calls, h.Stats()[0].Off)
	}
	t.Logf("C4_ORIGINAL_SHARED_RAW_FLAG1_EXACT_PASS rawPayload=%x sourceCalls=%d CBORNoTypedSharedDeniedBeforeSource=true sourceHashUnchanged=true", raw, src.Calls)
}
