// SPDX-License-Identifier: GPL-3.0-only

package behavior

// ConstructionOptionsWitness is the actual current native material list
// (default first), plus the scenario's Architect entry if present. A known
// definition need not be currently permitted by the scenario.
type ConstructionOptionsWitness struct {
	Build     string
	Known     bool
	Materials []ConstructionMaterial
	Architect *ArchitectOption
}

// BedDemandWitness echoes the caller's exact protected roster and the
// native bed demand for it. Protection/ownership is supplied by the caller;
// this read does not grant any protection or admission authority.
type BedDemandWitness struct {
	Protected []uint64
	Demand    int
	// Independent native observation of local sheltered and safe capacity.
	SafeSleepResidents []uint64 `json:",omitempty" cbor:",omitempty"`
	ShelterDeficit     int      `json:",omitempty" cbor:",omitempty"`
	SafeSleepDeficit   int      `json:",omitempty" cbor:",omitempty"`
}
