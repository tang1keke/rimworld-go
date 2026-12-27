// SPDX-License-Identifier: GPL-3.0-only

package wasm

import (
	"bytes"
	"reflect"

	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/diag"
	"rimworld-go/pkg/modapi"
)

// The current selected static manifest, independently exercised via the
// actual QueryV3 import. This measures the Core source/import portion,
// not the selected S1 Guest callback, SQL, Planner or full product tick.
var publicBufferPlan = [][2]uint32{
	{1, 1}, {2, 16}, {3, 64}, {4, 64}, {5, 1}, {6, 1}, {8, 1}, {9, 1}, {10, 1}, {11, 1}, {12, 64}, {14, 1},
	{15, 1}, {16, 64}, {17, 1}, {18, 64}, {19, 64}, {20, 1}, {21, 1}, {64, 64}, {65, 16}, {66, 16}, {67, 1},
	{71, 64}, {74, 64}, {77, 1}, {80, 16}, {81, 1}, {82, 64}, {83, 64}, {84, 64}, {89, 1},
}

func TestObservationFM01RequestAndOpaqueReply(t *testing.T) {
	q := modapi.ObservationQueryRequest{
		MapID: 7, Epoch: 1<<40 + 9, Cursor: 1<<45 + 31, Budget: 17,
		Reads: []modapi.FacetFamilies{
			{Facet: 68, Families: 3, Selector: []byte("TQ01")},
			{Facet: 100, Families: 1 << 36},
		},
	}
	buf := make([]byte, 4096)
	n, err := modapi.EncodeObservationQueryRequest(buf, q)
	if err != nil || n <= 68 || !modapi.IsObservationQueryRequest(buf) {
		t.Fatalf("request: n=%d err=%v", n, err)
	}
	got, err := modapi.DecodeObservationQueryRequest(buf)
	if err != nil || !reflect.DeepEqual(got, q) {
		t.Fatalf("decoded request: %+v err=%v", got, err)
	}
	clear(buf)
	if !reflect.DeepEqual(got, q) {
		t.Fatal("request scope aliased overwritten guest buffer")
	}
	legacy := make([]byte, 60)
	copy(legacy[24:], "FC02")
	put32(legacy[4:8], 3)
	put32(legacy[8:12], 78)
	put32(legacy[20:24], 36)
	if modapi.IsObservationQueryRequest(legacy) {
		t.Fatal("legacy FC02 was classified as FM01")
	}
	// Native map 0 is the real default map, not a missing-map sentinel.
	zero := q
	zero.MapID, zero.Epoch, zero.Cursor = 0, 0, 0
	if _, err := modapi.EncodeObservationQueryRequest(buf, zero); err != nil {
		t.Fatalf("map zero full request: %v", err)
	}
	if decoded, err := modapi.DecodeObservationQueryRequest(buf); err != nil || !reflect.DeepEqual(decoded, zero) {
		t.Fatalf("map zero request: %+v err=%v", decoded, err)
	}
	batch := modapi.ChangeBatch{
		Epoch: q.Epoch, MapID: q.MapID, From: 0, To: q.Cursor + 1, More: true,
		Rows:    []modapi.ChangeRow{{Facet: 68, ID: 33, Families: 1, Tombstone: true}},
		Unknown: []modapi.FamilyMask{2, 0},
	}
	payload, err := modapi.EncodeChangeBatch(batch)
	if err != nil {
		t.Fatal(err)
	}
	want := modapi.ObservationQueryProgress{MapID: batch.MapID, Epoch: batch.Epoch, From: batch.From, To: batch.To, More: batch.More}
	n, err = modapi.EncodeObservationQueryReply(buf, want, payload)
	if err != nil {
		t.Fatal(err)
	}
	progress, opaque, err := modapi.DecodeObservationQueryReply(buf[:n])
	if err != nil || progress != want || !bytes.Equal(opaque, payload) {
		t.Fatalf("reply: progress=%+v opaque=%v err=%v", progress, bytes.Equal(opaque, payload), err)
	}
	if _, err = modapi.EncodeObservationQueryReply(buf[:44], want, payload); err == nil {
		t.Fatal("short reply buffer accepted")
	}
	receipt := make([]byte, modapi.ObservationQueryReplyHeader)
	if err := modapi.EncodeObservationQueryProgress(receipt, want); err != nil {
		t.Fatal(err)
	}
	if p, err := modapi.DecodeObservationQueryProgress(receipt); err != nil || p != want {
		t.Fatalf("forward progress: %+v err=%v", p, err)
	}
	if _, _, err := modapi.DecodeObservationQueryReply(receipt); err == nil {
		t.Fatal("progress-only receipt accepted as A batch")
	}
	q.Reads = append(q.Reads, q.Reads[0])
	if _, err = modapi.EncodeObservationQueryRequest(buf, q); err == nil {
		t.Fatal("ambiguous same-facet scope accepted")
	}
}

// Embed the generic interface without backing methods: any additional native
// sample/census beyond ChangesSince would panic, making this a transport-only
// regression for the shared A/B boundary.
type observationQueryTestView struct {
	behavior.ReadView
	request modapi.ObservationQueryRequest
	batch   modapi.ChangeBatch
	calls   int
}

func (v *observationQueryTestView) ChangesSince(mapID uint32, epoch, cursor uint64, reads []modapi.FacetFamilies, budget uint32) modapi.ChangeBatch {
	v.calls++
	v.request = modapi.ObservationQueryRequest{MapID: mapID, Epoch: epoch, Cursor: cursor, Reads: reads, Budget: budget}
	return v.batch
}

func TestObservationFM01SharedNativeReadBoundary(t *testing.T) {
	q := modapi.ObservationQueryRequest{
		MapID: 0, Epoch: 18, Cursor: 90, Budget: 2,
		Reads: []modapi.FacetFamilies{
			{Facet: 68, Families: 3, Selector: []byte("TQ01")},
			{Facet: 100, Families: 1},
		},
	}
	source := &observationQueryTestView{batch: modapi.ChangeBatch{
		MapID: 0, Epoch: 18, From: 90, To: 93, More: true,
		Rows:    []modapi.ChangeRow{{Facet: 68, ID: 12, Families: 1, Tombstone: true}},
		Unknown: []modapi.FamilyMask{2, 0},
	}}
	h := &Host{currentView: source, currentMap: 0, currentScoped: true}
	buf := make([]byte, 4096)
	if _, err := modapi.EncodeObservationQueryRequest(buf, q); err != nil {
		t.Fatal(err)
	}
	n, err := h.observationQueryReply(buf)
	if err != nil || source.calls != 1 || !reflect.DeepEqual(source.request, q) {
		t.Fatalf("A read: n=%d calls=%d request=%+v err=%v", n, source.calls, source.request, err)
	}
	progress, payload, err := modapi.DecodeObservationQueryReply(buf[:n])
	wantProgress := modapi.ObservationQueryProgress{MapID: 0, Epoch: 18, From: 90, To: 93, More: true}
	wantBytes, encodeErr := modapi.EncodeChangeBatch(source.batch)
	wantProgress.ReplyBytes = uint32(len(wantBytes))
	if err != nil || encodeErr != nil || progress != wantProgress || !bytes.Equal(payload, wantBytes) {
		t.Fatalf("A reply: progress=%+v err=%v encode=%v", progress, err, encodeErr)
	}
	// The B import calls exactly the same function and receives the typed
	// batch directly, without another conversion or public source query.
	batch, err := h.readObservationBatch(q, false, h.observationPageBytes())
	if err != nil || source.calls != 2 || !reflect.DeepEqual(source.request, q) || !reflect.DeepEqual(batch, source.batch) {
		t.Fatalf("B read: batch=%+v calls=%d err=%v", batch, source.calls, err)
	}
	foreign := q
	foreign.MapID = 7
	if _, err := h.readObservationBatch(foreign, false, h.observationPageBytes()); err == nil || source.calls != 2 {
		t.Fatal("scoped callback queried another map")
	}
	h.currentScoped = false
	source.batch = modapi.ChangeBatch{MapID: 7, Epoch: 21, From: 0, To: 100, Unknown: []modapi.FamilyMask{0, 1}}
	if _, err := modapi.EncodeObservationQueryRequest(buf, foreign); err != nil {
		t.Fatal(err)
	}
	n, err = h.observationQueryReply(buf)
	if err != nil || source.calls != 3 || !reflect.DeepEqual(source.request, foreign) {
		t.Fatalf("unscoped A read: n=%d calls=%d err=%v", n, source.calls, err)
	}
	progress, payload, err = modapi.DecodeObservationQueryReply(buf[:n])
	empty, decodeErr := modapi.DecodeChangeBatch(payload)
	if err != nil || decodeErr != nil || progress.MapID != 7 || progress.From != 0 || progress.More || len(empty.Rows) != 0 ||
		!reflect.DeepEqual(empty.Unknown, source.batch.Unknown) {
		t.Fatalf("empty Full with ordered Unknown: progress=%+v batch=%+v err=%v decode=%v", progress, empty, err, decodeErr)
	}
}

func TestObservationFM01MalformedScopeNeverReadsNative(t *testing.T) {
	q := modapi.ObservationQueryRequest{MapID: 7, Budget: 1,
		Reads: []modapi.FacetFamilies{{Facet: 68, Families: 1, Selector: []byte("TQ01")}, {Facet: 100, Families: 2}}}
	source := &observationQueryTestView{}
	h := &Host{currentView: source, currentMap: 7, currentScoped: true}
	buf := make([]byte, 4096)
	size, err := modapi.EncodeObservationQueryRequest(buf, q)
	if err != nil {
		t.Fatal(err)
	}
	// These are malformed wire scopes, not Native Unknown families.
	// A must reject before invoking the shared query boundary.
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"cross_map_header", 40, 8},
		{"legacy_schema", 36, 1},
		{"physical_page_cursor", 12, 1},
		{"no_cbor", 16, 1},
		{"zero_budget", 16, 1 << 31},
		{"excess_budget", 16, 1<<31 | 129},
		{"extra_channel_byte", 20, uint32(size - 24 + 1)},
		{"zero_reads", 64, 0},
		{"truncated_selector", 80, 4096},
		{"duplicate_facet", 88, 68},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := bytes.Clone(buf)
			put32(req[tc.offset:tc.offset+4], tc.value)
			if n, err := h.observationQueryReply(req); err == nil || n != 0 || source.calls != 0 {
				t.Fatalf("malformed scope reached Native: n=%d calls=%d err=%v", n, source.calls, err)
			}
		})
	}
}

func TestObservationFM01ReplyBudgetAndDiagnostics(t *testing.T) {
	q := modapi.ObservationQueryRequest{
		MapID: 0, Epoch: 1, Cursor: 7, Budget: 1,
		Reads: []modapi.FacetFamilies{{Facet: 100, Families: 1}},
	}
	source := &observationQueryTestView{batch: modapi.ChangeBatch{
		MapID: 0, Epoch: 1, From: 7, To: 8, More: true,
		Rows: []modapi.ChangeRow{{Facet: 100, ID: 1, Families: 1, Fields: bytes.Repeat([]byte{0x01}, 2048)}},
	}}
	h := &Host{currentView: source, currentMap: 0, currentScoped: true}
	var before map[string]uint64
	if diag.Enabled {
		before = diag.SnapshotCounters()
	}
	short := make([]byte, 128)
	if _, err := modapi.EncodeObservationQueryRequest(short, q); err != nil {
		t.Fatal(err)
	}
	beforeShort := bytes.Clone(short)
	if n, err := h.observationQueryReply(short); err == nil || n != 0 || source.calls != 1 || !bytes.Equal(short, beforeShort) {
		t.Fatalf("over-capacity reply: n=%d calls=%d err=%v", n, source.calls, err)
	}
	buf := make([]byte, 4096)
	if _, err := modapi.EncodeObservationQueryRequest(buf, q); err != nil {
		t.Fatal(err)
	}
	n, err := h.observationQueryReply(buf)
	if err != nil || source.calls != 2 {
		t.Fatalf("retry: n=%d calls=%d err=%v", n, source.calls, err)
	}
	if diag.Enabled {
		after := diag.SnapshotCounters()
		if after["reads"]-before["reads"] != 2 ||
			after["discarded_reads"]-before["discarded_reads"] != 1 ||
			after["bytes"]-before["bytes"] != uint64(n-modapi.ObservationQueryReplyHeader) {
			t.Fatalf("shared query accounting: before=%v after=%v n=%d", before, after, n)
		}
	}
}

func TestObservationFM01IndependentTickGrants(t *testing.T) {
	h := &Host{currentTick: 9, opts: Options{ObservationWorkPerTick: 1024, ObservationReplyBytesPerTick: 2 * modapi.ObservationQueryMaxBytes, ObservationImportsPerTick: 2, Fuel: 1 << 32}}
	if err := h.admitObservationImport(modapi.ObservationQueryMaxBytes, importCost+words(modapi.ObservationQueryMaxBytes)); err != nil {
		t.Fatal(err)
	}
	if err := h.chargeObservationReply(uint64(modapi.ObservationQueryMaxBytes)+1, 0); err != nil {
		t.Fatal(err)
	}
	if h.remainingObservationBytes() != modapi.ObservationQueryMaxBytes-1 || h.remainingObservationWork() != 1024 || h.remainingObservationImports() != 1 {
		t.Fatal("byte grant conflated with candidate work")
	}
	if err := h.admitObservationImport(modapi.ObservationQueryMaxBytes, importCost+words(modapi.ObservationQueryMaxBytes)); err == nil {
		t.Fatal("byte admission bypass")
	}
	h.currentTick++
	if err := h.admitObservationImport(1, importCost+words(1)); err != nil {
		t.Fatal(err)
	}
	if err := h.admitObservationImport(1, importCost+words(1)); err != nil {
		t.Fatal(err)
	}
	if err := h.admitObservationImport(1, importCost+words(1)); err == nil {
		t.Fatal("import grant bypass")
	}
	h.currentTick++
	h.opts.Fuel = 1
	if h.remainingObservationImports() != 0 {
		t.Fatal("fuel grant bypass")
	}
}

func TestRetiredObservationFacetsDoNotReachPhysicalQuery(t *testing.T) {
	g := game.New(game.Config{Seed: 39, Width: 48, Height: 48})
	runner, err := attachModules(g)
	if err != nil {
		t.Fatal(err)
	}
	before := g.StateHash()
	for _, facet := range []uint32{78, 79} {
		h := c4QueryHost(t)
		if _, err := physicalQueryV3Packet(t, h, runner.ReadView(), facet, 0, 1, "FULL"); err == nil || !h.Stats()[0].Off {
			t.Fatalf("retired observation facet %d accepted through physical ABI", facet)
		}
	}
	if g.StateHash() != before {
		t.Fatal("rejected observation route changed Native state")
	}

	// The old FC02 mining selection is 36 bytes, not the bounded
	// physical 8-byte cell sequence. The physical decoder itself
	// rejects it; there is no legacy observation dispatch branch.
	h := c4QueryHost(t)
	channel := make([]byte, 36)
	copy(channel, "FC02")
	if _, err := c4ImportQuery(t, h, runner.ReadView(), QueryFacetMiningSites, 0, 1, true, channel...); err == nil || !h.Stats()[0].Off {
		t.Fatal("retired FC02 mining selector accepted")
	}
	if g.StateHash() != before {
		t.Fatal("rejected legacy selector changed Native state")
	}
}
