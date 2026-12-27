// SPDX-License-Identifier: GPL-3.0-only

package behavior

// CombatPositionRequest selects an existing pair and one explicit candidate
// standing cell. Native source contract for owner review only: this is not
// yet a public modapi facet, command grant, or a planner-selected tactic.
type CombatPositionRequest struct {
	Pawn, Target uint64
	Destination  Cell
}

// CombatPositionWitness correlates a current pair with a conditional exact
// candidate route and frozen-target attack geometry from the same native
// source. Route nil is unknown; a known negative has no attack geometry.
// The current pair is separate from prospective geometry, so an old attack
// job's warmup cannot count as the fresh attack after a movement order.
type CombatPositionWitness struct {
	Request            CombatPositionRequest
	MapID              uint32
	Tick, Revision     uint64
	Current            CombatPairWitness
	Route              *CombatApproach
	RouteRefusal       string
	Outgoing, Incoming *CombatAttackFact
}
