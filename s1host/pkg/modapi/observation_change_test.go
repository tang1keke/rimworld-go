package modapi

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"
)

func TestChangeBatchRoundTrip(t *testing.T) {
	batch := ChangeBatch{
		Epoch: 7, MapID: 3, From: 0, To: 19, More: true,
		Rows: []ChangeRow{
			{Facet: 2, ID: 41, Families: 1 | FamilyMask(1)<<63, Fields: []byte{0xa1, 0x61, 'x', 0x00}},
			{Facet: 3, ID: 42, Tombstone: true, Fields: []byte{}},
		},
		Unknown: []FamilyMask{0, 4},
	}
	wire, err := EncodeChangeBatch(batch)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeChangeBatch(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, batch) {
		t.Fatalf("full batch changed: got %#v, want %#v", decoded, batch)
	}

	// A second page begins at the first page's To, not at zero.
	next := ChangeBatch{
		Epoch: batch.Epoch, MapID: batch.MapID, From: batch.To, To: 22,
		Rows:    []ChangeRow{{Facet: 2, ID: 41, Families: 2, Fields: []byte{0xa1, 0x61, 'y', 0x00}}},
		Unknown: []FamilyMask{},
	}
	wire, err = EncodeChangeBatch(next)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err = DecodeChangeBatch(wire)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, next) {
		t.Fatalf("continuation changed: got %#v, want %#v", decoded, next)
	}
	reencoded, err := EncodeChangeBatch(decoded)
	if err != nil || !bytes.Equal(wire, reencoded) {
		t.Fatalf("non-deterministic round trip: %v", err)
	}

}

func TestObservationFieldsDetachConcreteGraph(t *testing.T) {
	type row struct {
		Cells  []Cell
		ByName map[string]*Cell
		Extra  any
		Array  [2]Cell
	}
	point := &Cell{X: 7, Y: 9}
	sourceRow := row{
		Cells:  []Cell{{X: 1, Y: 2}},
		ByName: map[string]*Cell{"home": point},
		Extra:  []uint32{4, 8},
		Array:  [2]Cell{{X: 3, Y: 5}},
	}
	paths := map[string]any{
		"row":      sourceRow,
		"point":    point,
		"typedNil": []Cell(nil),
		"absent":   nil,
	}
	frozen := NewObservationFields(paths)
	if frozen == nil || frozen.Len() != len(paths) {
		t.Fatal("concrete field set was not retained")
	}
	if charge := frozen.RetainedBytes(); charge <= uint64(len(sourceRow.Cells))*uint64(reflect.TypeFor[Cell]().Size()) {
		t.Fatal("retained charge omitted containers", charge)
	}
	delete(paths, "row")
	point.X = 77
	sourceRow.Cells[0].X = 99
	sourceRow.ByName["other"] = &Cell{X: 100}
	sourceRow.Extra.([]uint32)[0] = 100
	sourceRow.Array[0].X = 100
	raw, ok := frozen.Lookup("row")
	got, typed := raw.(row)
	if !ok || !typed || got.Cells[0] != (Cell{X: 1, Y: 2}) ||
		*got.ByName["home"] != (Cell{X: 7, Y: 9}) ||
		len(got.ByName) != 1 || got.Extra.([]uint32)[0] != 4 ||
		got.Array[0] != (Cell{X: 3, Y: 5}) {
		t.Fatal("Native mutations leaked into typed row", got)
	}
	rawPoint, _ := frozen.Lookup("point")
	if rawPoint.(*Cell) != got.ByName["home"] || rawPoint.(*Cell) == point {
		t.Fatal("detached shared reference was copied again or retained Native pointer")
	}
	nilSlice, ok := frozen.Lookup("typedNil")
	if !ok || nilSlice.([]Cell) != nil {
		t.Fatal("typed nil container changed before consumer normalization")
	}
	if null, ok := frozen.Lookup("absent"); !ok || null != nil {
		t.Fatal("present null became absent")
	}
	visited := 0
	frozen.Range(func(string, any) bool { visited++; return false })
	if visited != 1 {
		t.Fatal("Range did not stop at consumer boundary")
	}
	var empty *ObservationFields
	if empty.Len() != 0 || empty.RetainedBytes() != 0 {
		t.Fatal("nil field metadata not empty")
	}
	if _, ok := empty.Lookup("x"); ok {
		t.Fatal("nil field set supplied a value")
	}
	empty.Range(func(string, any) bool { t.Fatal("visited nil set"); return true })
}

func TestObservationFieldsRejectUnrepresentableReferences(t *testing.T) {
	cyclic := map[string]any{}
	cyclic["self"] = cyclic
	type hidden struct{ cells []Cell }
	for _, value := range []any{
		cyclic, make(chan int), func() {}, hidden{cells: []Cell{{X: 1}}},
	} {
		if NewObservationFields(map[string]any{"value": value}) != nil {
			t.Fatalf("retained unsupported process/reference value %T", value)
		}
	}
	if v := NewObservationFields(nil); v == nil || v.Len() != 0 {
		t.Fatal("empty complete row was rejected")
	}

	if v := NewObservationFields(map[string]any{"value": hidden{}}); v == nil || v.Len() != 1 {
		t.Fatal("zero private reference rejected")
	}
}

func TestObservationFieldsRetainedChargeTracksNestedValues(t *testing.T) {
	first := NewObservationFields(map[string]any{"rows": []Cell{{X: 1}}})
	second := NewObservationFields(map[string]any{"rows": make([]Cell, 4096)})
	if first == nil || second == nil ||
		second.RetainedBytes()-first.RetainedBytes() < 4095*uint64(reflect.TypeFor[Cell]().Size()) {
		t.Fatal("nested retained storage was not charged")
	}
	state := observationFieldClone{bytes: ^uint64(0) - 3}
	state.add(4)
	if state.bytes != ^uint64(0) {
		t.Fatal("retained charge overflow wrapped")
	}
	state = observationFieldClone{}
	state.storage(^uint64(0), 2)
	if state.bytes != ^uint64(0) {
		t.Fatal("container charge overflow wrapped")
	}

	// Scalar fields need only the fixed entry, detached path, and boxed value.
	// No second hash table, map slots, or uncharged spare capacity.
	scalar := map[string]any{"z": uint64(12), "a": uint32(7), "null": nil, "b": true}
	compact := NewObservationFields(scalar)
	want := uint64(reflect.TypeFor[ObservationFields]().Size()) +
		uint64(len(scalar))*uint64(reflect.TypeFor[observationField]().Size()) +
		uint64(len("zabnull")) + uint64(reflect.TypeFor[uint64]().Size()) +
		uint64(reflect.TypeFor[uint32]().Size()) + uint64(reflect.TypeFor[bool]().Size())
	if compact == nil || compact.RetainedBytes() != want {
		t.Fatal("scalar row retained unexpected storage", compact.RetainedBytes(), want)
	}
	for path, expected := range scalar {
		actual, present := compact.Lookup(path)
		if !present || actual != expected {
			t.Fatal("compact field lookup lost present value", path, actual, expected)
		}
	}
	if _, present := compact.Lookup("absent"); present {
		t.Fatal("absent compact field was reported present")
	}
	root := map[string]any{}
	root["back"] = &root
	if NewObservationFields(root) != nil {
		t.Fatal("root map back-reference was retained")
	}
}

func TestObservationFieldsDetachLargeMaskAndScalarArray(t *testing.T) {
	type nativeMask []byte
	type nativeArray [256]uint32
	mask := make(nativeMask, 31250)
	mask[0], mask[len(mask)-1] = 3, 7
	array := nativeArray{0: 11, 255: 17}
	fields := NewObservationFields(map[string]any{"mask": mask, "array": &array})
	if fields == nil || fields.RetainedBytes() < uint64(len(mask))+uint64(reflect.TypeFor[nativeArray]().Size()) {
		t.Fatal("bulk value storage not retained")
	}
	mask[0], mask[len(mask)-1] = 99, 99
	array[0], array[len(array)-1] = 99, 99
	rawMask, ok := fields.Lookup("mask")
	gotMask, correctMask := rawMask.(nativeMask)
	rawArray, arrayPresent := fields.Lookup("array")
	gotArray, correctArray := rawArray.(*nativeArray)
	if !ok || !correctMask || len(gotMask) != 31250 || gotMask[0] != 3 || gotMask[len(gotMask)-1] != 7 ||
		!arrayPresent || !correctArray || gotArray == &array || gotArray[0] != 11 || gotArray[len(gotArray)-1] != 17 {
		t.Fatal("bulk detached values lost concrete type or retained Native backing")
	}
}

func TestChangeBatchRejectsInProcessValuesWithoutWritingWire(t *testing.T) {
	batch := ChangeBatch{
		Epoch: 1, To: 1,
		Rows: []ChangeRow{{Facet: 2, ID: 1, Families: 1, Values: NewObservationFields(map[string]any{"ID": uint32(1)})}},
	}
	if _, err := EncodeChangeBatch(batch); err == nil {
		t.Fatal("typed fields silently omitted by byte encoder")
	}
	dst := bytes.Repeat([]byte{0x5a}, 256)
	before := bytes.Clone(dst)
	if _, err := EncodeChangeBatchInto(dst, batch); err == nil || !bytes.Equal(dst, before) {
		t.Fatal("typed-only row modified byte destination")
	}
	batch.Rows[0].Fields = []byte{0xa0}
	if _, err := EncodeChangeBatch(batch); err == nil {
		t.Fatal("mixed row silently chose one representation")
	}
}

func TestChangeBatchEmptyCanonicalWire(t *testing.T) {
	// CBOR map keys use the existing Core Deterministic ordering, and nil
	// containers encode as empty arrays, not null.
	want := []byte{
		0xa7,
		0x62, 't', 'o', 0x00,
		0x64, 'f', 'r', 'o', 'm', 0x00,
		0x64, 'm', 'o', 'r', 'e', 0xf4,
		0x64, 'r', 'o', 'w', 's', 0x80,
		0x65, 'e', 'p', 'o', 'c', 'h', 0x00,
		0x65, 'm', 'a', 'p', 'I', 'D', 0x00,
		0x67, 'u', 'n', 'k', 'n', 'o', 'w', 'n', 0x80,
	}
	got, err := EncodeChangeBatch(ChangeBatch{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("wire: got %x, want %x", got, want)
	}
	decoded, err := DecodeChangeBatch(want)
	if err != nil || len(decoded.Rows) != 0 || len(decoded.Unknown) != 0 {
		t.Fatalf("empty full batch: %#v, %v", decoded, err)
	}
}

func TestChangeBatchRejectsMalformedWire(t *testing.T) {
	valid, err := EncodeChangeBatch(ChangeBatch{})
	if err != nil {
		t.Fatal(err)
	}
	for name, wire := range map[string][]byte{
		"null":           {0xf6},
		"wrong type":     {0x80},
		"truncated":      valid[:len(valid)-1],
		"trailing":       append(append([]byte{}, valid...), 0x00),
		"duplicate key":  {0xa2, 0x62, 't', 'o', 0x01, 0x62, 't', 'o', 0x02},
		"indefinite map": {0xbf, 0xff},
		"wrong field":    {0xa1, 0x62, 't', 'o', 0xf4},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeChangeBatch(wire); err == nil {
				t.Fatal("accepted malformed change batch")
			}
		})
	}
	if _, err := EncodeChangeBatch(ChangeBatch{Unknown: make([]FamilyMask, maxChangeBatchElements+1)}); err == nil {
		t.Fatal("encoded array beyond decoder limit")
	}
}

// The bounded in-place encoder must be byte-identical to the original
// allocating canonical codec, and must never partially replace a request
// when the complete reply cannot fit.
func TestChangeBatchBorrowedDestinationParity(t *testing.T) {
	rng := rand.New(rand.NewSource(271327))
	edges := []uint64{0, 1, 23, 24, 255, 256, 65535, 65536, 1<<32 - 1, 1 << 32, ^uint64(0)}
	pick := func() uint64 { return edges[rng.Intn(len(edges))] }
	for _, rows := range []int{0, 1, 23, 24, 255, 256, 128, 7, 9} {
		b := ChangeBatch{Epoch: pick(), From: pick(), To: pick(), MapID: uint32(pick()), More: rows%2 == 0}
		for i := range rows {
			n := int(edges[rng.Intn(7)])
			fields := make([]byte, n)
			_, _ = rng.Read(fields)
			if i%11 == 0 {
				fields = nil
			}
			b.Rows = append(b.Rows, ChangeRow{Facet: uint32(pick()), ID: pick(), Families: FamilyMask(pick()), Tombstone: i%2 == 0, Fields: fields})
			b.Unknown = append(b.Unknown, FamilyMask(pick()))
		}
		want, err := EncodeChangeBatch(b)
		if err != nil {
			t.Fatal(err)
		}
		raw := bytes.Repeat([]byte{0xa5}, len(want)+17)
		got, err := EncodeChangeBatchInto(raw, b)
		if err != nil || got != len(want) || !bytes.Equal(raw[:got], want) || !bytes.Equal(raw[got:], bytes.Repeat([]byte{0xa5}, 17)) {
			t.Fatalf("rows=%d borrowed reply changed bytes or tail: n=%d want=%d err=%v", rows, got, len(want), err)
		}
		// len, not cap, is the actual authorized reply boundary.
		before := bytes.Repeat([]byte{0x56}, len(want)+17)
		short := bytes.Clone(before)
		required, e := EncodeChangeBatchInto(short[:len(want)-1], b)
		if e == nil || required != len(want) || !bytes.Equal(short, before) {
			t.Fatalf("rows=%d undersized destination changed: %d %v", rows, required, e)
		}
	}
	// Reject structural and byte-limit overflow before touching any bytes.
	for _, b := range []ChangeBatch{
		{Unknown: make([]FamilyMask, maxChangeBatchElements+1)},
		{Rows: []ChangeRow{{Fields: make([]byte, MaxChangeBatchBytes)}}},
	} {
		dst := []byte{0xa5, 0xb6, 0xc7}
		if _, err := EncodeChangeBatchInto(dst, b); err == nil || !bytes.Equal(dst, []byte{0xa5, 0xb6, 0xc7}) {
			t.Fatal("oversized batch modified destination")
		}
	}
}
