// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package statehash

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"
	"reflect"
	"slices"
	"sync"
)

// Bytes is the FNV-64a hash of b.
func Bytes(b []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64()
}

// Of is the FNV-64a hash of a canonical encoding of v: every exported
// struct field, slice element and map entry (maps in ascending order of
// their encoded keys), with lengths and nil-ness included so different
// shapes never collide by concatenation. Unexported fields, funcs and
// channels are skipped (they are not state a save carries).
func Of(v any) uint64 {
	var e encoder
	e.value(reflect.ValueOf(v))
	return Bytes(e.buf)
}

// Flat is a struct that hashes as one flat struct instead of its own: a
// type that groups fields it once held directly keeps its hash. kept are
// the fields it had when its hash was frozen, in that order. added came
// later and hash only when non-zero, in Of too: saved commands hold IDs
// and quotes made with Of, so a new field must not move them. HashFields
// must depend on the type only, never on the value: its result is kept for
// the life of the process.
type Flat interface {
	HashFields() (kept, added []reflect.StructField)
}

var flatType = reflect.TypeFor[Flat]()

// FlatFields is T's fields for Flat, the ones in the structs it embeds by
// value among them: kept are those named in order, added the rest.
func FlatFields[T any](order []string) (kept, added []reflect.StructField) {
	for _, f := range reflect.VisibleFields(reflect.TypeFor[T]()) {
		switch {
		case f.Anonymous || !f.IsExported():
		case slices.Contains(order, f.Name):
			kept = append(kept, f)
		default:
			added = append(added, f)
		}
	}
	slices.SortFunc(kept, func(a, b reflect.StructField) int {
		return slices.Index(order, a.Name) - slices.Index(order, b.Name)
	})
	return kept, added
}

// encoder appends a canonical encoding to buf. sparse (OfFields) encodes
// structs as their non-zero exported fields by name and arrays without
// trailing zero elements, so a field or array slot appended at its zero
// value never moves a hash.
type encoder struct {
	buf    []byte
	sparse bool
}

// planField is a field a struct type hashes.
type planField struct {
	name  string
	index []int
	added bool // Flat's added: hashed by name, and only when non-zero
}

// plans caches plan's result per type; a stored plan never changes.
var plans sync.Map // reflect.Type -> []planField

// plan is the fields v's type hashes, in order.
func plan(v reflect.Value) []planField {
	t := v.Type()
	if p, ok := plans.Load(t); ok {
		return p.([]planField)
	}
	var p []planField
	if t.Implements(flatType) {
		kept, added := v.Interface().(Flat).HashFields()
		for _, f := range kept {
			p = append(p, planField{name: f.Name, index: f.Index})
		}
		for _, f := range added {
			p = append(p, planField{name: f.Name, index: f.Index, added: true})
		}
	} else {
		p = make([]planField, 0, t.NumField())
		for i := range t.NumField() {
			if f := t.Field(i); f.IsExported() {
				p = append(p, planField{name: f.Name, index: f.Index})
			}
		}
	}
	plans.Store(t, p)
	return p
}

func (e *encoder) u64(x uint64) { e.buf = binary.LittleEndian.AppendUint64(e.buf, x) }

func (e *encoder) tag(b byte) { e.buf = append(e.buf, b) }

func (e *encoder) str(s string) {
	e.u64(uint64(len(s)))
	e.buf = append(e.buf, s...)
}

func (e *encoder) value(v reflect.Value) {
	if !v.IsValid() {
		e.tag(0)
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			e.tag(1)
		} else {
			e.tag(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.u64(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		e.u64(v.Uint())
	case reflect.Float32, reflect.Float64:
		e.u64(math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		c := v.Complex()
		e.u64(math.Float64bits(real(c)))
		e.u64(math.Float64bits(imag(c)))
	case reflect.String:
		e.str(v.String())
	case reflect.Array:
		n := v.Len()
		if e.sparse {
			for n > 0 && isZero(v.Index(n-1)) {
				n--
			}
			e.u64(uint64(n))
		}
		for i := 0; i < n; i++ {
			e.value(v.Index(i))
		}
	case reflect.Slice:
		if v.IsNil() {
			e.tag(0)
			return
		}
		e.tag(1)
		e.u64(uint64(v.Len()))
		if v.Type().Elem().Kind() == reflect.Uint8 {
			e.buf = append(e.buf, v.Bytes()...)
			return
		}
		for i := 0; i < v.Len(); i++ {
			e.value(v.Index(i))
		}
	case reflect.Map:
		e.mapValue(v)
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			e.tag(0)
			return
		}
		e.tag(1)
		e.value(v.Elem())
	case reflect.Struct:
		for _, f := range plan(v) {
			fv := v.FieldByIndex(f.index)
			if e.sparse || f.added { // skip a zero field and name the rest
				if isZero(fv) {
					continue
				}
				e.tag(2)
				e.str(f.name)
			}
			e.value(fv)
		}
		if e.sparse {
			e.tag(3)
		}
	default: // func, chan, unsafe pointer: not state
	}
}

func (e *encoder) mapValue(v reflect.Value) {
	if v.IsNil() {
		e.tag(0)
		return
	}
	e.tag(1)
	e.u64(uint64(v.Len()))
	type kv struct{ k, v []byte }
	entries := make([]kv, 0, v.Len())
	it := v.MapRange()
	for it.Next() {
		ke, ve := encoder{sparse: e.sparse}, encoder{sparse: e.sparse}
		ke.value(it.Key())
		ve.value(it.Value())
		entries = append(entries, kv{ke.buf, ve.buf})
	}
	slices.SortFunc(entries, func(a, b kv) int { return bytes.Compare(a.k, b.k) })
	for _, en := range entries {
		e.buf = append(e.buf, en.k...)
		e.buf = append(e.buf, en.v...)
	}
}

// OfFields hashes named values in ascending name order, skipping zero
// values (nil or empty slices and maps included): a field added at its
// zero value, or renamed, leaves the hash alone, so golden pins follow
// behaviour rather than a save format. Values are encoded sparsely
// (ENG-003): inside them too, a struct field or trailing array slot
// appended at its zero value leaves the hash alone.
func OfFields(fields map[string]any) uint64 {
	names := make([]string, 0, len(fields))
	for n, v := range fields {
		if !isZero(reflect.ValueOf(v)) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	e := encoder{sparse: true}
	for _, n := range names {
		e.value(reflect.ValueOf(n))
		e.value(reflect.ValueOf(fields[n]))
	}
	return Bytes(e.buf)
}

func isZero(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Slice, reflect.Map:
		return v.Len() == 0
	}
	return v.IsZero()
}
