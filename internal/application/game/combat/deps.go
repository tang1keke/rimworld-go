// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/armor"
	"rimworld-go/internal/domain/combat/attack"
	"rimworld-go/internal/domain/combat/damage"
	"rimworld-go/internal/domain/combat/explosion"
	"rimworld-go/internal/domain/combat/projectile"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
	"rimworld-go/internal/domain/world/weather"
)

// Host is everything combat needs from the simulation, as consumer-owned
// roles (.agents/specs/SOLID_GO.md §7, §10). Every method takes and returns
// values (or a slice combat owns), so a host call on the tick path moves
// no caller local to the heap. Roles beyond these eight come in Roles.
type Host interface {
	Creatures
	Rosters
	Ground
	Skills
	Jobs
	Harm
	Events
	Dice
}

// Roles are the host roles beyond Host, each its own consumer-owned
// interface so Host stays at eight roles.
type Roles struct {
	Power  Power
	Flight Flight
	Hunts  Hunts
	Breach Breaches
	// Field and Supply (DEF-3): natural cover and building lists; the
	// stock a rearm or a mortar load fetches.
	Field  Field
	Supply Supply
	// Arms (DEF-4) takes a colonist's last grenade's empty hand; CBT-2
	// puts weapons down and draws the spare.
	Arms Arms
	// Draft (CBT-2) releases a drafted colonist (auto-undraft).
	Draft Drafting
	// Debris (CBT-5, blast.go): the loose stacks, plants and fuel a blast
	// reaches.
	Debris Debris
	// Belts (CBT-3) is what creatures wear at the belt (gear.go).
	Belts Belts
	// Foam (AX-5, foam.go): the fires a foam burst puts out and the foam
	// it leaves (nil: foam smothers nothing, tests).
	Foam Foamer
	// Rules (SHT-007) are the game's friendly-fire rules (nil: 100 %,
	// no colonists, tests).
	Rules     Rules
	MortarAim MortarAim
	// Foes (40.4) is the foe-candidate index the threat scans read (nil:
	// scan the rosters as before).
	Foes Foes
}

// Foes is the by-bucket foe-candidate set (checklist 40.4): standing
// raiders and the animals that could be hostile, so a threat search reads
// a few candidates instead of every creature. Callers re-check each
// candidate with their own predicate. Consumer-owned; values only.
type Foes interface {
	// FoeIDs are the foe-candidate animals in the animal list's order
	// (read only, reused by the next call).
	FoeIDs() []entity.EntityID
}

// Rules are the difficulty's friendly-fire share and who is a colonist
// (SHT-007): a colonist's shot crossing a colonist keeps FriendlyFirePct
// percent of its interception chance. Consumer-owned; values only.
type Rules interface {
	FriendlyFirePct() int
	Colonist(id entity.EntityID) bool
}

// Foamer is the map's fires as fire foam sees them (AX-5): which cells
// burn, putting one out and leaving foam on the ground. Consumer-owned;
// values only.
type Foamer interface {
	// FiresNear reports any fire within Chebyshev radius r of (x, y): the
	// fire index's cheap per-chunk check, before a cell scan.
	FiresNear(x, y, r int) bool
	// Burning is the fire's size on (x, y) (0: none).
	Burning(x, y int) int
	// Douse puts out the fire on (x, y), if any.
	Douse(x, y int)
	// Spill leaves amount (of stain.Full) of fire foam on (x, y).
	Spill(x, y, amount int)
}

// Drafting releases drafted colonists (CBT-2).
type Drafting interface {
	// Undraft releases colonist id from the draft.
	Undraft(id entity.EntityID)
}

// Creatures answers who a creature is and where.
type Creatures interface {
	Now() uint64
	// Pos is id's tile (ok false when it has none).
	Pos(id entity.EntityID) (x, y int, ok bool)
	// Animal is id's animal state (ok false: not an animal).
	Animal(id entity.EntityID) (animal.State, bool)
	// Weapon is what id wields (weapon.Fists when unarmed).
	Weapon(id entity.EntityID) weapon.Kind
	// StandingPawn: a colonist alive and not downed.
	StandingPawn(id entity.EntityID) bool
	// StandingRaider: a hostile raider on its feet (never a prisoner,
	// visitor or trader).
	StandingRaider(id entity.EntityID) bool
	// Hostile: animal a is attacking a colonist.
	Hostile(a animal.State) bool
	// PackEnemy checks faction hostility towards a foreign visiting
	// animal; source 0 is the colony and its defenses.
	PackEnemy(source, target entity.EntityID) bool
}

// Who picks the creatures Near collects.
type Who uint8

// The creature kinds Near can collect (the same bits as the game's
// creature index kinds).
const (
	Pawns Who = 1 << iota
	Raiders
	Animals
	Everyone = Animals | Raiders | Pawns
)

// Present masks out creature kinds with no authoritative roster entries.
func Present(w Who, pawns, raiders, animals int) Who {
	if pawns == 0 {
		w &^= Pawns
	}
	if raiders == 0 {
		w &^= Raiders
	}
	if animals == 0 {
		w &^= Animals
	}
	return w & Everyone
}

// Seen is a creature Near found, with its tile.
type Seen struct {
	ID   entity.EntityID
	X, Y int
}

// Rosters lists creatures.
type Rosters interface {
	// AnimalIDs and RaiderIDs are the host's own id slices, read only.
	AnimalIDs() []entity.EntityID
	RaiderIDs() []entity.EntityID
	// Near appends to buf every creature of a kind in who within
	// Chebyshev radius r of (x, y), in no particular order, and returns
	// it (the creature index: no scan of every creature).
	Near(x, y, r int, who Who, buf []Seen) []Seen
	Drafted(id entity.EntityID) bool
	Name(id entity.EntityID) string
	// RaiderOn is raider t's tile when it is standing and attacking id
	// (ok false otherwise): one call for the threat scan's raider loop.
	RaiderOn(t, id entity.EntityID) (x, y int, ok bool)
	// FleeingRaider reports a raider in its fleeing/panic state; defense
	// target selection treats it as no longer a potential threat.
	FleeingRaider(id entity.EntityID) bool
	// Lying: a living humanlike lying downed (CBT-2: an ordered attack
	// may go for one).
	Lying(id entity.EntityID) bool
}

// Ground is the map: rock, buildings and their changes.
type Ground interface {
	InBounds(x, y int) bool
	Rock(x, y int) bool
	// Object is the object-layer building on (x, y) and its kind (id 0:
	// none).
	Object(x, y int) (entity.EntityID, construction.Kind)
	// Building is building id (ok false: gone).
	Building(id entity.EntityID) (construction.Building, bool)
	// AnyBuilt: a building whose kind match accepts stands somewhere.
	AnyBuilt(match func(construction.Kind) bool) bool
	RemoveBuilding(id entity.EntityID)
	// PlaceFrame lays a blueprint of kind k in stuff.
	PlaceFrame(k construction.Kind, stuff item.Kind, f construction.Facing, x, y int)
	// DigRock hacks dmg off the rock tile (x, y).
	DigRock(x, y, dmg int)
}

// MortarAim reads independent crew capacity and skill facts.
type MortarAim interface{ MortarMissRadius(entity.EntityID) int }

// Skills is a humanlike's fighting: skill, stats and capability.
type Skills interface {
	// Melee is id's melee numbers (CBT-2): what its melee hit and dodge
	// chances are read from (attack.HitChanceOf, attack.DodgeChanceOf).
	Melee(id entity.EntityID) attack.Melee
	// ImplantTools are natural close-combat attacks from equipped bionic
	// arms or claws. The fixed array avoids allocation on every blow.
	ImplantTools(id entity.EntityID) ([2]weapon.Tool, int)
	// NaturalFists counts organic hands whose original punch remains available.
	NaturalFists(id entity.EntityID) int
	// ShotAim is id's shooting accuracy per tile (ppm) from its shooting
	// score (the Shooting level plus its Shooting accuracy points, through
	// attack.ShootingScore; SHT-002) and its pure Shooting level.
	ShotAim(id entity.EntityID) (perTilePPM, level int)
	// Learn gives id xp of Shooting (ranged) or Melee experience for an
	// attack (attack.CombatXP).
	Learn(id entity.EntityID, ranged bool, xp int)
	// AimTicks is a ranged warmup (aim time, ticks) adjusted for id's aim
	// time; melee is never scaled (SHT-103).
	AimTicks(id entity.EntityID, ticks int) int
	CanViolence(id entity.EntityID) bool
	// FightsBack: armed and capable of violence.
	FightsBack(id entity.EntityID) bool
}

// Jobs reads and starts creatures' jobs.
type Jobs interface {
	Job(id entity.EntityID) (job.Record, bool)
	SetJob(id entity.EntityID, j job.Record)
	StartJob(id entity.EntityID, j job.Record) bool
	Interrupt(id entity.EntityID, reason job.FailReason)
	PathTo(id entity.EntityID, x, y int) ([]pathing.Point, bool)
	FlightPath(id entity.EntityID, x, y int) ([]pathing.Point, bool)
}

// Wounds is the hurt entry of a hit (CBT-1): where it lands, what armor
// lets through, and the wound it leaves.
type Wounds interface {
	// Absorb picks the part hit lands on by coverage and runs it through
	// every garment covering that part, outermost layer first (a garment
	// that takes the hit wears); roll draws the part and armor rolls.
	Absorb(target entity.EntityID, hit damage.Hit, roll func(int) int) armor.Landed
	// HurtHit wounds target with what Absorb let through (by: the
	// attacker, 0 for none): the wound kind comes from the hit's form,
	// never from by's current weapon.
	HurtHit(target entity.EntityID, l armor.Landed, by entity.EntityID)
}

// Harm applies what an attack does.
type Harm interface {
	Wounds
	// DamageBuilding harms building id (construction: it breaks and
	// leaves a blueprint; a turret also calls Turrets.Hurt, then Blast).
	DamageBuilding(id entity.EntityID, dmg int)
	// Stain bloodies the ground for a hit from (ax, ay) on target at
	// (tx, ty), before the hurt.
	Stain(target entity.EntityID, ax, ay, tx, ty, dmg int)
	// Trace records an attack for presentation.
	Trace(t projectile.Trace)
	// Struck and Hit are the presentation stamps of the last blow given
	// and taken.
	Struck(attacker, target entity.EntityID, tick uint64)
	Hit(target entity.EntityID, tick uint64, fromX, fromY, dmg int)
}

// Events records what combat did, for logs, messages and effects.
type Events interface {
	LogStrike(attacker, target entity.EntityID, wk weapon.Kind, hit bool, dmg int)
	// Fled: id ran from threat.
	Fled(id, threat entity.EntityID)
	// Shot: a sentry turret (named by) shot at target.
	Shot(target entity.EntityID, hit bool, dmg int, by string)
	// Trapped: a spike trap dealt dmg to victim.
	Trapped(victim entity.EntityID, dmg int)
	// Message posts a message at (x, y), a format and args (the catalog's
	// key, OPT-001).
	Message(x, y int, format string, args ...any)
	// Burst is a blast for the renderer: a destroyed turret's (b zero) or
	// an explosion's (DEF-2); Ignite may set (x, y) alight.
	Burst(x, y int, tick uint64, b explosion.Def)
	Ignite(x, y int)
}

// Dice rolls on the game's streams: uniform draws in [0, n).
type Dice interface {
	// Roll draws from the main stream (strikes, traps).
	Roll(n int) int
	// DefenseRoll draws from the defence stream (turrets).
	DefenseRoll(n int) int
}

// Power is the colony's electricity as turrets see it.
type Power interface {
	// Wired: the colony has a power device at all.
	Wired() bool
	// Armed: a turret that needs no grid stands on the map, a settlement's
	// or one claimed from it (MAP-13, MAP-21).
	Armed() bool
	// Powered is true of a claimed turret off any grid (Building.OffGrid).
	Powered(id entity.EntityID) bool
	// PowerGen is the power list's generation; it moves whenever the
	// powered buildings change.
	PowerGen() uint64
	// AppendDefense appends the defence consumers and the settlement turrets
	// (not sorted across the two).
	AppendDefense(buf []entity.EntityID) []entity.EntityID
}

// Flight is an unarmed colonist's flight and the calm window after it.
// The window (the tick a colonist that fled holds back from work until)
// stays on the game, which lying down and stashing also clear.
type Flight interface {
	// AnimalOn reports whether t is an animal and whether it attacks id.
	// It reads only animal intent, avoiding a full animal snapshot per scan.
	AnimalOn(t, id entity.EntityID) (animal, attacking bool)
	// Reachable: id can walk to (x, y); InHome: (x, y) lies in the home
	// area (CBT-4: Guard.FleeGoal, moved from the game).
	Reachable(id entity.EntityID, x, y int) bool
	InHome(x, y int) bool
	// DropForFlight puts j down (an order goes back on the queue).
	DropForFlight(id entity.EntityID, j job.Record)
	// CheckThreats cross-checks a threat scan in self-check builds.
	CheckThreats(id entity.EntityID, x, y, animalR, raiderR int, got entity.EntityID, gotD int)
	// Calm is id's calm window end (ok false: none); SetCalm and
	// ForgetCalm write it.
	Calm(id entity.EntityID) (until uint64, ok bool)
	SetCalm(id entity.EntityID, until uint64)
	ForgetCalm(id entity.EntityID)
}

// Hunts are the hunting area's rules (a hunt is given up when the prey
// stays out of the hunter's area) and what assigning a hunt reads.
type Hunts interface {
	ClearHuntOut(id entity.EntityID)
	HuntGivenUp(id entity.EntityID, j job.Record, tx, ty int, now uint64) bool
	AbandonHunt(id entity.EntityID, j job.Record)
	// AnyMarked: an animal is marked for hunting and alive (the job
	// index; no scan).
	AnyMarked() bool
	// Reserved: someone holds a reservation on entity id.
	Reserved(id entity.EntityID) bool
	// Postponed: hunter id put off hunting prey (SIM-027).
	Postponed(id, prey entity.EntityID) bool
	// NearestFree is the nearest free stack of a kind match accepts for
	// id and its tile (0: none).
	NearestFree(id entity.EntityID, match func(item.Kind) bool) (entity.EntityID, int, int)
	// CarryKill starts hunter id carrying its kill to storage (FOOD-3,
	// wiki: Hunt); false when it has none to carry.
	CarryKill(id entity.EntityID) bool
}

// Field is the map beyond buildings as cover sees it, and the building
// lists the defences keep (DEF-3).
type Field interface {
	// Plant is the plant on (x, y) and whether it is grown enough to
	// hide behind (ok false: none).
	Plant(x, y int) (s plant.Species, grown, ok bool)
	// AppendChunks appends the tiles of the stone chunks lying loose on
	// the ground (an item scan: combat caches it).
	AppendChunks(buf [][2]int) [][2]int
	// AppendBuilt appends every building whose kind match accepts,
	// ascending (a scan: combat caches it).
	AppendBuilt(match func(construction.Kind) bool, buf []entity.EntityID) []entity.EntityID
	// Size is the map's width and height; DryWalkable a tile a creature
	// can stand on out of water; TileTaken a tile someone reserved.
	Size() (w, h int)
	DryWalkable(x, y int) bool
	TileTaken(x, y int) bool
	// Weather is the sky now and Roofed a tile under a roof (CBT-2: the
	// weather's accuracy factor holds under the open sky).
	Weather() weather.Kind
	Roofed(x, y int) bool
}

// Supply is the colony's stock as a hauler fetching for a turret or a
// mortar sees it (DEF-3).
type Supply interface {
	// Stock is the nearest free, unforbidden stack of k holding at least
	// qty for id, and its tile (ok false: none).
	Stock(id entity.EntityID, k item.Kind, qty int) (stack entity.EntityID, x, y int, ok bool)
	// PickUp puts up to qty of stack on id (split off when larger) and
	// reports the carried stack, its kind and size (ok false: gone).
	PickUp(id, stack entity.EntityID, qty int) (carry entity.EntityID, k item.Kind, n int, ok bool)
	// Spend uses the carried stack up.
	Spend(carry entity.EntityID)
}

// Breaches plans a raider's way in.
type Breaches interface {
	// BreachRoute is id's path to (tx, ty) with every wall and door (and,
	// for a sapper, rock) knocked down.
	BreachRoute(id entity.EntityID, tx, ty int) ([]pathing.Point, bool)
	// Query is the walkability id plans with.
	Query(id entity.EntityID) pathing.Query
}
