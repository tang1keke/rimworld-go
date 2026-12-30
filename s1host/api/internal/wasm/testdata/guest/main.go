// TinyGo smoke fixture: native bulk query, atomic command, canonical state.
package main

import "unsafe"

//go:wasmimport env context_batch
func contextBatch(ptr, capacity uint32) int32

//go:wasmimport env query_batch
func queryBatch(ptr, capacity uint32) int32

//go:wasmimport env emit_batch
func emitBatch(ptr, length uint32) int32

//go:wasmimport env event_batch
func eventBatch(ptr, capacity uint32) int32

//go:wasmimport env state_read
func stateRead(ptr, capacity uint32) int32

//go:wasmimport env state_write
func stateWrite(ptr, length uint32) int32

var ctxbuf [256]byte
var buf [65536]byte
var state [4]byte

func ptr(b []byte) uint32 { return uint32(uintptr(unsafe.Pointer(&b[0]))) }
func u32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}
func get32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
func get64(b []byte) uint64  { return uint64(get32(b)) | uint64(get32(b[4:]))<<32 }
func u64(b []byte, v uint64) { u32(b, uint32(v)); u32(b[4:], uint32(v>>32)) }
func main()                  {}
func spins() {
	for {
		state[0]++
	}
}
func stops() {}

var callbacks = []func(){spins, stops}

//go:wasmexport rgo_init
func rgoInit(abi uint32) uint32 {
	if abi != 1 {
		return 3
	}
	return 0
}

//go:wasmexport rgo_export
func rgoExport() uint32 {
	if stateWrite(ptr(state[:]), 4) != 4 {
		return 2
	}
	return 0
}

//go:wasmexport rgo_import
func rgoImport() uint32 {
	for i := range state {
		state[i] = 0
	}
	n := stateRead(ptr(state[:]), 4)
	if n != 0 && n != 4 {
		return 2
	}
	return 0
}

//go:wasmexport rgo_run
func rgoRun(lo, hi, mode, mapID, entLo, entHi uint32) uint32 {
	_ = hi
	_ = entHi
	if contextBatch(ptr(ctxbuf[:]), uint32(len(ctxbuf))) < 48 || string(ctxbuf[:4]) != "RGOD" {
		return 9
	}
	// Restored cadences are rebuild notifications, not duplicate decisions.
	if mode == 1 && get32(ctxbuf[12:16]) == 3 {
		return 0
	}
	if lo == 9993 {
		return 0
	} // early branch still consumes fuel
	if lo == 9994 {
		for i := uint32(0); ; i++ {
			for j := uint32(0); j < 5; j++ {
				state[0] += byte(i + j)
			}
		}
	}
	if lo == 9987 {
		callbacks[int(state[0]&1)]()
		return 0
	} // indirect function table
	if lo == 9989 {
		if queryBatch(0xffffff00, 1024) >= 0 {
			return 14
		}
		return 0
	} // illegal memory pointer
	if lo == 9999 {
		for {
		}
	}
	if mode == 3 {
		if eventBatch(ptr(buf[:]), uint32(len(buf))) < 16 {
			return 4
		}
		return 0
	}
	if mode != 1 && mode != 2 {
		return 5
	}
	if lo == 9985 {
		u32(buf[:4], 2)
	} else {
		u32(buf[:4], mapID)
	}
	n := queryBatch(ptr(buf[:]), uint32(len(buf)))
	if n < 40 || string(buf[:4]) != "RGOQ" {
		return 6
	}
	if get32(buf[20:24]) == 0 {
		// A valid, empty site has no pawns; there is nothing to command.
		return 0
	}
	id := get64(buf[40:48])
	// 128 commands through one call, with a malicious final record in the
	// rejection variant. A failed batch must not stage its first 127 rows.
	if mode == 1 && (lo == 9992 || lo == 9991) {
		if get32(buf[20:24]) < 128 {
			return 12
		}
		var ids [128]uint64
		for i := range ids {
			ids[i] = get64(buf[40+i*192:])
		}
		copy(buf[:4], []byte("RGOC"))
		u32(buf[4:8], 128)
		for i := range ids {
			r := buf[8+i*64 : 8+(i+1)*64]
			for j := range r {
				r[j] = 0
			}
			u64(r[0:8], uint64(lo)+1+uint64(i))
			u64(r[8:16], ids[i])
			u32(r[24:28], 20)
			u32(r[28:32], mapID)
			if lo == 9986 {
				u32(r[28:32], 2)
			}
			u32(r[32:36], 1)
			u32(r[36:40], 1)
			if lo == 9991 && i == 127 {
				u32(r[24:28], 250)
			}
		}
		if emitBatch(ptr(buf[:8+128*64]), 8+128*64) != 128 {
			return 13
		}
		u32(state[:], get32(state[:])+1)
		return 0
	}
	if mode == 1 || mode == 2 && (lo == 5 || lo == 20005) {
		copy(buf[:4], []byte("RGOC"))
		u32(buf[4:8], 1)
		r := buf[8:72]
		for i := range r {
			r[i] = 0
		}
		u64(r[0:8], uint64(lo)+1)
		if entLo != 0 {
			id = uint64(entLo)
		}
		u64(r[8:16], id)
		u32(r[24:28], 20) // native command.SetWorkPriority
		u32(r[28:32], mapID)
		if lo == 9986 {
			u32(r[28:32], 2)
		}
		u32(r[32:36], 1) // native WorkHaul
		u32(r[36:40], 1) // priority 1
		if lo == 9996 {
			u32(r[24:28], 250)
		} // unsupported command kind
		if lo == 9997 {
			u32(r[24:28], 10)
		} // DraftPawn, no tactical grant
		if emitBatch(ptr(buf[:72]), 72) != 1 {
			return 8
		}
		if lo == 9998 || mode == 2 && (lo == 5 || lo == 20005) {
			for {
			}
		}
	}
	u32(state[:], get32(state[:])+1)
	return 0
}
