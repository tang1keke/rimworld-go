// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva
package wasm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"

	"strconv"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"rimworld-go/api/internal/wasm/wasmtest"
	"rimworld-go/pkg/behavior"
)

// One chosen Guest import, NOT a direct QueryV3 Go-only test. It owns one
// 1MiB response buffer in the original Wasm linear memory (20 pages).
// Neither the module import list nor Host protocol surface changes.
func c4QueryGuest() []byte {
	var b wasmtest.Builder
	i := wasmtest.I32
	b.Memory(20, 20)
	b.Import("rimworld", "query_batch", []byte{i, i}, []byte{i})
	b.Data(c0V3RequestPtr, make([]byte, 24))
	b.Export("memory", wasmtest.KindMemory, 0)
	b.Export("rgo_init", wasmtest.KindFunc, b.Func([]byte{i}, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	var run []byte
	run = append(run, c0Const(c0V3RequestPtr)...)
	run = append(run, c0Const(maxQueryBytes)...)
	run = append(run, wasmtest.OpCall, 0, wasmtest.OpDrop, wasmtest.OpI32Const, 0, wasmtest.OpEnd)
	b.Export("rgo_run", wasmtest.KindFunc, b.Func([]byte{i, i, i, i, i, i}, []byte{i}, nil, run...))
	b.Export("rgo_export", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	b.Export("rgo_import", wasmtest.KindFunc, b.Func(nil, []byte{i}, nil, wasmtest.OpI32Const, 0, wasmtest.OpEnd))
	return b.Bytes()
}
func c4QueryHost(t *testing.T) *Host {
	t.Helper()
	h, err := Open(context.Background(), Spec{Namespace: "s1", ProviderID: "c4.real.query", StateVersion: 1, MemoryPages: 20, FuelPerCall: 1 << 29}, c4QueryGuest())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

type c4ActualQuery struct {
	Payload            []byte
	Count, Total, Next uint32
	Tick               uint64
	RawFlags           uint32
}

func c4ImportQuery(t *testing.T, h *Host, v behavior.ReadView, facet, cursor, limit uint32, cborMode bool, channel ...byte) (c4ActualQuery, error) {
	t.Helper()
	req := make([]byte, 24+len(channel))
	put32(req[20:24], uint32(len(channel)))
	copy(req[24:], channel)
	put32(req[4:8], QueryVersionFacets)
	put32(req[8:12], facet)
	put32(req[12:16], cursor)
	if cborMode {
		limit |= QueryV3RequestCBORFlag
	}
	put32(req[16:20], limit)
	if !h.mods[0].mem.Write(c0V3RequestPtr, req) {
		t.Fatal("actual Guest RGOQ3 request not written")
	}

	proposal, err := h.OnDue(behavior.DueContext{Tick: v.Tick(), MapID: 0, View: v, Cadence: "c4-canonical-query", Reason: behavior.DueInterval})

	if err != nil {
		return c4ActualQuery{}, err
	}
	if len(proposal.Commands) != 0 || h.Stats()[0].Off {
		t.Fatalf("query submitted real Native commands unexpectedly: %+v %+v", proposal, h.Stats())
	}
	header, ok := h.mods[0].mem.Read(c0V3RequestPtr, queryV3Header)
	if !ok || string(header[:4]) != "RGOQ" || get32(header[4:8]) != QueryVersionFacets || get32(header[8:12]) != facet || get32(header[12:16]) != 0 ||
		get64(header[16:24]) != v.Tick() || get32(header[40:44])&QueryV3ResponseRawFlag != 0 {
		t.Fatalf("real Guest facet%d raw/malformed Native source header: %x", facet, header)
	}
	flags := get32(header[40:44])
	if (flags == QueryV3ResponseCBORFlag) != cborMode {
		t.Fatalf("unexpected format flags=%d facet=%d selectedCBOR=%t", flags, facet, cborMode)
	}
	payloadLen := get32(header[36:40])
	if payloadLen == 0 || payloadLen > maxQueryBytes-queryV3Header {
		t.Fatalf("invalid source response payload length %d", payloadLen)
	}
	raw, ok := h.mods[0].mem.Read(c0V3RequestPtr+queryV3Header, payloadLen)
	if !ok {
		t.Fatal("real Guest CBOR output escaped Native memory")
	}
	return c4ActualQuery{Payload: bytes.Clone(raw), Count: get32(header[32:36]), Total: get32(header[24:28]), Next: get32(header[28:32]), Tick: v.Tick(), RawFlags: flags}, nil
}

var c4CBORDecodeMode = func() cbor.DecMode {
	dm, err := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, DefaultMapType: reflect.TypeFor[map[string]any]()}).DecMode()
	if err != nil {
		panic(err)
	}
	return dm
}()

// Complete recursive key/value comparison. Every field present in JSON
// must also be present in the CBOR map (no silent missing/zero defaults),
// and every CBOR field must occur in old JSON; numeric integers preserve
// full uint64 precision, unlike ordinary float64 JSON interfaces. The only
// policy-normalized difference is NilContainerAsEmpty; CBOR binary bstr
// compares against old JSON's explicitly base64-encoded []byte string.
func c4SameSemanticJSONCBOR(j, c any, path string) error {
	switch a := j.(type) {
	case nil:
		if c == nil {
			return nil
		}
		switch b := c.(type) {
		case []any:
			if len(b) == 0 {
				return nil
			}
		case map[string]any:
			if len(b) == 0 {
				return nil
			}
		case []byte:
			if len(b) == 0 {
				return nil
			}
		}
		return fmt.Errorf("%s old explicit null became nonempty/missing CBOR %T", path, c)
	case map[string]any:
		b, ok := c.(map[string]any)
		if !ok || len(a) != len(b) {
			return fmt.Errorf("%s key count old=%d CBOR=%d types=%T", path, len(a), len(b), c)
		}
		for k, v := range a {
			vv, ok := b[k]
			if !ok {
				return fmt.Errorf("%s missing CBOR key %q", path, k)
			}
			if err := c4SameSemanticJSONCBOR(v, vv, path+"."+k); err != nil {
				return err
			}
		}
		return nil
	case []any:
		b, ok := c.([]any)
		if !ok || len(a) != len(b) {
			return fmt.Errorf("%s list length old=%d CBOR=%T", path, len(a), c)
		}
		for i, v := range a {
			if err := c4SameSemanticJSONCBOR(v, b[i], fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
		return nil
	case json.Number:
		// Integer fields must retain their EXACT 64-bit or signed value.
		if bi, err := strconv.ParseInt(string(a), 10, 64); err == nil {
			switch b := c.(type) {
			case int64:
				if bi == b {
					return nil
				}
			case uint64:
				if bi >= 0 && uint64(bi) == b {
					return nil
				}
			case int:
				if bi == int64(b) {
					return nil
				}
			case uint:
				if bi >= 0 && uint64(bi) == uint64(b) {
					return nil
				}
			}
		}
		if bu, err := strconv.ParseUint(string(a), 10, 64); err == nil {
			switch b := c.(type) {
			case uint64:
				if bu == b {
					return nil
				}
			case int64:
				if b >= 0 && bu == uint64(b) {
					return nil
				}
			}
		}
		f, err := strconv.ParseFloat(string(a), 64)
		if err != nil {
			return fmt.Errorf("%s malformed JSON number %v", path, err)
		}
		if b, ok := c.(float64); ok && f == b {
			return nil
		}
		return fmt.Errorf("%s numeric mismatch old=%s cbor=%v(%T)", path, a, c, c)
	case string:
		if b, ok := c.(string); ok && a == b {
			return nil
		}
		if b, ok := c.([]byte); ok && a == base64.StdEncoding.EncodeToString(b) {
			return nil
		}
	case bool:
		if b, ok := c.(bool); ok && a == b {
			return nil
		}
	default:
		if reflect.DeepEqual(j, c) {
			return nil
		}
	}
	return fmt.Errorf("%s changed old=%v(%T) CBOR=%v(%T)", path, j, j, c, c)
}

// Actual input producers queried through the real Guest import. Each name
// corresponds to an original public QueryFacet, not any fabricated S1 Feed.
// Private trader/quote/haul channels and QueryFacetShared are negative-only:
// they require original authenticated circumstances or typed input and may
// not be silently interpreted as empty/known world information.
var c4PublicPlannerFacets = []struct {
	name  string
	facet uint32
}{
	{"summary", QueryFacetSummary}, {"pawns", QueryFacetPawns},
	{"pawn_adapter", QueryFacetPawnAdapter}, {"visible_plants", QueryFacetVisiblePlants},
	{"items", QueryFacetItems}, {"buildings", QueryFacetBuildings},
	{"construction", QueryFacetConstruction}, {"production", QueryFacetProduction},
	{"ecology", QueryFacetEcology}, {"areas", QueryFacetAreas},
	{"tactical", QueryFacetTactical}, {"visits_world", QueryFacetVisitsWorld},
	{"environment", QueryFacetEnvironment}, {"quests", QueryFacetQuests},
	{"masks", QueryFacetMasks}, {"map_work", QueryFacetMapWork},
	{"pawn_survival", QueryFacetPawnSurvival}, {"research", QueryFacetResearch},
	{"forage", QueryFacetFoodForage}, {"food_stock", QueryFacetFoodStock},
	{"building_sites", QueryFacetBuildingSites}, {"safety_fire", QueryFacetSafetyFire},
	{"food_eaters", QueryFacetFoodEaters}, {"medical", QueryFacetMedicalFacts},
	{"gear", QueryFacetGearFacts}, {"stock_facts", QueryFacetStockFacts},
	{"livestock", QueryFacetLivestock}, {"stock_source", QueryFacetStockSource},
	{"trade_state", QueryFacetTradeState},
	{"food_opportunity", QueryFacetFoodOpportunity},
}
