package modapi

import (
	"reflect"
	"slices"
	"strings"
)

// FacetID uses the existing uint32 query facet identifiers.
type FacetID = uint32

// FamilyMask selects field families within one facet. Core defines the bit
// assignments for each facet independently of any consumer.
type FamilyMask uint64

// FacetFamilies is one read selection. Selector contains the facet's existing
// opaque selector bytes; an empty selector requests the unscoped facet.
type FacetFamilies struct {
	Facet    FacetID    `cbor:"facet"`
	Families FamilyMask `cbor:"families"`
	Selector []byte     `cbor:"selector,omitempty"`
}

// ObservationEcologyPenSelector addresses the physical pen singleton, not the public animal roster.
const ObservationEcologyPenSelector byte = 2

// ChangeBatch is the common result of a budgeted observation read, regardless
// of how the result reaches its consumer. Epoch identifies the tracker
// generation; consumers request a full read after a change of epoch.
//
// From and To delimit the cursor interval [From, To). From == 0 starts a
// full read. More means that the next read must continue from To. The
// consumer, not the transport, owns cursor continuity and full resync.
type ChangeBatch struct {
	Epoch   uint64       `cbor:"epoch"`
	MapID   uint32       `cbor:"mapID"`
	From    uint64       `cbor:"from"`
	To      uint64       `cbor:"to"`
	More    bool         `cbor:"more"`
	Rows    []ChangeRow  `cbor:"rows"`
	Unknown []FamilyMask `cbor:"unknown"` // families whose writer coverage is unknown, not known absent
	// Native read receipt metadata, not retained observation values.
	WorkUsed uint32 `cbor:"-"`
	// FullOnlyFamilies is actual producer coverage for a single-read request.
	// It permits the consumer to separate current-only facts from stable
	// writer-backed facts without guessing a domain policy.
	FullOnlyFamilies FamilyMask `cbor:"-"`
	// WriterFamilies is the existing Native delta coverage for a single
	// executed read. Zero (including older replies) carries no coverage.
	// A complete page has caught up these families through its actual K;
	// current-only families retain the first page K.
	WriterFamilies FamilyMask `cbor:"writer,omitempty"`
}

// ChangeRow carries only the field families returned for this row. A set bit
// denotes a returned family even if its values are zero; an unset bit says
// nothing about that family's values. A tombstone removes the row rather
// than supplying empty field values. Fields is the CBOR-encoded family data;
// the batch codec treats it as opaque bytes.
type ChangeRow struct {
	Facet     FacetID    `cbor:"facet"`
	ID        uint64     `cbor:"id"`
	Families  FamilyMask `cbor:"families"`
	Tombstone bool       `cbor:"tombstone"`
	Fields    []byte     `cbor:"fields"`
	// Values is detached in-process data, populated only by the typed read boundary.
	// Fields remains the unchanged opaque CBOR representation for sandbox transport.
	Values *ObservationFields `cbor:"-"`
}

// ObservationFields owns immutable concrete Native field values. It has no wire
// representation; only the granted in-process read boundary supplies it.
type ObservationFields struct {
	values        []observationField
	retainedBytes uint64
}

// NewObservationFields detaches the concrete values of one selected Native row.
// It returns nil for values that cannot cross the data-only boundary (cycles,
// process handles, or unexported reference-bearing state), as the wire encoder
// likewise cannot represent them. A nil or empty input produces a valid empty
// field set. No serialization or field-schema conversion is performed here.
func NewObservationFields(values map[string]any) *ObservationFields {
	out := &ObservationFields{values: make([]observationField, 0, len(values))}
	state := observationFieldClone{bytes: uint64(reflect.TypeFor[ObservationFields]().Size())}
	// The source map is only a materialization workspace. Retain one compact
	// immutable entry per present path rather than another hash table.
	state.storage(uint64(cap(out.values)), uint64(reflect.TypeFor[observationField]().Size()))
	if values != nil {
		state.root = observationFieldVisit{typ: reflect.TypeFor[map[string]any](), pointer: uintptr(reflect.ValueOf(values).UnsafePointer())}
	}
	for path, value := range values {
		state.add(uint64(len(path)))
		var detached any
		if value != nil {
			v := reflect.ValueOf(value)
			state.add(uint64(v.Type().Size()))
			copy, ok := state.clone(v)
			if !ok {
				return nil
			}
			detached = copy.Interface()
		}
		out.values = append(out.values, observationField{path: strings.Clone(path), value: detached})
	}
	slices.SortFunc(out.values, func(a, b observationField) int { return strings.Compare(a.path, b.path) })
	out.retainedBytes = state.bytes
	return out
}

// Lookup returns a borrowed immutable concrete value. The caller must never
// mutate returned maps, slices, pointers or nested fields; its lifetime is the
// field set's lifetime. Native mutable storage is never reachable from it.
func (v *ObservationFields) Lookup(path string) (any, bool) {
	if v == nil {
		return nil, false
	}
	i, ok := slices.BinarySearchFunc(v.values, path, func(field observationField, path string) int {
		return strings.Compare(field.path, path)
	})
	if !ok {
		return nil, false
	}
	return v.values[i].value, true
}

// Len returns the number of present field paths.
func (v *ObservationFields) Len() int {
	if v == nil {
		return 0
	}
	return len(v.values)
}

// Range visits borrowed immutable values until visit returns false.
// Iteration order is unspecified, as for a Go map.
func (v *ObservationFields) Range(visit func(string, any) bool) {
	if v == nil || visit == nil {
		return
	}
	for _, field := range v.values {
		if !visit(field.path, field.value) {
			return
		}
	}
}

// RetainedBytes is a conservative charge for the detached value graph, including
// container storage, nested allocations and strings. It is not CBOR wire size.
// Maps include spare slots and per-entry bookkeeping; allocator size classes
// are not a portable API. Shared completed references are charged only once.
func (v *ObservationFields) RetainedBytes() uint64 {
	if v == nil {
		return 0
	}
	return v.retainedBytes
}

type observationField struct {
	path  string
	value any
}
type observationFieldVisit struct {
	typ     reflect.Type
	pointer uintptr
	length  int
}

type observationFieldCopy struct {
	value  reflect.Value
	active bool
}

type observationFieldClone struct {
	bytes  uint64
	copies map[observationFieldVisit]observationFieldCopy
	root   observationFieldVisit
}

func (s *observationFieldClone) add(n uint64) {
	if n > ^uint64(0)-s.bytes {
		s.bytes = ^uint64(0)
		return
	}
	s.bytes += n
}

func (s *observationFieldClone) storage(count, size uint64) {
	if size != 0 && count > ^uint64(0)/size {
		s.add(^uint64(0))
		return
	}
	s.add(count * size)
}

func (s *observationFieldClone) clone(value reflect.Value) (reflect.Value, bool) {
	switch value.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
		return value, true
	case reflect.String:
		out := reflect.New(value.Type()).Elem()
		out.SetString(strings.Clone(value.String()))
		s.add(uint64(value.Len()))
		return out, true
	case reflect.Interface:
		if value.IsNil() {
			return reflect.Zero(value.Type()), true
		}
		s.add(uint64(value.Elem().Type().Size()))
		detached, ok := s.clone(value.Elem())
		if !ok {
			return reflect.Value{}, false
		}
		out := reflect.New(value.Type()).Elem()
		out.Set(detached)
		return out, true
	case reflect.Struct:
		if !observationFieldHasReferences(value.Type()) {
			return value, true
		}
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := 0; i < value.NumField(); i++ {
			field := value.Type().Field(i)
			if field.PkgPath != "" {
				if observationFieldHasReferences(field.Type) && !value.Field(i).IsZero() {
					return reflect.Value{}, false
				}
				continue
			}
			detached, ok := s.clone(value.Field(i))
			if !ok {
				return reflect.Value{}, false
			}
			out.Field(i).Set(detached)
		}
		return out, true
	case reflect.Array:
		if !observationFieldHasReferences(value.Type().Elem()) {
			return value, true
		}
		out := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			detached, ok := s.clone(value.Index(i))
			if !ok {
				return reflect.Value{}, false
			}
			out.Index(i).Set(detached)
		}
		return out, true
	case reflect.Pointer, reflect.Slice, reflect.Map:
		if value.IsNil() {
			return reflect.Zero(value.Type()), true
		}
		key := observationFieldVisit{typ: value.Type(), pointer: uintptr(value.UnsafePointer())}
		if value.Kind() == reflect.Slice {
			key.length = value.Len()
		}
		if key == s.root {
			return reflect.Value{}, false
		}
		if copy, exists := s.copies[key]; exists {
			return copy.value, !copy.active
		}
		if s.copies == nil {
			s.copies = make(map[observationFieldVisit]observationFieldCopy)
		}
		var out reflect.Value
		switch value.Kind() {
		case reflect.Pointer:
			out = reflect.New(value.Type().Elem())
			s.add(uint64(value.Type().Elem().Size()))
		case reflect.Slice:
			out = reflect.MakeSlice(value.Type(), value.Len(), value.Len())
			s.storage(uint64(value.Len()), uint64(value.Type().Elem().Size()))
		case reflect.Map:
			out = reflect.MakeMapWithSize(value.Type(), value.Len())
			s.add(64)
			slotBytes := uint64(value.Type().Key().Size()) + uint64(value.Type().Elem().Size()) + 8
			s.storage(8, slotBytes)
			s.storage(uint64(value.Len()), slotBytes)
			s.storage(uint64(value.Len()), slotBytes)
		}
		s.copies[key] = observationFieldCopy{value: out, active: true}
		switch value.Kind() {
		case reflect.Pointer:
			detached, ok := s.clone(value.Elem())
			if !ok {
				return reflect.Value{}, false
			}
			out.Elem().Set(detached)
		case reflect.Slice:
			if !observationFieldHasReferences(value.Type().Elem()) {
				reflect.Copy(out, value)
				break
			}
			for i := 0; i < value.Len(); i++ {
				detached, ok := s.clone(value.Index(i))
				if !ok {
					return reflect.Value{}, false
				}
				out.Index(i).Set(detached)

			}
		case reflect.Map:
			iter := value.MapRange()
			for iter.Next() {
				key, ok := s.clone(iter.Key())
				if !ok {
					return reflect.Value{}, false
				}
				item, ok := s.clone(iter.Value())
				if !ok {
					return reflect.Value{}, false
				}
				out.SetMapIndex(key, item)
			}
		}
		s.copies[key] = observationFieldCopy{value: out}
		return out, true
	default:
		return reflect.Value{}, false
	}
}

func observationFieldHasReferences(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64:
		return false
	case reflect.Array:
		return observationFieldHasReferences(typ.Elem())
	case reflect.Struct:
		for i := 0; i < typ.NumField(); i++ {
			if observationFieldHasReferences(typ.Field(i).Type) {
				return true
			}
		}
		return false
	default:
		return true
	}
}
