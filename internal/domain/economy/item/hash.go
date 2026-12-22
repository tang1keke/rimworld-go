// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package item

import (
	"reflect"

	"rimworld-go/internal/domain/sim/statehash"
)

// hashOrder is the order the state hash reads a stack's fields in, from
// before Carcass was a group. It is frozen: moving a name moves every hash.
// A field missing here is read after these, and only when it is not zero.
var hashOrder = [...]string{
	"Kind", "Qty", "X", "Y", "Carrier", "Rot", "Dried", "Of", "DiedAt",
	"Animal", "Yield", "Hatch", "Tame", "Forbidden", "Unclaimed",
	"HaulMarked", "Poison", "Quality", "Wear", "Stuff", "Ingredients",
	"IngredientSpecies", "Building", "MaterialBasis", "Book",
}

var hashKept, hashAdded = statehash.FlatFields[Stack](hashOrder[:])

// HashFields makes Stack hash as one flat struct (statehash.Flat).
func (Stack) HashFields() (kept, added []reflect.StructField) { return hashKept, hashAdded }
