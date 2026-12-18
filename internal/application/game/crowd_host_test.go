// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"
	"testing"

	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/crowd"
	"rimworld-go/internal/application/game/visit"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/sim/entity"
)

// oneAnimal is the game's combat host with one animal on the rosters and
// no raiders, so Strikes.Threatened (with the roster scan, Roles.Foes
// nil) answers combat's foeID for that animal.
type oneAnimal struct {
	combatHost
	id entity.EntityID
}

func (o oneAnimal) AnimalIDs() []entity.EntityID { return []entity.EntityID{o.id} }
func (o oneAnimal) RaiderIDs() []entity.EntityID { return nil }

func foeIDOf(g *Game, id entity.EntityID, now uint64) bool {
	h := oneAnimal{combatHost{combatCreatures{g}, combatRosters{g}, combatGround{g}, combatSkills{g}, combatJobs{g}, combatHarm{g}, combatEvents{g}, combatDice{g}}, id}
	return combat.New(h, combat.Roles{Power: combatPower{g}, Field: combatField{g}}).Strikes.Threatened(now)
}

// TestFoeCandidateSuperset (C4): over mode x target x tame x manhunter
// (before, at, after now) x hidden species x pack member x dead x downed,
// every animal that hostile, Enraged or combat's foe/foeID calls a foe is
// a crowdFoes.Candidate.
func TestFoeCandidateSuperset(t *testing.T) {
	t.Parallel()
	g, c := caravanGame(t)
	pack := caravanPack(g, c)
	f, _ := caravanPackFaction(t, g, pack)
	f.Relation = faction.Hostile // the pack is the colony's enemy: foeID through PackEnemy
	now := uint64(g.clock.Now())
	wild, err := g.spawnAnimal(animal.Deer, 5, 5)
	if err != nil {
		t.Fatal(err)
	}
	target := g.pawnIDs[0]
	var positives [4]int // hostile, Enraged, foeID, and not a candidate (must stay 0)
	for _, id := range []entity.EntityID{wild, pack} {
		base, _ := g.animals.Get(id)
		for _, mode := range []animal.Mode{animal.Wander, animal.Attack} {
			for _, tgt := range []entity.EntityID{0, target} {
				for _, tame := range []bool{false, true} {
					for _, mh := range []uint64{0, now - 1, now, now + 1} {
						for _, sp := range []animal.Species{base.Species, animal.Harrow} {
							for _, dead := range []bool{false, true} {
								for _, downed := range []bool{false, true} {
									a := base
									a.Mode, a.Target, a.Tame, a.Manhunter, a.Species, a.Downed = mode, tgt, tame, mh, sp, downed
									a.Injury = 0
									if dead {
										a.Injury = animal.DefOf(sp).MaxHP
									}
									g.animals.Set(id, a)
									hostile, enraged, foe := g.hostile(a), animal.StateEnraged(a, now), foeIDOf(g, id, now)
									for i, on := range []bool{hostile, enraged, foe} {
										if on {
											positives[i]++
										}
									}
									if (hostile || enraged || foe) && !(crowdFoes{g}).Candidate(id) {
										positives[3]++
										t.Errorf("animal %d %+v: hostile %v enraged %v foeID %v, not a candidate", id, a, hostile, enraged, foe)
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if positives[0] == 0 || positives[1] == 0 || positives[2] == 0 {
		t.Fatalf("the table never makes a foe (hostile %d, enraged %d, foeID %d): it proves nothing", positives[0], positives[1], positives[2])
	}
	if (crowdFoes{g}).Candidate(entity.EntityID(1 << 40)) {
		t.Fatal("an unknown id is a candidate")
	}
}

// TestCrowdKindsMatchCombat: the index kinds are combat.Who's bits (Near
// passes them through).
func TestCrowdKindsMatchCombat(t *testing.T) {
	t.Parallel()
	if crowd.Pawn != uint8(combat.Pawns) || crowd.Raider != uint8(combat.Raiders) || crowd.Animal != uint8(combat.Animals) || crowd.All != uint8(combat.Everyone) {
		t.Fatalf("crowd kinds %d %d %d %d, combat %d %d %d %d", crowd.Pawn, crowd.Raider, crowd.Animal, crowd.All,
			combat.Pawns, combat.Raiders, combat.Animals, combat.Everyone)
	}
}

// TestRoomKeyFollowsRoomGrid: the room key moves when the room map is
// replaced and stays put when it is not.
func TestRoomKeyFollowsRoomGrid(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 3, Width: 40, Height: 40})
	rm := crowdRooms{g}
	k0 := rm.RoomKey()
	if k1 := rm.RoomKey(); k1 != k0 {
		t.Fatalf("key moved with nothing changed: %v -> %v", k0, k1)
	}
	g.roomGrid = append([]int(nil), g.roomGrid...) // a rebuilt room map (same ids)
	if k2 := rm.RoomKey(); k2[1] == k0[1] {
		t.Fatalf("room map replaced, key %v kept", k2)
	}
}

// TestNewGroupPackIsFoeCandidate: an animal spawned before visit.NewGroup
// records it as a pack animal (caravan_arrival.go) is in the next foe
// list, with no animal write in between.
func TestNewGroupPackIsFoeCandidate(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 3, Width: 40, Height: 40})
	donkey, err := g.spawnAnimal(animal.Donkey, 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	h, f := crowdHost{g}, crowdFoes{g}
	if slices.Contains(g.wl.idx.FoeIDs(h, f), donkey) {
		t.Fatal("fixture: a wild donkey is no foe candidate")
	}
	now := uint64(g.clock.Now())
	visitsOf(g).NewGroup(visit.KindCaravan, 1, []visit.Member{{ID: donkey, Role: visit.RolePackAnimal}}, now, now+1000)
	if !slices.Contains(g.wl.idx.FoeIDs(h, f), donkey) {
		t.Fatal("the new group's pack animal is missing from the foe list")
	}
}
