// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"slices"

	"rimworld-go/internal/domain/combat/weapon"
)

// Tactical is the map's native combat and raid read model. All IDs are stable
// entity IDs; the value contains no live simulation pointers.
type Tactical struct {
	Map        uint32
	HomeX      int
	HomeY      int
	Wealth     int
	Fighters   []TacticalFighter
	Threats    []TacticalThreat
	RaidGroups []TacticalRaidGroup
	Weapons    []TacticalWeapon // loose weapon stacks on the ground
}

// TacticalFighter contains the combat posture and work facts of one friendly
// pawn. Health is percent of maximum hit points.
// TacticalPursuitFact is the Native PF9 pursuit row. Unlike the legacy
// Tactical snapshot's hostile roster, it may include a live visible
// non-hostile animal currently chasing a pawn.
type TacticalPursuitFact struct {
	ID, TargetID   uint64
	X, Y, Health   int
	Mode           string
	Fogged, Downed bool
	// TargetTame identifies a living tame animal being attacked in this map.
	TargetTame bool
}

type TacticalFighter struct {
	ID                         uint64
	Name                       string
	X, Y                       int
	Status                     string
	Job, Action, Acting        string
	MentalBreak                string
	Weapon, WeaponStuff, Spare string
	ThreatResponse             string
	WeaponQuality              uint8
	WeaponStats                TacticalWeaponStats
	AttackProfile              TacticalAttackProfile  `json:",omitempty" cbor:",omitempty"`
	FlightPreview              *TacticalFlightPreview `json:",omitempty" cbor:",omitempty"`
	// Independent counterfactual evidence; never current movement.
	AfterUndraftFlight       *TacticalFlightPreview `json:",omitempty" cbor:",omitempty"`
	Health                   int
	Grenades, Smokepops      int
	ActTarget                uint64
	Alive, Drafted           bool
	HoldPosition, FireAtWill bool
	Fleeing, Lying           bool
	CanViolence, FightsBack  bool
	WorkHaul, WorkConstruct  bool
	WorkGrow, WorkMine       bool
	WorkCook, WorkHunt       bool
	WorkCraft, WorkDoctor    bool
	WorkResearch, WorkClean  bool
	WorkFirefight            bool
}

// TacticalFlightPreview reports current native route evidence. A nil
// preview is not a known safe/no-route decision. Good uses the native
// guard's ranking criterion; it does not guarantee future escape.
type TacticalFlightPreview struct {
	Threat                                                 uint64
	NativeHandles, Running, RouteFound, Good               bool
	Destination                                            Cell
	HereClearance, PathClearance, EndClearance, PathLength int
}

// TacticalAttackProfile is the original held weapon's effective reach
// and standing attack capability. Ready is NOT a completed warm-up,
// permission to attack a particular target, or a guarantee of damage.
// Ordinary handheld weapons do not have a finite ammunition counter.
type TacticalAttackProfile struct {
	Known, Ready, Ranged bool
	Range, MinRange      int
	// ReadyAfterDraft is an actual ordinary healthy sleeper whose existing
	// DraftPawn would interrupt sleep. It is not current attack readiness.
	ReadyAfterDraft bool `json:",omitempty" cbor:",omitempty"`
}

// CanHitAt checks this effective profile against the same geometry as
// native Sight.CanHit. clearLine is the matching original scoped sight
// observation; a touching target never needs a clear ranged line.
// This does not decide whether attacking the target is permitted.
func (p TacticalAttackProfile) CanHitAt(ax, ay, bx, by int, clearLine bool) bool {
	d := weapon.Def{Ranged: p.Ranged, Range: p.Range, MinRange: p.MinRange}
	return p.Known && p.Ready && weapon.ReachesAt(d, ax, ay, bx, by) &&
		(!d.Ranged || weapon.Distance(ax, ay, bx, by) <= 1 || clearLine)
}

// CanHitAfterDraftAt uses the same native effective geometry, but only
// when ordinary draft-interruptible sleep is the sole current obstruction.
func (p TacticalAttackProfile) CanHitAfterDraftAt(ax, ay, bx, by int, clearLine bool) bool {
	if !p.ReadyAfterDraft {
		return false
	}
	p.Ready = true
	return p.CanHitAt(ax, ay, bx, by, clearLine)
}

// TacticalThreat is a currently hostile pawn or animal. LootKind and LootQty
// describe only goods a raider currently carries, never a group's cumulative
// stolen total.
type TacticalThreat struct {
	ID                       uint64
	Target                   uint64
	Name, Species            string
	Kind, Mode               string
	Weapon, RaidPlan, Job    string
	Action, LootKind         string
	X, Y, Health             int
	Group, LootQty           int // Group is -1 when the threat is not in a raid group.
	Hostile, Manhunter, Mech bool
	// LocalMentalBreak is a real resident made hostile by the native
	// mental-break owner, not a raider or loss of resident identity.
	LocalMentalBreak string `json:",omitempty" cbor:",omitempty"`
	// OrderedAttackable is the native coordinate-target resolution for
	// that local threat; never authority to order a particular actor.
	OrderedAttackable  bool `json:",omitempty" cbor:",omitempty"`
	Downed, Lying      bool
	Fleeing, Advancing bool
}

// TacticalRaidGroup exposes only facts stored by the native raid group.
// Holding and cumulative stolen-loot fields are intentionally absent until
// the native simulation owns authoritative values for them.
type TacticalRaidGroup struct {
	ID                          int
	Plan, Arrival               string
	Size, Faction, FleeLoss     int
	CampX, CampY                int
	Started, Until              uint64
	Supply, Alarm, FoeAt        uint64
	Foe                         uint64
	MortarCount, PodCount       int
	Camped, Stormed, Over, Fled bool
}

// TacticalWeapon is a loose ground weapon stack.
type TacticalWeapon struct {
	ID                   uint64
	Kind, Quality, Stuff string
	Count, X, Y          int
	HP, MaxHP            int
	Forbidden            bool
	Stats                TacticalWeaponStats
}

// TacticalWeaponStats is the stable value form of the native weapon profile.
type TacticalWeaponStats struct {
	Name                  string
	Damage, ArmorPen      int
	Warmup, Cooldown      int
	Burst, Range          int
	BurstTicks            int // ticks between the shots of a burst
	Accuracy              [4]int
	Melee                 bool
	Blast                 string
	BlastRadius, MinRange int
	SingleUse             bool
}

// TacticalProbe is a detached, read-only snapshot of native map probes.
// Cells and each pawn's masks are row-major, indexed by y*Width+x.
type TacticalProbe struct {
	Map          uint32
	Tick         uint64
	Width        int
	Height       int
	RaidPoints   int
	Cells        []TacticalCell
	Pawns        []TacticalPawnProbe
	Reservations []TacticalReservation
	Power        []TacticalPowerState
}

// TacticalCell contains native tile facts.
type TacticalCell struct {
	X, Y      int
	Fire      int
	Roof      uint8
	CoverKind uint8
	Walkable  bool
	Fogged    bool
	Roofed    bool
	// RoomWalkable is exactly native RoomGrid>=0 AND colonist WalkGrid
	// and a public visible cell. It is not inferred from roofing.
	RoomWalkKnown bool `json:",omitempty" cbor:",omitempty"`
	RoomWalkable  bool `json:",omitempty" cbor:",omitempty"`
}

// TacticalPawnProbe contains per-cell facts from one pawn's position.
// Cover is permille; the masks have Width*Height entries, except Sight and
// Cover which a reach-only probe (TacticalReachProbe) leaves nil.
type TacticalPawnProbe struct {
	Pawn      uint64
	X, Y      int
	Area      []bool
	Reachable []bool
	Sight     []bool
	Cover     []uint16
}

// TacticalPawnCell is one pawn-to-cell probe result.
type TacticalPawnCell struct {
	Pawn        uint64
	X, Y        int
	Cover       int
	InArea      bool
	Reachable   bool
	LineOfSight bool
}

// TacticalReservation is one exact native whole/count entity or tile claim.
// Count is zero for a whole-entity claim and positive for a count claim.
type TacticalReservation struct {
	Owner, Target uint64
	X, Y          int
	Count         int
	Tile          bool
}

// TacticalPowerState is the native powered state of one building.
type TacticalPowerState struct {
	Building uint64
	Powered  bool
}

// Clone detaches every tactical slice before another provider receives it.
func (t Tactical) Clone() Tactical {
	t.Fighters = slices.Clone(t.Fighters)
	for i := range t.Fighters {
		if p := t.Fighters[i].AfterUndraftFlight; p != nil {
			copy := *p
			t.Fighters[i].AfterUndraftFlight = &copy
		}
		if p := t.Fighters[i].FlightPreview; p != nil {
			copy := *p
			t.Fighters[i].FlightPreview = &copy
		}
	}
	t.Threats = slices.Clone(t.Threats)
	t.RaidGroups = slices.Clone(t.RaidGroups)
	t.Weapons = slices.Clone(t.Weapons)
	return t
}

// Clone detaches the probe and every per-pawn mask.
func (p TacticalProbe) Clone() TacticalProbe {
	p.Cells = slices.Clone(p.Cells)
	p.Pawns = slices.Clone(p.Pawns)
	for i := range p.Pawns {
		p.Pawns[i].Area = slices.Clone(p.Pawns[i].Area)
		p.Pawns[i].Reachable = slices.Clone(p.Pawns[i].Reachable)
		p.Pawns[i].Sight = slices.Clone(p.Pawns[i].Sight)
		p.Pawns[i].Cover = slices.Clone(p.Pawns[i].Cover)
	}
	p.Reservations = slices.Clone(p.Reservations)
	p.Power = slices.Clone(p.Power)
	return p
}

// CellAt returns the native tile probe at x,y.
func (p TacticalProbe) CellAt(x, y int) (TacticalCell, bool) {
	if x < 0 || y < 0 || x >= p.Width || y >= p.Height {
		return TacticalCell{}, false
	}
	i := y*p.Width + x
	if i >= len(p.Cells) || p.Cells[i].X != x || p.Cells[i].Y != y {
		return TacticalCell{}, false
	}
	return p.Cells[i], true
}

// PawnCellAt returns one pawn's native probe result for x,y.
func (p TacticalProbe) PawnCellAt(pawn uint64, x, y int) (TacticalPawnCell, bool) {
	if x < 0 || y < 0 || x >= p.Width || y >= p.Height {
		return TacticalPawnCell{}, false
	}
	i := y*p.Width + x
	for _, facts := range p.Pawns {
		if facts.Pawn != pawn || i >= len(facts.Area) || i >= len(facts.Reachable) {
			continue
		}
		cell := TacticalPawnCell{Pawn: pawn, X: x, Y: y, InArea: facts.Area[i], Reachable: facts.Reachable[i]}
		if i < len(facts.Sight) && i < len(facts.Cover) { // a reach-only probe leaves the masks out: no sight, no cover
			cell.LineOfSight, cell.Cover = facts.Sight[i], int(facts.Cover[i])
		}
		return cell, true
	}
	return TacticalPawnCell{}, false
}

// EntityOwner returns the whole-claim owner or the lowest owner of a
// count-claimed stack, matching reservation.Table.EntityOwner.
func (p TacticalProbe) EntityOwner(target uint64) (uint64, bool) {
	var lowest uint64
	for _, claim := range p.Reservations {
		if claim.Tile || claim.Target != target {
			continue
		}
		if claim.Count == 0 {
			return claim.Owner, true
		}
		if lowest == 0 || claim.Owner < lowest {
			lowest = claim.Owner
		}
	}
	return lowest, lowest != 0
}

// TileOwner returns the pawn holding x,y, if any.
func (p TacticalProbe) TileOwner(x, y int) (uint64, bool) {
	for _, claim := range p.Reservations {
		if claim.Tile && claim.X == x && claim.Y == y {
			return claim.Owner, true
		}
	}
	return 0, false
}

// FreeFor returns the unclaimed quantity available to owner, matching
// reservation.Table.FreeFor for whole and count claims.
func (p TacticalProbe) FreeFor(owner, target uint64, total int) int {
	if total <= 0 {
		return 0
	}
	free := total
	for _, claim := range p.Reservations {
		if claim.Tile || claim.Target != target {
			continue
		}
		if claim.Count == 0 {
			if claim.Owner == owner && owner != 0 {
				return total
			}
			return 0
		}
		if claim.Owner != owner {
			free -= claim.Count
		}
	}
	if free < 0 {
		return 0
	}
	return free
}

// BuildingPowered reports the snapshotted power state of a building.
func (p TacticalProbe) BuildingPowered(building uint64) bool {
	for _, state := range p.Power {
		if state.Building == building {
			return state.Powered
		}
	}
	return false
}
