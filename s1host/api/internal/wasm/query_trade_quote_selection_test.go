package wasm

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"

	"rimworld-go/pkg/behavior"
)

func encodeTQ01Test(reqs []behavior.TradeQuoteRequest) []byte {
	buf := make([]byte, 13)
	copy(buf[8:12], "TQ01")
	buf[12] = byte(len(reqs))
	for _, r := range reqs {
		row := make([]byte, 17+len(r.Offer))
		binary.LittleEndian.PutUint64(row[:8], r.Buyer)
		binary.LittleEndian.PutUint64(row[8:16], r.Trader)
		if r.Gift {
			row[16] = 1
		}
		copy(row[17:], r.Offer)
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(row)))
		buf = append(buf, row...)
	}
	return buf
}

func TestNativeTradeQuoteSelectionStrictWire(t *testing.T) {
	reqs := []behavior.TradeQuoteRequest{{Buyer: 1, Trader: 2, Offer: "8:1"}, {Buyer: 1, Trader: 0, Gift: true, Offer: "8:-3"}}
	good := encodeTQ01Test(reqs)
	got, err := parseNativeQuoteSelection(good)
	if err != nil || !reflect.DeepEqual(got, reqs) {
		t.Fatalf("round trip %+v %v", got, err)
	}
	tests := [][]byte{nil, good[:12], good[:len(good)-1], append(bytes.Clone(good), 0), encodeTQ01Test([]behavior.TradeQuoteRequest{reqs[0], reqs[0]}), encodeTQ01Test([]behavior.TradeQuoteRequest{{Buyer: 0, Offer: "8:1"}}), encodeTQ01Test([]behavior.TradeQuoteRequest{{Buyer: 1, Offer: "x" + string(make([]byte, 2048))}})}
	for _, idx := range []int{0, 8, 12, 31} {
		b := bytes.Clone(good)
		b[idx] = 255
		tests = append(tests, b)
	}
	for i, b := range tests {
		if _, err := parseNativeQuoteSelection(b); err == nil {
			t.Fatalf("invalid %d accepted", i)
		}
	}
}
