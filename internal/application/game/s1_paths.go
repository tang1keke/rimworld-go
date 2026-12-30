// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

// S1MapRoofVer is the counter that advances whenever any tile's roofed state on
// v changes.
func S1MapRoofVer(v *mapState) uint64 { return v.roofx.ver }
