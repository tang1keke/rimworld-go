package main

import (
	"encoding/binary"
	"unsafe"
)

//go:wasmimport env context_batch
func contextBatch(ptr, cap uint32) int32

//go:wasmimport env query_batch
func queryBatch(ptr, cap uint32) int32

//go:wasmimport env emit_batch
func emitBatch(ptr, n uint32) int32

//go:wasmimport env event_batch
func eventBatch(ptr, cap uint32) int32

//go:wasmimport env state_read
func stateRead(ptr, cap uint32) int32

//go:wasmimport env state_write
func stateWrite(ptr, n uint32) int32

var (
	ctx      [128]byte
	query    [8192]byte
	emit     [512]byte
	events   [8192]byte
	state    [8]byte
	runs     uint32
	receipts uint32
	trapSink uint32
)

func main() {}

func ptr(b []byte) uint32    { return uint32(uintptr(unsafe.Pointer(&b[0]))) }
func le32(b []byte) uint32   { return binary.LittleEndian.Uint32(b) }
func w32(b []byte, n uint32) { binary.LittleEndian.PutUint32(b, n) }
func w64(b []byte, n uint64) { binary.LittleEndian.PutUint64(b, n) }

//go:wasmexport rgo_init
func rgoInit(version uint32) uint32 {
	if version != 1 {
		return 1
	}
	return 0
}

//go:wasmexport rgo_import
func rgoImport() uint32 {
	n := stateRead(ptr(state[:]), uint32(len(state)))
	if n < 0 || n > 8 {
		return 2
	}
	if n == 0 {
		runs, receipts = 0, 0
		return 0
	}
	if n != 8 {
		return 3
	}
	runs, receipts = le32(state[:4]), le32(state[4:8])
	return 0
}

//go:wasmexport rgo_export
func rgoExport() uint32 {
	w32(state[:4], runs)
	w32(state[4:8], receipts)
	if n := stateWrite(ptr(state[:]), 8); n != 8 {
		return 4
	}
	return 0
}

//go:wasmexport rgo_run
func rgoRun(tickLo, tickHi, kind, mapID, entityLo, entityHi uint32) uint32 {
	n := contextBatch(ptr(ctx[:]), uint32(len(ctx)))
	if n < 48 || ctx[0] != 'R' || ctx[1] != 'G' || ctx[2] != 'O' || ctx[3] != 'D' {
		return 5
	}
	if kind == 3 {
		w32(events[:4], 3)
		n = eventBatch(ptr(events[:]), uint32(len(events)))
		if n < 24 || le32(events[4:8]) != 3 {
			return 6
		}
		receipts += le32(events[8:12])
		return 0
	}
	if kind == 4 {
		if guestModCommand == 0 {
			return 10
		}
		w32(events[:4], 4)
		n = eventBatch(ptr(events[:]), uint32(len(events)))
		if n < 32 || events[0] != 'R' || events[1] != 'G' || events[2] != 'O' || events[3] != 'M' ||
			le32(events[4:8]) != 4 || le32(events[8:12]) != 77 ||
			le32(events[12:16]) != 5 || n != 37 {
			return 11
		}
		want := [5]byte{'b', 'i', 'n', 0, 255}
		for j := 0; j < 5; j++ {
			if events[32+j] != want[j] {
				return 12
			}
		}
		return emitOne(mapID)
	}
	if kind != 1 || le32(ctx[12:16]) == 3 || runs != 0 {
		return 0
	}
	if guestTrap != 0 {
		for i := uint32(0); i < 1<<23; i++ {
			trapSink = trapSink*1664525 + i + 1013904223
		}
		return 0
	}
	w32(query[:4], mapID)
	w32(query[4:8], 3)
	w32(query[8:12], 1)
	w32(query[16:20], 1)
	n = queryBatch(ptr(query[:]), uint32(len(query)))
	if n < 44 || query[0] != 'R' || query[1] != 'G' || query[2] != 'O' || query[3] != 'Q' ||
		le32(query[4:8]) != 3 || le32(query[8:12]) != 1 {
		return 7
	}
	return emitOne(mapID)
}

func emitOne(mapID uint32) uint32 {
	for i := range emit {
		emit[i] = 0
	}
	copy(emit[:4], "RGOC")
	w32(emit[4:8], 0xffffffff)
	w32(emit[8:12], 2)
	w32(emit[12:16], 1)
	w32(emit[16:20], 160)
	w32(emit[20:24], 192)
	w64(emit[32:40], uint64(guestRequest))
	w32(emit[32+40:32+44], guestKind)
	w32(emit[32+44:32+48], mapID)
	w64(emit[32+48:32+56], uint64(int64(guestX)))
	w64(emit[32+56:32+64], uint64(int64(guestY)))
	w64(emit[32+64:32+72], uint64(int64(guestX2)))
	w64(emit[32+72:32+80], uint64(int64(guestY2)))
	w64(emit[32+80:32+88], uint64(int64(guestCount)))
	emit[32+114] = byte(guestBuild)
	emit[32+123] = 4
	if len(guestName) > 0 {
		copy(emit[192:], guestName)
		w32(emit[32+128:32+132], 192)
		w32(emit[32+132:32+136], uint32(len(guestName)))
	}
	length := 192 + uint32(len(guestName))
	w32(emit[24:28], length)
	if n := emitBatch(ptr(emit[:]), length); n != 1 {
		return 8
	}
	runs++
	return 0
}
