// SPDX-License-Identifier: GPL-3.0-only

package behavior

// PawnOpinionPair selects one directed native resident relationship.
type PawnOpinionPair struct {
	Pawn, Other uint64
}

// PawnOpinionWitness is exactly the selected PawnOpinion row of the
// original pawn's Social.Opinions, with its owning pawn ID.
type PawnOpinionWitness struct {
	Pawn    uint64
	Opinion PawnOpinion
}

// PawnOpinionsProbe reads requested pairs of visible local residents in
// order at the current observation. A missing endpoint is not neutral
// opinion; an unavailable selection returns false. No interaction history.
type PawnOpinionsProbe interface {
	PawnOpinions(mapID uint32, pairs []PawnOpinionPair) ([]PawnOpinionWitness, bool)
}
