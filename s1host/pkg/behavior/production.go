// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// RecipeInput is one ingredient a recipe takes: Qty the least a stack must
// hold, Max (when above 0) the most taken from one stack, Kinds every item
// kind that may serve (the alternatives). StuffMask is item.StuffCategory
// (wood=1, metal=2, stone=4, fabric=8, leather=16).
type RecipeInput struct {
	Qty, Max  int
	StuffMask uint8
	Kinds     []RecipeKind
}

// RecipeKind identifies one admissible ingredient by its native key; Label
// is its display name. Nutrition and MassGrams describe one item.
type RecipeKind struct {
	Kind, Label          string
	Nutrition, MassGrams int
}

// WeaponProfile is a weapon's native numbers: Damage and ArmorPen (permille)
// per hit, Warmup and Cooldown in ticks, Burst shots per pull, Range in
// tiles, Accuracy in permille at 3, 12, 25 and 40 tiles (zero for melee and
// explosives), Blast "bomb", "flame" or "EMP" for an explosive with its
// BlastRadius in tenths of a tile.
type WeaponProfile struct {
	Name             string
	Damage, ArmorPen int
	Warmup, Cooldown int
	Burst, Range     int
	BurstTicks       int // ticks between the shots of a burst
	Accuracy         [4]int
	Melee            bool
	Blast            string
	BlastRadius      int
	MinRange         int
	SingleUse        bool
}

// ApparelProfile describes a garment kind: the body Slot ("body", "head",
// "legs", "belt", "shirt", ...), its Cold and Heat insulation (as the native
// weather rules count them) and the hit points MaxHP it has when new.
type ApparelProfile struct {
	Slot       string
	Cold, Heat int
	MaxHP      int
}

// RecipeProduct is what a recipe's output is, beyond its kind: the apparel
// profile of a garment or the weapon profile of a weapon (nil otherwise).
type RecipeProduct struct {
	Apparel *ApparelProfile
	Weapon  *WeaponProfile
}

// ItemCondition is a made item's (or food's) condition: HP of MaxHP, its
// Quality ("awful".."legendary", "" for none), its material Stuff ("" for
// none) and whether apparel is Tainted (worn by someone who died in it).
type ItemCondition struct {
	HP, MaxHP       int
	Quality         string
	Stuff           string
	Tainted         bool
	Ratty, Tattered bool
}

// WornApparel is one garment a colonist wears over everyday clothes, with
// its condition; Forced: the player chose it (it is kept until another
// garment is ordered for the slot).
type WornApparel struct {
	Kind, Stuff, Quality string
	HP, MaxHP            int
	Tainted, Forced      bool
}

// RefillDemand is one building that asks haulers to bring it something:
// Kind "fuel" (Have and Capacity in ticks of burning, Below the level under
// which haulers come) or "feed" (a trough: items). Wanted: the native rules
// would send a hauler now (below the threshold, automatic refuelling on,
// not hostile, not being deconstructed); Claimed: a pawn's job holds it.
// Fuels lists what may be brought, in the order haulers try, with each
// item's TicksPer (feed: 1) and Room the items that still fit.
type RefillDemand struct {
	Building        uint64
	Kind            string
	Have, Capacity  int
	Below           int
	Wanted, Claimed bool
	Fuels           []RefillFuel
}

// RefillFuel is one item kind a refill takes.
type RefillFuel struct {
	Kind     string
	TicksPer int
	Room     int
}

// InventoryRow is how many of one item kind lie on a map (loose or stored,
// not carried), with their total nutrition in native units.
type InventoryRow struct {
	Kind      string
	Count     int
	Nutrition int
}
