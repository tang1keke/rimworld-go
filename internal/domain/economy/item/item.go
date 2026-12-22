// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package item is ground (and carried) resource stacks.
package item

import (
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
)

// Kind is a stack category.
type Kind uint8

const (
	Food Kind = iota // legacy survival ration: loads as SurvivalMeal (ConvertLegacy, FOOD-4); never spawned
	Wood
	Stone    // stone blocks
	Berries  // raw, foraged
	Potatoes // raw, farmed
	Meat     // raw, hunted
	Meal     // cooked
	Club     // melee weapon
	Rifle    // ranged weapon
	// Corpses are butchered into meat at a butcher table.
	CorpseDustbuck
	CorpseRidgewolf
	// More farmed produce (raw).
	Corn
	Wheat
	Beans
	Lettuce
	Radishes
	Pumpkins
	// Leather comes from butchering; tailors make clothes from it.
	Leather
	// Clothes (apparel) are worn: see Slot and Insulation.
	Parka
	Tuque
	Duster
	// HerbalMedicine is dried healroot: doctors tend wounds with it.
	HerbalMedicine
	// Knife (stone) and Spear (wood) are melee weapons (SIM-015).
	Knife
	Spear
	// CorpseHuman is a dead colonist or raider (Stack.Of names who);
	// Bones are what a corpse rots down to (SIM-017).
	CorpseHuman
	Bones
	// CorpseAnimal is any animal's carcass (Stack.Animal names the
	// species, SIM-019); CorpseDustbuck and CorpseRidgewolf are legacy.
	CorpseAnimal
	// Cloth is picked from cotton; Straw comes with the wheat harvest (SIM-021).
	Cloth
	Straw
	// Carpets are crafted, then installed at an entrance: stepping on one
	// wipes off part of the dirt a colonist tracks in (filth.Catch).
	CarpetStraw
	CarpetCloth
	CarpetLeather
	CarpetWood
	// Animal products (SIM-026): milk and eggs are food, wool is a
	// textile, ember oil burns in a campfire. A FertileEgg hatches
	// (Stack.Animal names the species, Stack.Hatch its progress).
	Milk
	Wool
	Egg
	FertileEgg
	EmberOil
	WoolParka
	CarpetWool
	// Stone (SIM-029): mining drops a chunk of the rock's stone; a
	// stonecutter cuts chunks into blocks, the building material. The
	// legacy Stone kind above is migrated to GraniteBlocks on load.
	SandstoneChunk
	GraniteChunk
	LimestoneChunk
	SlateChunk
	MarbleChunk
	SandstoneBlocks
	GraniteBlocks
	LimestoneBlocks
	SlateBlocks
	MarbleBlocks
	// Metals are mined from ore veins; steel is also a building material.
	Steel
	Silver
	Gold
	// Components are salvaged or fabricated parts for advanced builds;
	// industrial medicine is refined from herbal (NG-1 §4.8).
	Components
	IndustrialMedicine
	// Social and host systems (ENG-003, append only, saved): drugs, their
	// crops' harvests and the simple prosthetics. Brewgrain is a raw food;
	// ashleaf is not food.
	Beer
	AshleafTea
	SparkTablet
	Brewgrain
	AshleafLeaf
	PegLeg
	ProstheticLeg
	ProstheticArm
	WoodenHand
	Denture
	HearingTrumpet
	// SIM-049: a foot for a lost foot, and two cosmetic face pieces.
	ProstheticFoot
	GlassEye
	WoodenNose
	// MED-05 (append only, saved): the nanomed kit (the best medicine;
	// never crafted, only found or traded), the servo tier of implants,
	// the valve heart, and natural organs (harvested in MED-06).
	NanomedKit
	ServoArm
	ServoLeg
	OpticImplant
	CochlearImplant
	SpinalBrace
	PumpHeart
	SynthStomach
	ValveHeart
	Kidney
	Lung
	Heart
	Liver
	// MED-07 (append only, saved): the medical drugs, a painkiller and a
	// prophylactic against plague, malaria and sleeping sickness.
	NumbrootTincture
	ProphylTablet
	// DEF-2 (append only, saved): the vanilla weapon catalogue (wiki:
	// Weapons) — medieval blades, bows and the pila, firearms, grenades
	// (one stack is the weapon) and launchers — and the armor (wiki: Armor).
	Mace
	Gladius
	Longsword
	ShortBow
	RecurveBow
	Greatbow
	Pila
	Revolver
	Autopistol
	MachinePistol
	AssaultRifle
	SniperRifle
	PumpShotgun
	ChainShotgun
	HeavySMG
	LMG
	Minigun
	FragGrenades
	MolotovCocktails
	EMPGrenades
	IncendiaryLauncher
	EMPLauncher
	FlakVest
	FlakPants
	FlakJacket
	PlateArmor
	MarineArmor
	MarineHelmet
	SimpleHelmet
	AdvancedHelmet
	// DEF-3 (append only, saved): mortar shells, loaded into a mortar and
	// buried in charges. "mortar shells" are the high-explosive ones.
	// wiki: High-explosive shell, Incendiary shell, EMP shell, Smoke shell
	MortarShells
	IncendiaryShells
	EMPShells
	SmokeShells
	// Wave E contract (append only, saved): PRD-4's recipe catalogue.
	// ENG-003: wiki numbers; the wiki's invented drug and reagent names are
	// replaced by our own (ash flake for flake, silverdust for yayo,
	// battle tonic for go-juice, reagent for neutroamine). Fuel and brewing
	// (chemfuel, wort), the meal tiers and kibble (animal feed), the hard
	// drugs, the high-tech materials and the mortar's reinforced barrel.
	Chemfuel
	Wort
	FineMeal
	LavishMeal
	Pemmican
	SurvivalMeal
	Kibble
	AshFlake
	Silverdust
	BattleTonic
	Reagent
	AdvancedComponents
	Uranium
	Plasteel
	ReinforcedBarrel
	// STO/CBT contract (append only, saved; never spawned until STO-2 and
	// CBT-3 use them). wiki: Nutrient paste meal, Smokepop pack, Shield
	// belt, Doomsday rocket launcher, Triple rocket launcher, Smoke
	// launcher, Charge rifle, Charge lance, Ikwa. The single-use rocket
	// launcher is named plainly. The launchers, rifles and the ikwa are
	// filed as weapons but IsWeapon (equipping, held sprites) waits for
	// CBT-3's weapon defs and art; the two belts wait for its belt layer.
	NutrientPasteMeal
	SmokepopPack
	ShieldBelt
	RocketLauncher
	TripleRocketLauncher
	SmokeLauncher
	ChargeRifle
	ChargeLance
	Ikwa
	// FOOD-0 contract (append only, saved; never spawned until FOOD-2 and
	// FOOD-3 grow and butcher them). wiki: Rice, Strawberry, Hay, Hops,
	// Human meat, Insect meat, Agave. Raw foods on the current nutrition
	// scale (FOOD-1 moves every raw food to the wiki's 0.05); hay is
	// animal feed (eaten last, never cooked: not Raw, like kibble) and
	// hops are a brewing material, not food.
	Rice
	Strawberries
	Hay
	Hops
	HumanMeat
	InsectMeat
	AgaveFruit
	// TEMP-0 contract, worn since TEMP-4 (append only, saved). wiki:
	// Apparel. The layered core clothing: two shirts and pants on the
	// skin, a jacket over them, two hats and the tribal one-piece that
	// covers torso and legs on the skin.
	TShirt
	ButtonDownShirt
	Pants
	Jacket
	CowboyHat
	BowlerHat
	Tribalwear
	// AX-0 contract (append only, saved; never spawned until its owner
	// uses it, ENG-003 wiki numbers, original names). MinifiedBuilding
	// (A1, wiki: Minified thing) is an uninstalled building packed to be
	// hauled, traded and reinstalled: Stack.Building is its construction
	// kind, Stack.Stuff and Quality its material and quality, Wear its lost
	// hit points. AntimatterWarhead (A5, wiki: Antigrain warhead) is the
	// warhead charge's load; FoamShells (A5, wiki: Firefoam shell) the
	// foam charge's and a mortar's. Novel, Textbook and Schematic (A7,
	// wiki: Books) are books, one per stack with a quality. Jade (A2/A4/A9,
	// wiki: Jade) is a stone-like precious material (no stuff row until A2
	// adds the jade wall). MindCore (A8, wiki: Persona core) is the ship
	// computer core's mind, found or traded, never made.
	MinifiedBuilding
	AntimatterWarhead
	FoamShells
	Novel
	Textbook
	Schematic
	Jade
	MindCore
	// Fish (FISH-*, append only, saved) is netted from a fish tank: raw meat
	// in every way, by the same tables as Meat (nutrition, mass, rot, storage).
	Fish
	// MED-14 append-only items: attached implants and artificial part replacements.
	BlissCircuit
	NerveDampener
	AcidFailsafe
	ApexArm
	ApexLeg
	ApexEye
	ServoClaw
	ServoJaw
	SynthTongue
	AcousticImplant
	numKinds
)

// NumKinds is the bound of the stable, append-only item IDs.
const NumKinds = int(numKinds)

var kindNames = [numKinds]string{"food", "wood", "stone", "berries", "potatoes", "meat", "meal", "club", "rifle", "dustbuck corpse", "ridgewolf corpse",
	"corn", "wheat", "beans", "lettuce", "radishes", "pumpkins", "leather", "parka", "tuque", "duster", "herbal medicine",
	"knife", "spear", "human corpse", "bones", "animal corpse",
	"cloth", "straw", "straw carpet", "cloth carpet", "leather carpet", "wood carpet",
	"milk", "wool", "egg", "fertile egg", "ember oil", "wool parka", "wool carpet",
	"sandstone chunk", "granite chunk", "limestone chunk", "slate chunk", "marble chunk",
	"sandstone blocks", "granite blocks", "limestone blocks", "slate blocks", "marble blocks",
	"steel", "silver", "gold",
	"components", "industrial medicine",
	"beer", "ashleaf tea", "spark tablet", "brewgrain", "ashleaf",
	"peg leg", "prosthetic leg", "prosthetic arm", "wooden hand", "denture", "hearing trumpet",
	"prosthetic foot", "glass eye", "wooden nose",
	"nanomed kit", "servo arm", "servo leg", "optic implant", "cochlear implant", "spinal brace", "pump heart",
	"synth stomach", "valve heart", "kidney", "lung", "heart", "liver",
	"numbroot tincture", "prophyl tablet",
	"mace", "gladius", "longsword", "short bow", "recurve bow", "greatbow", "pila",
	"revolver", "autopistol", "machine pistol", "assault rifle", "sniper rifle", "pump shotgun", "chain shotgun",
	"heavy smg", "lmg", "minigun", "frag grenades", "molotov cocktails", "EMP grenades",
	"incendiary launcher", "emp launcher",
	"flak vest", "flak pants", "flak jacket", "plate armor", "marine armor", "marine helmet", "simple helmet", "advanced helmet",
	"mortar shells", "incendiary shells", "EMP shells", "smoke shells",
	"chemfuel", "wort", "fine meal", "lavish meal", "pemmican", "packaged survival meal", "kibble",
	"ash flake", "silverdust", "battle tonic", "reagent", "advanced components", "uranium", "plasteel", "reinforced barrel",
	"nutrient paste meal", "smokepop pack", "shield belt", "rocket launcher", "triple rocket launcher", "smoke launcher",
	"charge rifle", "charge lance", "ikwa",
	"rice", "strawberries", "hay", "hops", "human meat", "insect meat", "agave fruit",
	"t-shirt", "button-down shirt", "pants", "jacket", "cowboy hat", "bowler hat", "tribalwear",
	"crated building", "antimatter warhead", "foam shells", "novel", "textbook", "schematic", "jade", "mind core",
	"fish", "bliss circuit", "nerve dampener", "acid failsafe",
	"apex arm", "apex leg", "apex eye", "servo claw", "servo jaw", "synth tongue", "acoustic implant"}

// IsWeapon reports whether k can be equipped.
func (k Kind) IsWeapon() bool {
	return k == Club || k == Rifle || k == Knife || k == Spear || k >= Mace && k <= EMPLauncher || k.IsContractWeapon()
}

// IsArmor reports apparel whose job is protection (DEF-2: flak, plate,
// marine armor and helmets; armor.Apparel has the ratings).
func (k Kind) IsArmor() bool { return k >= FlakVest && k <= AdvancedHelmet }

// IsContractWeapon reports a weapon kind of the STO/CBT contract
// (rocket launchers to the ikwa), equippable since CBT-3.
func (k Kind) IsContractWeapon() bool { return k >= RocketLauncher && k <= Ikwa }

// IsBelt reports belt-layer apparel (the shield belt and the smokepop
// pack), worn in the Belt slot since CBT-3.
func (k Kind) IsBelt() bool { return k == SmokepopPack || k == ShieldBelt }

// IsBook reports a book (AX-0 contract, A7): a novel, textbook or
// schematic.
func (k Kind) IsBook() bool { return k >= Novel && k <= Schematic }

// IsShell reports a mortar shell (DEF-3; AX-5 foam shell and antimatter
// warhead).
func (k Kind) IsShell() bool {
	switch k {
	case MortarShells, IncendiaryShells, EMPShells, SmokeShells, FoamShells, AntimatterWarhead: // AX-5: an explicit set, not a range
		return true
	}
	return false
}

// IsCorpse reports an animal carcass.
func (k Kind) IsCorpse() bool {
	return k == CorpseAnimal || k == CorpseDustbuck || k == CorpseRidgewolf || k == CorpseHuman
}

// nutrition is hunger restored per unit eaten, on the wiki's scale
// (FOOD-1; needs.Full = 10000 is a full adult bar, 1.0 nutrition). wiki:
// Nutrition, Meals: every raw food (crops, berries, meat, milk, hay) is
// 0.05 a unit; simple, fine, survival and paste meals 0.9, lavish 1.0;
// pemmican and kibble 0.05; an egg 0.25 (a chicken's: the species' egg
// is animal.StackNutrition). The legacy ration is a survival meal.
var nutrition = [numKinds]int{Food: 9000, Berries: 500, Meat: 500, Meal: 9000,
	Potatoes: 500, Corn: 500, Wheat: 500, Beans: 500, Lettuce: 500, Radishes: 500, Pumpkins: 500,
	Milk: 500, Egg: 2500, Brewgrain: 500,
	FineMeal: 9000, LavishMeal: 10000, SurvivalMeal: 9000, Pemmican: 500, Kibble: 500, NutrientPasteMeal: 9000,
	Rice: 500, Strawberries: 500, AgaveFruit: 500, HumanMeat: 500, InsectMeat: 500, Hay: 500,
	Fish:       500,
	FertileEgg: 2500} // FOOD-3: a fertilized egg is edible (wiki: Eggs; by species: animal.StackNutrition)

// MaxEatAtOnce is how many units of k a pawn eats in one sitting: one
// meal, ration or paste meal, up to 20 of anything else (original
// tuning: the wiki publishes no per-food cap).
func (k Kind) MaxEatAtOnce() int {
	if k.Nutrition() >= 9000 {
		return 1
	}
	return 20
}

// preference ranks food choice: higher is eaten first.
// Raw grain, dry beans and raw potatoes are edible but unappealing.
var preference = [numKinds]int{Meal: 4, Food: 3, Berries: 2, Corn: 2, Lettuce: 2, Radishes: 2, Pumpkins: 2,
	Potatoes: 1, Beans: 1, Wheat: 1, Meat: 1, Milk: 2, Egg: 1, Brewgrain: 1,
	// Wave E: the better the meal the sooner it is eaten; kibble (animal
	// feed) is left to PRD-4.
	LavishMeal: 6, FineMeal: 5, SurvivalMeal: 4, Pemmican: 3,
	NutrientPasteMeal: 3, // wiki: awful, below the simple meal, above raw food
	// FOOD-0: hay and human meat rank with kibble, last (wiki: desperate
	// only); FOOD-4's food policies refine the choice.
	Rice: 1, Strawberries: 2, AgaveFruit: 2, InsectMeat: 1, Fish: 1}

// Nutrition is the hunger restored by eating one unit of k (0 if inedible).
func (k Kind) Nutrition() int {
	if k >= numKinds {
		return 0
	}
	return nutrition[k]
}

// Preference ranks edible kinds; higher is chosen first.
func (k Kind) Preference() int {
	if k >= numKinds {
		return 0
	}
	return preference[k]
}

// Raw reports uncooked food (eating it is unpleasant): not a meal,
// pemmican, kibble or hay.
func (k Kind) Raw() bool {
	return k.IsFood() && k != Food && k != Meal && k != NutrientPasteMeal && (k < FineMeal || k > Kibble) && k != Hay
}

// RawPenaltyFree reports raw food eaten without the raw-food thought
// (wiki: Raw food: milk, berries and strawberries are exempt). FOOD-4
// applies it; nothing reads it before.
func (k Kind) RawPenaltyFree() bool { return k == Berries || k == Strawberries || k == Milk }

// IsMeat reports raw meat of any origin (FOOD-0; FOOD-3 tags meat stacks
// with their species).
func (k Kind) IsMeat() bool { return k == Meat || k == HumanMeat || k == InsectMeat || k == Fish }

// Foods lists every edible kind.
func Foods() []Kind {
	return []Kind{Food, Berries, Potatoes, Corn, Wheat, Beans, Lettuce, Radishes, Pumpkins, Meat, Meal, Milk, Egg, Brewgrain,
		FineMeal, LavishMeal, Pemmican, SurvivalMeal, Kibble, NutrientPasteMeal,
		Rice, Strawberries, AgaveFruit, HumanMeat, InsectMeat, Hay, FertileEgg, Fish}
}

// IsDrug reports a drug: taken for its effect, not its nutrition (ENG-003).
// MED-07 adds the medical drugs (numbroot tincture, prophyl tablet);
// wave E the hard drugs (ash flake, silverdust, battle tonic).
func (k Kind) IsDrug() bool {
	return k == Beer || k == AshleafTea || k == SparkTablet || k == NumbrootTincture || k == ProphylTablet ||
		k >= AshFlake && k <= BattleTonic
}

// IsReplacement reports an artificial part that replaces natural tissue.
func (k Kind) IsReplacement() bool {
	return k >= PegLeg && k <= HearingTrumpet || k >= ProstheticFoot && k <= WoodenNose || k >= ServoArm && k <= ValveHeart ||
		k >= ApexArm && k <= AcousticImplant
}

// IsAddedImplant reports a device attached to an existing body part.
func (k Kind) IsAddedImplant() bool { return k >= BlissCircuit && k <= AcidFailsafe }

// IsImplant includes both replacement parts and additive devices.
func (k Kind) IsImplant() bool { return k.IsReplacement() || k.IsAddedImplant() }

// ImplantKinds returns all body part replacements and attached implants.
func ImplantKinds() []Kind {
	var out []Kind
	for k := Kind(1); k != 0; k++ {
		if k.IsImplant() {
			out = append(out, k)
		}
	}
	return out
}

// IsOrgan reports a natural organ, harvested from one body and installed
// in another (MED-05; the operations come with MED-06).
func (k Kind) IsOrgan() bool { return k >= Kidney && k <= Liver }

// IsMedicine reports a medicine doctors tend with: herbal, industrial
// or the nanomed kit (MED-05).
func (k Kind) IsMedicine() bool {
	return k == HerbalMedicine || k == IndustrialMedicine || k == NanomedKit
}

func (k Kind) String() string {
	if k >= numKinds {
		return "unknown"
	}
	return kindNames[k]
}

// ParseKind returns the kind for a name.
func ParseKind(name string) (Kind, bool) {
	for i, n := range kindNames {
		if n == name {
			return Kind(i), true
		}
	}
	return 0, false
}

// IsFood reports whether k can be eaten.
func (k Kind) IsFood() bool { return k.Nutrition() > 0 }

// Slot is where a piece of apparel is worn. An outfit (game/craft
// Outfit.On, indexed by Slot) holds one garment per slot, and its Forced
// bits are one per slot, so the values are saved: append only.
//
// Layers (TEMP-4). wiki: Apparel (layers Skin, Middle, Outer, Belt,
// Headgear). A slot is a layer on a body region, matching the plies of
// armor.Apparel, so two garments conflict only on the same layer with
// overlapping coverage (Occupies):
//   - SkinTorso: T-shirt, button-down shirt, tribalwear (a one-piece
//     that also Occupies SkinLegs).
//   - SkinLegs: pants.
//   - Middle (torso): the flak vest.
//   - Legs (middle, legs): flak pants, over pants.
//   - Body, the Outer layer: parka, wool parka, duster, jacket (wiki:
//     outer, between a duster and a parka), flak jacket; plate and
//     marine armor (a shell: also Occupies Middle and Legs).
//   - Head: tuque, cowboy hat, bowler hat, helmets.
//   - Belt: the shield belt and the smokepop pack.
//
// craft.Slots is NumSlots (8). OutfitSave.On is a slice, so an older
// save's five entries copy into the first five slots; ImportOutfits moves
// a saved flak vest from Body to Middle.
type Slot uint8

const (
	NoSlot Slot = iota
	Body        // the Outer layer: parka, duster, jacket
	Head
	Legs // DEF-2: flak pants (middle ply on the legs)
	Belt // CBT-3: the shield belt and the smokepop pack
	// TEMP-0 contract, worn since TEMP-4 (append only).
	SkinTorso
	SkinLegs
	Middle
	// NumSlots counts the slots, NoSlot included (keep last).
	NumSlots
)

// Outer is the outer layer: the Body slot under its layer name (TEMP-0).
const Outer = Body

func (s Slot) String() string {
	switch s {
	case Body:
		return "body"
	case Head:
		return "head"
	case Legs:
		return "legs"
	case Belt:
		return "belt"
	case SkinTorso:
		return "shirt"
	case SkinLegs:
		return "pants"
	case Middle:
		return "middle"
	}
	return ""
}

// SlotSet is a set of slots, a bit per Slot (as craft.Outfit.Forced).
type SlotSet uint8

// Has reports slot s in ss.
func (ss SlotSet) Has(s Slot) bool { return s < NumSlots && ss&(1<<s) != 0 }

// Occupies is every slot apparel k takes: its own Slot and the slots a
// one-piece (tribalwear) or a shell (plate and marine armor) also blocks.
// 0 for anything that is not apparel.
func (k Kind) Occupies() SlotSet {
	if s := k.Slot(); s != NoSlot {
		return 1<<s | apparel[k].also
	}
	return 0
}

// Cover is the body regions a garment covers, a bit each (wiki: Apparel,
// body part groups; the Naked thought reads torso and legs).
type Cover uint8

const (
	CoverTorso Cover = 1 << iota
	CoverLegs
	CoverHead
)

// Covers is the body regions apparel k covers (0: not apparel).
func (k Kind) Covers() Cover {
	if k >= numKinds {
		return 0
	}
	return apparel[k].covers
}

// The slot sets one-pieces and shells block besides their own.
const (
	alsoSkinLegs = SlotSet(1 << SkinLegs)
	alsoShell    = SlotSet(1<<Middle | 1<<Legs)
	torsoLegs    = CoverTorso | CoverLegs
)

// apparel: slot, the other slots it blocks, the regions it covers, and
// cold and heat insulation. wiki: Apparel, Temperature: a garment made
// from a material (MadeFrom) carries its apparel factors, percent of the
// material's insulation (parka 200/0, duster 60/85, tuque 50/0, jacket
// 80/30, button-down 26/10, T-shirt 22/10, pants 20/8, tribalwear 55/55,
// cowboy hat 10/50, bowler hat 10/40, simple helmet 15/0; plate armor
// none; the advanced helmet, which the wiki does not give, the simple
// helmet's); any other carries fixed tenths of a degree C (flak and marine
// armor per the wiki). Cold insulation lowers the bottom of the wearer's
// comfortable range, heat insulation raises the top. The wool parka is
// our own garment, a parka knitted from sheep wool: the parka's factors
// of wool's 26/10, fixed.
var apparel = [numKinds]struct {
	slot       Slot
	also       SlotSet
	covers     Cover
	cold, heat int
}{
	Parka:     {slot: Body, covers: CoverTorso, cold: 200, heat: 0},
	Tuque:     {slot: Head, covers: CoverHead, cold: 50, heat: 0},
	Duster:    {slot: Body, covers: torsoLegs, cold: 60, heat: 85},
	WoolParka: {slot: Body, covers: CoverTorso, cold: 520, heat: 0},
	// DEF-2 armor, wiki insulation (fixed, Normal quality).
	FlakVest: {slot: Middle, covers: CoverTorso, cold: 10}, FlakPants: {slot: Legs, covers: CoverLegs, cold: 35, heat: 10},
	FlakJacket: {slot: Body, covers: CoverTorso, cold: 144, heat: 30},
	PlateArmor: {slot: Body, also: alsoShell, covers: torsoLegs}, MarineArmor: {slot: Body, also: alsoShell, covers: torsoLegs, cold: 680, heat: 100},
	MarineHelmet: {slot: Head, covers: CoverHead, cold: 40, heat: 20},
	SimpleHelmet: {slot: Head, covers: CoverHead, cold: 15}, AdvancedHelmet: {slot: Head, covers: CoverHead, cold: 15},
	// CBT-3 belts: no insulation, no cover.
	ShieldBelt: {slot: Belt}, SmokepopPack: {slot: Belt},
	// TEMP-4, the layered core clothing (wiki factors).
	TShirt:          {slot: SkinTorso, covers: CoverTorso, cold: 22, heat: 10},
	ButtonDownShirt: {slot: SkinTorso, covers: CoverTorso, cold: 26, heat: 10},
	Pants:           {slot: SkinLegs, covers: CoverLegs, cold: 20, heat: 8},
	Jacket:          {slot: Body, covers: CoverTorso, cold: 80, heat: 30},
	CowboyHat:       {slot: Head, covers: CoverHead, cold: 10, heat: 50},
	BowlerHat:       {slot: Head, covers: CoverHead, cold: 10, heat: 40},
	Tribalwear:      {slot: SkinTorso, also: alsoSkinLegs, covers: torsoLegs, cold: 55, heat: 55},
}

// IsApparel reports clothing that can be worn.
func (k Kind) IsApparel() bool { return k < numKinds && apparel[k].slot != NoSlot }

// Slot is where apparel k is worn (NoSlot for non-apparel).
func (k Kind) Slot() Slot {
	if k >= numKinds {
		return NoSlot
	}
	return apparel[k].slot
}

// Insulation is apparel k's cold and heat insulation (tenths of a degree)
// at Normal quality in its default material.
func (k Kind) Insulation() (cold, heat int) { return Insulation(k, 0, 0) }

// Apparel lists every wearable kind.
func Apparel() []Kind {
	return []Kind{Parka, Tuque, Duster, WoolParka,
		FlakVest, FlakPants, FlakJacket, PlateArmor, MarineArmor, MarineHelmet, SimpleHelmet, AdvancedHelmet,
		TShirt, ButtonDownShirt, Pants, Jacket, CowboyHat, BowlerHat, Tribalwear}
}

// IsStuff reports whether k is a building material.
func (k Kind) IsStuff() bool { return k == Wood || IsStoneBlocks(k) || k == Steel }

// IsCarpet reports a crafted carpet (installed as a carpet building).
func (k Kind) IsCarpet() bool { return k >= CarpetStraw && k <= CarpetWood || k == CarpetWool }

// Carpets lists every carpet kind, cheapest material first.
func Carpets() []Kind { return []Kind{CarpetStraw, CarpetWood, CarpetLeather, CarpetCloth, CarpetWool} }

// StackLimit is how many items of one kind share a tile.
const StackLimit = 1000

// CarryLimit is how many items a colonist hauls in one trip.
const CarryLimit = 100

// Carcass is what an animal corpse holds (FOOD-3): the body as it died and
// what has been eaten from it since. Zero for anything else.
type Carcass struct {
	// Yield (FOOD-3) is an animal corpse's butcher yield, permille of a
	// whole adult's carefully slaughtered body (animal.CorpseYieldOf: its
	// size at its age, the parts it still has, how it died); 0 means a
	// whole adult (older saves).
	Yield uint16
	// Eaten (FOOD-3) is the nutrition already eaten from an animal corpse
	// (animal.CarcassLeft); 0 is an untouched body, and any older save's.
	Eaten uint32
}

// Stack is a positive quantity of one kind at one location model.
//
// Saves from before Carcass hold its fields in the stack itself, and gob
// fills them in by matching each name to a promoted field here. So Carcass
// stays embedded by value and no field name repeats (TestStackKeepsFlatSavesReadable).
type Stack struct {
	Kind    Kind
	Qty     int
	X, Y    int
	Carrier entity.EntityID // 0 = on ground or in a frame
	// Rot is spoilage accumulated so far, in ticks at full rot speed. The
	// stack spoils when Rot reaches Shelf().
	Rot int
	// Dried food (from a drying rack) keeps indefinitely.
	Dried bool
	// Of is the dead pawn a human corpse (or its bones) once was; DiedAt
	// the tick it died.
	Of     entity.EntityID
	DiedAt uint64
	// Animal is the species (animal.Species value) of a CorpseAnimal, an
	// Egg, a FertileEgg or a Wool stack; on Meat the species plus one
	// (animal.MeatTag, FOOD-3; 0: untagged meat).
	Animal  uint8
	Carcass // what a CorpseAnimal still holds
	// Hatch is a fertile egg's incubation so far (ticks); Tame: laid by a
	// tame mother, so the hatchling joins the colony.
	Hatch int
	Tame  bool
	// Forbidden stacks are left alone by colonists' autonomous work
	// (hauling, eating, building, crafting) until allowed (UI-016).
	Forbidden bool
	// Unclaimed stacks were found on the map, not made or brought by the
	// colony (ruin loot, stone chunks, a predator's kill): haulers leave
	// them where they lie unless HaulMarked. Picking one up or storing it
	// claims it (PLAY-017).
	Unclaimed  bool
	HaulMarked bool
	// Poison is a cooked meal's chance to give food poisoning, permille
	// per meal eaten (set by the cook from skill and kitchen, WS-M); 0
	// for everything else and for stacks from older saves.
	Poison int16
	// Quality (PRD-2) is the made item's quality stored as quality.Level+1
	// (economy/quality: Stored/FromStored); 0 = none (raw materials, food).
	Quality uint8
	// Wear (PRD-2) is the hit points the stack has lost to use and weather
	// (deterioration); 0 = pristine, so older saves load as new items.
	Wear int
	// Stuff (PRD-2) is the material a stuffed item is made of (a steel
	// longsword, a cloth parka); 0 = none or its kind's default.
	Stuff Kind
	// Ingredients (FOOD-4) are the raw kinds a meal was cooked from, in
	// the order first used; 0 entries are unused. Meat kinds keep their
	// species in IngredientSpecies (animal.MeatTag, as Animal on Meat).
	Ingredients       [MaxIngredients]Kind
	IngredientSpecies [MaxIngredients]uint8
	// Building (AX-0 contract, 0 until A1 crates one) is a MinifiedBuilding
	// stack's construction kind (construction.Kind; item cannot import it).
	Building uint8
	// MaterialBasis is the paid construction catalogue of a minified building.
	MaterialBasis MaterialBasis
	// Book (A7) is a book's seed: its generated title, the skills a
	// textbook teaches or the projects a schematic covers (game/books);
	// 0 for anything else.
	Book uint32
}

// MaxIngredients is how many ingredient kinds a meal remembers (FOOD-4).
const MaxIngredients = 4

// AddIngredient records raw kind k (meat with its species tag) on a meal,
// unless it is there already or the list is full.
func (s *Stack) AddIngredient(k Kind, species uint8) {
	for i, have := range s.Ingredients {
		switch {
		case have == k && s.IngredientSpecies[i] == species:
			return
		case have == 0:
			s.Ingredients[i], s.IngredientSpecies[i] = k, species
			return
		}
	}
}

// AddIngredientsOf unions o's ingredients into s's (up to MaxIngredients).
func (s *Stack) AddIngredientsOf(o Stack) {
	for i, k := range o.Ingredients {
		if k != 0 {
			s.AddIngredient(k, o.IngredientSpecies[i])
		}
	}
}

// IngredientOf is the ingredient raw food stack st gives a meal: its kind
// and, for meat, its species tag (animal.MeatTag, Stack.Animal).
func IngredientOf(st Stack) (Kind, uint8) {
	if st.Kind.IsMeat() {
		return st.Kind, st.Animal
	}
	return st.Kind, 0
}

// MergeFood is stack into after n items of from join it (into.Qty not yet
// counting them): the rot, poison and wear averaged by quantity and the
// ingredients unioned (FOOD-4). The caller adds n to Qty.
func MergeFood(into, from Stack, n int) Stack {
	into.Rot = MergeRot(into.Qty, into.Rot, n, from.Rot)
	into.Poison = MergePoison(into.Qty, into.Poison, n, from.Poison)
	if into.Kind.IsFood() {
		into.Wear = MergeRot(into.Qty, into.Wear, n, from.Wear)
	}
	into.AddIngredientsOf(from)
	return into
}

// HasIngredient reports whether the meal was cooked with kind k.
func (s Stack) HasIngredient(k Kind) bool {
	for _, i := range s.Ingredients {
		if i == k && k != 0 {
			return true
		}
	}
	return false
}

// Shelf is how many full-speed rot ticks the stack keeps (0 = forever).
func (s Stack) Shelf() int {
	if s.Dried {
		return 0
	}
	return s.Kind.ShelfTicks()
}

// Dryable reports whether s can go on a drying rack: perishable food that
// isn't dried or spoiled yet.
func (s Stack) Dryable() bool { return s.Kind.Dryable() && !s.Dried && !s.Rotten() }

// Dryable reports perishable food kinds (corpses are butchered, not dried;
// milk and eggs don't dry; pemmican is dried already).
func (k Kind) Dryable() bool {
	return k.IsFood() && k.Perishable() && k != Milk && k != Egg && k != Pemmican
}

// dryDays is how long a rack batch takes to dry in warm air: thin meat
// strips and leaves dry in about a day, juicy fruit, sliced roots and
// squash take longer, and cooked meals are dried into hard travel cakes.
var dryDays = [numKinds]float64{Meat: 1, Meal: 1, Lettuce: 0.75, Berries: 2, Radishes: 1.5,
	Potatoes: 2, Corn: 1.5, Pumpkins: 2.5, FineMeal: 1, LavishMeal: 1, NutrientPasteMeal: 1,
	Rice: 1.5, Strawberries: 2, AgaveFruit: 2, HumanMeat: 1, InsectMeat: 1, Fish: 1}

// DryTicks is how long a batch of k takes to dry at full speed.
func (k Kind) DryTicks() int {
	if k >= numKinds {
		return 0
	}
	return int(dryDays[k] * clock.TicksPerDay)
}

// DryRate is drying speed in permille at air temperature tenthsC: full
// speed from 20 C, slower in cool air, and a slow freeze-dry below 0 C.
// Original tuning (TEMP-6 check): vanilla core has no drying rack, so the
// wiki gives no rule.
func DryRate(tenthsC int) int {
	switch {
	case tenthsC >= 200:
		return 1000
	case tenthsC <= 0:
		return 250
	default:
		return 250 + 750*tenthsC/200
	}
}

// CanMerge reports whether a and b may combine on the same tile.
// Rotten corpses never merge with fresh ones, one person's body (or
// bones) never merges with another's, and animal corpses stack by species;
// fertile eggs stack by species, ownership and incubation progress. Made items
// stack only with their own quality, material and wear (PRD-2); food
// stacks merge whatever their wear (MergeFood averages it, FOOD-4).
func CanMerge(a, b Stack) bool {
	return SameLoad(a, b) && a.Carrier == 0 && b.Carrier == 0 && a.X == b.X && a.Y == b.Y &&
		a.Forbidden == b.Forbidden && a.Unclaimed == b.Unclaimed && a.HaulMarked == b.HaulMarked
}

// SameLoad reports whether a and b may be carried as one load (HAUL-002):
// the same kind in the same state and make, wherever they lie. It is
// CanMerge without the place, carrier and mark checks.
func SameLoad(a, b Stack) bool {
	return a.Kind == b.Kind && a.Rotten() == b.Rotten() && a.Dried == b.Dried && a.Of == b.Of &&
		a.Animal == b.Animal && a.Tame == b.Tame && a.Building == b.Building && a.MaterialBasis == b.MaterialBasis && a.Hatch == b.Hatch && a.Quality == b.Quality && a.Stuff == b.Stuff && (a.Wear == b.Wear || a.Kind.IsFood()) &&
		a.Carcass == b.Carcass && a.Book == b.Book // A7: two books are never one load
}

// ConvertLegacy turns a save's former dustbuck or ridgewolf corpse into a
// CorpseAnimal of the species that took its slot (deer 0, timber wolf 1),
// and (FOOD-4) the legacy food ration into a packaged survival meal; ok
// is false (and s unchanged) for any other stack.
func ConvertLegacy(s Stack) (Stack, bool) {
	switch s.Kind {
	case Food:
		s.Kind = SurvivalMeal
	case CorpseDustbuck:
		s.Kind, s.Animal = CorpseAnimal, 0
	case CorpseRidgewolf:
		s.Kind, s.Animal = CorpseAnimal, 1
	default:
		return s, false
	}
	return s, true
}

// MergeRot is the spoilage of a stack of qa items with rot ra combined with
// qb items with rot rb: the quantity-weighted average.
func MergeRot(qa, ra, qb, rb int) int {
	if qa+qb <= 0 {
		return 0
	}
	return (qa*ra + qb*rb) / (qa + qb)
}

// MergePoison is the food-poisoning chance of qa items with chance pa
// combined with qb items with chance pb: the quantity-weighted average,
// rounded to the nearest permille.
func MergePoison(qa int, pa int16, qb int, pb int16) int16 {
	if qa+qb <= 0 {
		return 0
	}
	return int16((qa*int(pa) + qb*int(pb) + (qa+qb)/2) / (qa + qb))
}

// shelfDays is how long food keeps at room temperature (10 C or warmer)
// before it spoils; 0 never spoils. FOOD-4, wiki days to rot (the Rot
// page is 404; each food's own page): meat 2 (Meat; human and insect
// meat as meat), simple, fine and lavish meals 4, nutrient paste 0.75,
// pemmican 70, berries and strawberries 14, milk 14, eggs 15, rice and
// corn 40 and 60, potatoes 30, hops 30, agave fruit 25, wort 5.6; the
// survival meal, kibble and hay never rot. Lettuce, radishes, pumpkins,
// beans, wheat and brewgrain are our own crops (original tuning), and
// corpses rot as before (original tuning).
var shelfDays = [numKinds]float64{Meat: 2, Meal: 4, CorpseDustbuck: 2.5, CorpseRidgewolf: 2.5, CorpseAnimal: 2.5, CorpseHuman: 3,
	Berries: 14, Lettuce: 6, Radishes: 14, Potatoes: 30, Corn: 60, Pumpkins: 50,
	Milk: 14, Egg: 15, FineMeal: 4, LavishMeal: 4, Pemmican: 70, Wort: 5.6, NutrientPasteMeal: 0.75,
	Rice: 40, Strawberries: 14, AgaveFruit: 25, HumanMeat: 2, InsectMeat: 2, Hops: 30, Fish: 2}

// ShelfTicks is how many full-speed rot ticks k survives (0 = never rots).
func (k Kind) ShelfTicks() int {
	if k >= numKinds {
		return 0
	}
	return int(shelfDays[k] * clock.TicksPerDay)
}

// Perishable reports whether k rots.
func (k Kind) Perishable() bool { return k.ShelfTicks() > 0 }

// Rotten reports a stack that has spoiled. Rotten food is destroyed; a
// rotten corpse lingers but can no longer be butchered.
func (s Stack) Rotten() bool {
	sh := s.Shelf()
	return sh > 0 && s.Rot >= sh
}

// FreshTicks is how many full-speed rot ticks remain before s spoils.
func (s Stack) FreshTicks() int {
	sh := s.Shelf()
	if sh == 0 || s.Rot >= sh {
		return 0
	}
	return sh - s.Rot
}

// RotRate is the rot speed in permille at air temperature tenthsC (tenths
// of a degree C): frozen food (0 C or below) doesn't rot, cool food rots
// proportionally slower, and from 10 C up it rots at full speed.
func RotRate(tenthsC int) int {
	switch {
	case tenthsC <= 0:
		return 0
	case tenthsC >= 100:
		return 1000
	default:
		return tenthsC * 10
	}
}

// Add returns qty after adding n, capped, and whether the result is still positive.
func Add(qty, n int) int {
	v := qty + n
	if v < 0 {
		return 0
	}
	if v > StackLimit {
		return StackLimit
	}
	return v
}

// Take removes n from qty. ok is false if qty would go negative.
func Take(qty, n int) (int, bool) {
	if n <= 0 || qty < n {
		return qty, false
	}
	return qty - n, true
}

// ChunkOf is the chunk mined from stone s (Food when s is None).
func ChunkOf(s geology.Stone) Kind {
	if s < geology.Sandstone || s > geology.Marble {
		return Food
	}
	return SandstoneChunk + Kind(s-geology.Sandstone)
}

// BlocksOf is the blocks cut from stone s (Food when s is None).
func BlocksOf(s geology.Stone) Kind {
	if s < geology.Sandstone || s > geology.Marble {
		return Food
	}
	return SandstoneBlocks + Kind(s-geology.Sandstone)
}

// StoneOf is the stone a chunk or blocks kind is made of; the legacy
// Stone kind reads as granite; anything else is None.
func StoneOf(k Kind) geology.Stone {
	switch {
	case IsChunk(k):
		return geology.Sandstone + geology.Stone(k-SandstoneChunk)
	case IsStoneBlocks(k):
		return geology.Sandstone + geology.Stone(k-SandstoneBlocks)
	case k == Stone:
		return geology.Granite
	}
	return geology.None
}

// IsChunk reports a rough stone chunk.
func IsChunk(k Kind) bool { return k >= SandstoneChunk && k <= MarbleChunk }

// IsStoneBlocks reports cut stone blocks.
func IsStoneBlocks(k Kind) bool { return k >= SandstoneBlocks && k <= MarbleBlocks }

// IsMetal reports a mined metal.
func IsMetal(k Kind) bool { return k == Steel || k == Silver || k == Gold }

// StoneBlocks lists the five block kinds in enum order.
func StoneBlocks() []Kind {
	return []Kind{SandstoneBlocks, GraniteBlocks, LimestoneBlocks, SlateBlocks, MarbleBlocks}
}
