package wasm

import (
	"bytes"
	"math"
	"testing"
)

func TestWave6NativeTypedHaulAndRouteRequestsFailClosed(t *testing.T) {
	goodHaul := make([]byte, 8)
	put64(goodHaul, 19)
	if got, err := parseNativePawnHaulRequest(goodHaul); err != nil || got != 19 {
		t.Fatalf("typed pawn lost: %d %v", got, err)
	}
	for _, raw := range [][]byte{nil, make([]byte, 7), make([]byte, 9), make([]byte, 8)} {
		if _, err := parseNativePawnHaulRequest(raw); err == nil {
			t.Fatalf("invalid haul identity accepted: %x", raw)
		}
	}
	goodRoute := make([]byte, 16)
	put64(goodRoute[:8], 19)
	put64(goodRoute[8:], 275)
	if pawn, tile, err := parseNativeRouteRequest(goodRoute); err != nil || pawn != 19 || tile != 275 {
		t.Fatalf("typed route bytes changed: %d %d %v", pawn, tile, err)
	}
	invalidTile := bytes.Clone(goodRoute)
	put64(invalidTile[8:], math.MaxUint64)
	for _, raw := range [][]byte{nil, make([]byte, 15), make([]byte, 17), make([]byte, 16), invalidTile} {
		if _, _, err := parseNativeRouteRequest(raw); err == nil {
			t.Fatalf("invalid route identity accepted: %x", raw)
		}
	}
}
