// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"bytes"
	"fmt"
	"math/bits"
	"slices"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/pkg/modapi"
)

// catalog is the fields of a facet with their encoded names, in the order the
// deterministic encoding wants them.
type catalog struct {
	fields []catalogField
	size   [64]int // fields per family
}

type catalogField struct {
	path   string
	name   []byte
	family uint8
}

type encoder struct {
	mode cbor.UserBufferEncMode
	buf  bytes.Buffer
}

func (e *encoder) init() error {
	if e.mode != nil {
		return nil
	}
	opts := cbor.CoreDetEncOptions()
	opts.NilContainers = cbor.NilContainerAsEmpty
	mode, err := opts.UserBufferEncMode()
	e.mode = mode
	return err
}

func (e *Engine) catalog(id modapi.FacetID) (*catalog, error) {
	if c := e.catalogs[id]; c != nil {
		return c, nil
	}
	c := &catalog{}
	for _, f := range modapi.ObservationFamilies(id) {
		bit := uint8(bits.TrailingZeros64(uint64(f.Mask)))
		c.size[bit] = len(f.Fields)
		for _, path := range f.Fields {
			name, err := e.buf.mode.Marshal(path)
			if err != nil {
				return nil, err
			}
			c.fields = append(c.fields, catalogField{path, name, bit})
		}
	}
	slices.SortFunc(c.fields, func(a, b catalogField) int { return bytes.Compare(a.name, b.name) })
	e.catalogs[id] = c
	return c, nil
}

// encode turns the fields of a row into what goes out: only the asked families,
// and of those only the complete ones. fields is used up.
func (e *Engine) encode(id modapi.FacetID, asked modapi.FamilyMask, fields map[string]any, typed bool) (complete modapi.FamilyMask, data []byte, values *modapi.ObservationFields, err error) {
	if err = e.buf.init(); err != nil {
		return 0, nil, nil, err
	}
	c, err := e.catalog(id)
	if err != nil {
		return 0, nil, nil, err
	}
	var have [64]int
	for _, f := range c.fields {
		if asked&(1<<f.family) == 0 {
			continue
		}
		if _, ok := fields[f.path]; ok {
			have[f.family]++
		}
	}
	n := 0
	for m := uint64(asked); m != 0; m &= m - 1 {
		if i := bits.TrailingZeros64(m); have[i] > 0 && have[i] == c.size[i] {
			complete |= 1 << i
			n += have[i]
		}
	}
	if complete == 0 {
		return 0, nil, nil, nil
	}
	if typed {
		if n != len(fields) {
			for path := range fields {
				if family, ok := modapi.ObservationFieldFamily(id, path); !ok || family&complete == 0 {
					delete(fields, path)
				}
			}
		}
		if values = modapi.NewObservationFields(fields); values == nil {
			return 0, nil, nil, fmt.Errorf("observe: a field of facet %d cannot be detached", id)
		}
		return complete, nil, values, nil
	}
	buf := &e.buf.buf
	buf.Reset()
	switch { // the head of a map
	case n < 24:
		buf.WriteByte(0xa0 | byte(n))
	case n < 1<<8:
		buf.Write([]byte{0xb8, byte(n)})
	default:
		buf.Write([]byte{0xb9, byte(n >> 8), byte(n)})
	}
	for _, f := range c.fields {
		if complete&(1<<f.family) == 0 {
			continue
		}
		buf.Write(f.name)
		if err = e.buf.mode.MarshalToBuffer(fields[f.path], buf); err != nil {
			return 0, nil, nil, err
		}
	}
	return complete, bytes.Clone(buf.Bytes()), nil, nil
}
