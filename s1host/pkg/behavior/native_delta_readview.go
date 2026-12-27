// SPDX-License-Identifier: GPL-3.0-only

package behavior

// NativeFireCell is the original 94 row, keyed by Y*Width+X+1.
type NativeFireCell struct {
	X, Y, Size int
	InHome     bool
}

// NativeMaskChunk uses the original writer's 32x32 chunk index plus one.
// Width/Height are the clipped extent, X/Y the cell origin. Snow and
// SnowClear nil mean the original plane is absent. Home always exists.
type NativeMaskChunk struct {
	ID                    uint64
	X, Y, Width, Height   int
	Snow, SnowClear, Home []uint8
}

// NativeTacticalCellChunk is a clipped original 95 plane fragment.
type NativeTacticalCellChunk struct {
	ID                  uint64
	X, Y, Width, Height int
	Cells               TacticalCellPlanes
}
