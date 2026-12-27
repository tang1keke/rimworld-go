package modapi

import (
	"bytes"
	"fmt"
	"math"

	"github.com/fxamacker/cbor/v2"
)

// MaxChangeBatchBytes is the existing 64 MiB upper bound for a native
// observation response. Individual reads remain subject to their own budgets.
const MaxChangeBatchBytes = 64 << 20

// Match the canonical CBOR decoder's normal structural array limit. Enforce
// it on encode as well so a successful encode can be decoded by this codec.
const maxChangeBatchElements = 131072

var changeBatchEnc = func() cbor.UserBufferEncMode {
	opts := cbor.CoreDetEncOptions()
	opts.NilContainers = cbor.NilContainerAsEmpty
	mode, err := opts.EncMode()
	if err != nil {
		panic(err)
	}
	return mode.(cbor.UserBufferEncMode)
}()

var changeBatchDec = func() cbor.DecMode {
	opts := cbor.DecOptions{
		DupMapKey:        cbor.DupMapKeyEnforcedAPF,
		IndefLength:      cbor.IndefLengthForbidden,
		MaxArrayElements: maxChangeBatchElements,
	}
	mode, err := opts.DecMode()
	if err != nil {
		panic(err)
	}
	return mode
}()

// EncodeChangeBatch encodes the common transport model in deterministic CBOR.
// It does not interpret or re-encode the per-facet field bytes.
func EncodeChangeBatch(batch ChangeBatch) ([]byte, error) {
	for _, row := range batch.Rows {
		if row.Values != nil {
			return nil, fmt.Errorf("change batch: typed values require the in-process transport")
		}
	}
	if len(batch.Rows) > maxChangeBatchElements || len(batch.Unknown) > maxChangeBatchElements {
		return nil, fmt.Errorf("change batch exceeds CBOR array limit")
	}
	data, err := changeBatchEnc.Marshal(batch)
	if err != nil {
		return nil, fmt.Errorf("encode change batch: %w", err)
	}
	if len(data) > MaxChangeBatchBytes {
		return nil, fmt.Errorf("change batch exceeds byte limit")
	}
	return data, nil

}

// changeBatchHeadSize returns the canonical size of a CBOR unsigned
// value or definite-length container header.
func changeBatchHeadSize(n uint64) uint64 {
	switch {
	case n < 24:
		return 1
	case n <= math.MaxUint8:
		return 2
	case n <= math.MaxUint16:
		return 3
	case n <= math.MaxUint32:
		return 5
	default:
		return 9
	}
}

// changeBatchWireSize counts the exact fixed schema, not any row field
// contents. Use the same array/byte bounds as EncodeChangeBatch; stop
// before accumulating more than the public byte ceiling. A too-small
// destination must remain untouched, including its request header.
func changeBatchWireSize(b ChangeBatch) (int, error) {
	if len(b.Rows) > maxChangeBatchElements || len(b.Unknown) > maxChangeBatchElements {
		return 0, fmt.Errorf("change batch exceeds CBOR array limit")
	}
	head := changeBatchHeadSize
	// Map + encoded keys + More boolean, then the exact value headers.
	n := uint64(1 + len("\x62to\x64from\x64more\x64rows\x65epoch\x65mapID\x67unknown") + 1)
	n += head(b.To) + head(b.From) + head(b.Epoch) + head(uint64(b.MapID))
	if b.WriterFamilies != 0 {
		n += uint64(1+len("writer")) + head(uint64(b.WriterFamilies))
	}
	n += head(uint64(len(b.Rows))) + head(uint64(len(b.Unknown)))
	for _, row := range b.Rows {
		if row.Values != nil {
			return 0, fmt.Errorf("change batch: typed values require the in-process transport")
		}
		if len(row.Fields) > MaxChangeBatchBytes {
			return 0, fmt.Errorf("change batch exceeds byte limit")
		}
		n += uint64(1 + len("\x62id\x65facet\x66fields\x68families\x69tombstone") + 1)
		n += head(row.ID) + head(uint64(row.Facet)) + head(uint64(row.Families))
		n += head(uint64(len(row.Fields))) + uint64(len(row.Fields))
		if n > MaxChangeBatchBytes {
			return 0, fmt.Errorf("change batch exceeds byte limit")
		}

	}
	for _, unknown := range b.Unknown {
		n += head(uint64(unknown))
	}
	if n > MaxChangeBatchBytes {
		return 0, fmt.Errorf("change batch exceeds byte limit")
	}
	return int(n), nil
}

// EncodeChangeBatchInto encodes the very same deterministic CBOR directly
// into caller-owned, synchronous storage. It does not retain dst. If dst
// is too short, return the exact required byte length with an error,
// without modifying any destination bytes. The original codec remains
// the sole encoder; counting opaque byte lengths is not another Native read.
func EncodeChangeBatchInto(dst []byte, batch ChangeBatch) (int, error) {
	n, err := changeBatchWireSize(batch)
	if err != nil {
		return 0, err
	}
	if n > len(dst) {
		return n, fmt.Errorf("observation query: reply exceeds buffer capacity")
	}
	// Restrict capacity to the preflight size even if the caller has a
	// larger backing buffer. MarshalToBuffer writes into AvailableBuffer
	// directly, avoiding Marshal's detached copy and the copy into dst.
	buf := bytes.NewBuffer(dst[:0:n])
	if err := changeBatchEnc.MarshalToBuffer(batch, buf); err != nil {
		return 0, fmt.Errorf("encode change batch: %w", err)
	}
	if buf.Len() != n || &buf.Bytes()[0] != &dst[0] {
		return 0, fmt.Errorf("change batch canonical size mismatch")
	}
	return n, nil
}

// DecodeChangeBatch decodes one complete CBOR batch. It checks the wire
// structure only; epoch/cursor continuity, family definitions, and the
// interpretation of Unknown belong to the consumer.
func DecodeChangeBatch(data []byte) (ChangeBatch, error) {
	if len(data) > MaxChangeBatchBytes {
		return ChangeBatch{}, fmt.Errorf("change batch exceeds byte limit")
	}
	var batch *ChangeBatch
	if err := changeBatchDec.Unmarshal(data, &batch); err != nil {
		return ChangeBatch{}, fmt.Errorf("decode change batch: %w", err)
	}
	if batch == nil {
		return ChangeBatch{}, fmt.Errorf("decode change batch: expected a batch")
	}
	return *batch, nil
}
