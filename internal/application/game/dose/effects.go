// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package dose

import (
	"slices"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/drug"
	"rimworld-go/internal/domain/pawn/recreation"
	"rimworld-go/internal/domain/sim/entity"
)

// majorMin..majorMax is the severity of a dose that is a major overdose by
// itself (permille). wiki: Overdose (random overdose, 0.85 to 0.99).
const (
	majorMin = 850
	majorMax = 990
)

// effects are the hard drugs' conditions on the body (MED-15): of the drug's
// high, or of the withdrawal from what it counts towards.
var effects = [...]struct {
	drug     item.Kind
	cond     body.CondKind
	withdraw bool
}{
	{item.AshFlake, body.CondAshFlakeHigh, false},
	{item.Silverdust, body.CondSilverdustHigh, false},
	{item.BattleTonic, body.CondBattleTonicHigh, false},
	{item.AshFlake, body.CondRefinedLeafWithdrawal, true},
	{item.BattleTonic, body.CondBattleTonicWithdrawal, true},
}

// severity is that of effect i under drug state s (0: not acting).
func severity(s *drug.State, i int) int32 {
	e := &effects[i]
	switch {
	case !e.withdraw:
		return s.HighOn(e.drug)
	case s.Withdrawing(e.drug):
		return 1000
	}
	return 0
}

// affected reports a hard drug's high or withdrawal in s.
func affected(s *drug.State) bool {
	for i := range effects {
		if severity(s, i) > 0 {
			return true
		}
	}
	return false
}

// syncEffects brings the hard drugs' conditions on b in step with s; it
// reports whether one came or went.
func syncEffects(b *body.Body, s *drug.State, now uint64) (changed bool) {
	for i := range effects {
		changed = body.SetDrugEffect(b, effects[i].cond, severity(s, i), now) || changed
	}
	return changed
}

// split parts kinds, which are in the drugs' order, into the older drugs and
// the craftable hard ones.
func split(kinds []item.Kind) (mild, hard []item.Kind) {
	i := slices.IndexFunc(kinds, drug.Hard)
	if i < 0 {
		return kinds, nil
	}
	return kinds[:i:i], kinds[i:]
}

// assignHard sends id to a craftable hard drug for fun. It looks once an hour,
// not on the older drugs' turns, and leaves no Retry whatever fails: a colony
// that has none of them, or none within reach, runs as if they did not exist.
func (d Drugs) assignHard(id entity.EntityID, s *drug.State, now uint64) bool {
	if s.Policy != drug.Unrestricted || !d.hourly(id, now) {
		return false
	}
	if _, craving := s.Craving(); craving {
		return false
	}
	_, hard := split(d.kinds(id, s, d.h.Minds.Joy(id) < recreation.Bored, 0, false, now))
	started, _, _ := d.take(id, d.careful(id, s, hard, now), now)
	return started
}

// careful drops the kinds that id, whose state is s, does not take of its own
// accord nor get as a gift for now, because a dose on top of the overdose in
// its blood could reach the major stage: a craftable hard drug, and any other
// that adds overdose once id has ever taken a hard one. For who never did the
// older drugs are as they were, and doses the player orders are not held back.
// The overdose only falls between doses, so this never flaps.
// Original tuning.
func (d Drugs) careful(id entity.EntityID, s *drug.State, kinds []item.Kind, now uint64) []item.Kind {
	b := d.h.Bodies.Body(id)
	if len(kinds) == 0 || b == nil || b.Overdose() == 0 {
		return kinds
	}
	took := s.TookHard(now)
	return slices.DeleteFunc(kinds, func(k item.Kind) bool {
		def, _ := drug.DefOf(k)
		return (took || drug.Hard(k)) && def.OverdoseMax > 0 && b.Overdose()+def.OverdoseMax >= body.OverdoseMajorAt
	})
}
