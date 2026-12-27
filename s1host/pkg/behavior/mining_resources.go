// SPDX-License-Identifier: GPL-3.0-only

package behavior

// MiningSiteFact represents an actual ore-bearing, visible ordinary rock or designated map cell,
// or an explicitly requested cell. RockWall includes smoothed rock, while
// Smoothed preserves the existing RockReadView distinction. Hidden cells
// have Visible=false, exactly as the original rock census.
type MiningSiteFact struct {
	Rock
	RockWall   bool
	RoofFlags  uint8
	ClaimOwner uint64
	// HomeDistance is the original home-to-ore work distance (nearest
	// reachable on/adjacent cell; -1 if none). No blocked-target walk guess.
	HomeDistance                       int
	WorkTicks                          int
	ChunkKind                          string
	ChunkCount, ChunkChanceDenominator int
}

type MiningWorkerYield struct {
	Pawn        uint64
	YieldPermil int
	OreYields   []MiningPawnOreYield
}

// MiningSitesPage: channel-less census is ore-bearing rock, visible ordinary rock
// and all native mine marks; a selected channel asks for those exact cells.
// First-page auxiliaries are native yield definitions and positioned pawn
// yield counts. Worker access is the native 96 WorkAllowed/WorkSpot mask.
type MiningSitesPage struct {
	Map                            uint32
	Tick                           uint64
	SourceKnown, AuxiliaryIncluded bool
	HomeX, HomeY                   int
	Rows                           []MiningSiteFact
	OreYields                      []MiningOreYield
	Workers                        []MiningWorkerYield
}

type FrameMaterialSlot struct {
	Key                       uint64
	Kind, Role                string
	Need, Delivered, Incoming int
}

type FrameMaterialState struct {
	Frame uint64
	Slots []FrameMaterialSlot
}

type MaterialFacts struct {
	Map         uint32
	Tick        uint64
	SourceKnown bool
	FreeStock   []MiningMaterialStock
	FrameDemand []MiningMaterialDemand
	Frames      []FrameMaterialState
}

// WoodCutFact distinguishes actual chop-order eligibility from ripe
// maturity and the amount the native cut effect drops today.
type WoodCutFact struct {
	ID                           uint64
	Species                      string
	X, Y                         int
	Tree, Mature, Choppable, Cut bool
	WoodYield, CutWork           int
	ClaimOwner                   uint64
}

type ResourceReadProbe interface {
	MiningSites(mapID uint32, cells []Cell, cursor, limit uint32) (MiningSitesPage, uint32, bool)
	MaterialFacts(mapID uint32) (MaterialFacts, bool)
	WoodCutPage(mapID, cursor, limit uint32) ([]WoodCutFact, uint32, bool)
}
