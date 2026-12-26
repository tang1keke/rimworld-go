// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package body

import "fmt"

// Condition kinds and their definitions (MED-00).
//
// Registration is init-free and deterministic. A phase that adds
// conditions:
//  1. appends its kinds to the const block below, before NumCondKinds
//     (append only: the number is saved);
//  2. writes their definitions as a []CondEntry table in its own file
//     (cond_<phase>.go), e.g. var condsDisease = []CondEntry{{Flu, ...}};
//  3. names that table once in condTables.
//
// condDefs is a fixed array built from condTables during package variable
// initialisation, which the Go spec orders by dependency: no init funcs,
// no maps, no file-order effects. A kind defined twice, CondNone or an
// out-of-range kind panics at start-up, so any test of the package catches
// it; TestEveryCondKindHasDef catches a kind left without a definition.
const (
	// CondNone is no condition.
	CondNone CondKind = iota
	// CondInfection is a wound infection on a part (MED-02, cond_infection.go).
	CondInfection
	// The diseases (MED-04, cond_disease.go): four that race immunity and
	// two parasites cured by tending.
	CondFlu
	CondPlague
	CondMalaria
	CondSleepingSickness
	CondGutWorms
	CondMuscleParasites
	// CondAnesthetic is the anaesthetic after an operation (MED-06,
	// cond_anesthetic.go): it wears off by time.
	CondAnesthetic
	// CondOverdose and CondPainkiller are the drug conditions (MED-07,
	// cond_drug.go): overdose from hard drugs and prophyl, and an acting
	// numbroot painkiller.
	CondOverdose
	CondPainkiller
	// Aging (MED-08, cond_aging.go): five chronic conditions that come
	// with age and stay, artery blockage and carcinoma that grow, and the
	// heart attack (an event condition).
	CondBadBack
	CondCataract
	CondFrail
	CondDementia
	CondHearingLoss
	CondArteryBlockage
	CondCarcinoma
	CondHeartAttack
	// CondFoodPoisoning is food poisoning from a badly cooked meal (WS-M,
	// cond_food.go): it runs its course by time.
	CondFoodPoisoning
	// CondMalnutrition is starvation at 0 % food (FOOD-1,
	// cond_malnutrition.go): the game steps it by the hour.
	CondMalnutrition
	// CondToxicBuildup is toxins from fallout under the open sky (FOOD-6,
	// cond_toxic.go): the game steps it by the hour.
	CondToxicBuildup
	// Temperature exposure (TEMP-3, cond_frostbite.go): hypothermia, the
	// insects' hypothermic slowdown (its stages without the death) and
	// heatstroke, set by the game from its exposure severities. Frostbite
	// is a wound (body.Frostbite). The TEMP-0 contract's CondFrostbite
	// slot became CondHypothermia (never saved before TEMP-3).
	CondHypothermia
	CondHypothermicSlowdown
	CondHeatstroke
	// CondCryptosleepSickness is the daze after a stasis casket (AX-9,
	// cond_crypto.go): it wears off by time.
	CondCryptosleepSickness
	CondAsthma     // wiki: Ailments (treatable chronic lung condition)
	CondAlzheimers // wiki: Ailments (progressive brain condition)
	// The hard drugs on the body (MED-15, cond_high.go): three highs and two
	// withdrawals, kept in step with the drug state.
	CondAshFlakeHigh
	CondSilverdustHigh
	CondBattleTonicHigh
	CondRefinedLeafWithdrawal
	CondBattleTonicWithdrawal
	// NumCondKinds counts the kinds (keep last).
	NumCondKinds
)

// CondEntry is one kind's definition in a phase's table.
type CondEntry struct {
	Kind CondKind
	Def  CondDef
}

// condTables lists every phase's definition table (one line per phase).
var condTables = [][]CondEntry{condsInfection, condsDisease, condsAnesthetic, condsDrug, condsAging, condsFood, condsMalnutrition, condsToxic,
	condsFrostbite, condsCrypto, condsHigh}

// condDefs is every kind's definition, indexed by kind.
var condDefs = buildCondDefs(condTables)

// buildCondDefs merges the tables into one array indexed by kind.
func buildCondDefs(tables [][]CondEntry) [NumCondKinds]CondDef {
	var out [NumCondKinds]CondDef
	seen := [NumCondKinds]bool{}
	for _, t := range tables {
		for _, e := range t {
			if e.Kind == CondNone || e.Kind >= NumCondKinds {
				panic(fmt.Sprintf("body: condition kind %d out of range", e.Kind))
			}
			if seen[e.Kind] {
				panic(fmt.Sprintf("body: condition kind %d defined twice", e.Kind))
			}
			seen[e.Kind] = true
			out[e.Kind] = e.Def
		}
	}
	return out
}
