// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"rimworld-go/internal/domain/sim/event"
	"slices"
)

// Expeditions is the detached native world-travel, quest and letter read model.
// It contains facts only; providers choose policy and submit native commands.
type Expeditions struct {
	Caravans    []Caravan
	Settlements []Settlement
	SiteMaps    []SiteMap
	MapRequests []MapRequest
	Quests      []Quest
	Letters     []Letter
}

// Caravan is one native caravan and its world-map bookkeeping.
type Caravan struct {
	Origin        *event.JourneyOrigin `json:"Origin,omitempty" cbor:"Origin,omitempty"`
	ID            uint64
	Members       []uint64
	Animals       []uint64
	Home          int
	Out           []int
	Back          bool
	Exiting       []uint64
	Formed        uint64
	NextTalk      uint64
	MapID         uint32
	NextEncounter uint64
	AskLetterID   uint64
	AskFaction    int
	AskKind       string
	AskQuantity   int
	AskUntil      uint64
	Tile          int
	Destination   int
	Path          []int
	Progress      int
	State         string
	FoodDays      int32
	Slowest       int32
	Load          int32
	Mount         int32
	Speed         int32
	Cargo         []CaravanCargo
	ReturnETA     int // native estimate in ticks; ReturnReason is non-empty when unreachable
	ReturnReason  string
}

// CaravanCargo is one physical goods stack carried by a caravan.
type CaravanCargo struct {
	Kind  string
	Count int
	Value int // total market value of the stack
	// Nutrition is one unit's nutrition (native units, 0 inedible); the
	// stack holds Nutrition x Count.
	Nutrition int
}

// Settlement is a native world settlement that caravans may visit.
type Settlement struct {
	Tile      int
	Name      string
	Faction   string
	Relation  string
	Visitable bool
	// Besieged: the colony is attacking its faction (it refuses trade, gifts
	// and talks while it lasts).
	Besieged bool
}

// SiteMap is the native saved bookkeeping for one open world map.
type SiteMap struct {
	Journey        *event.JourneyOrigin `json:"Journey,omitempty" cbor:"Journey,omitempty"`
	JourneyCarrier uint64               `json:"JourneyCarrier,omitempty" cbor:"JourneyCarrier,omitempty"`
	JourneyMixed   bool                 `json:"JourneyMixed,omitempty" cbor:"JourneyMixed,omitempty"`
	ID             uint32
	Kind           string
	Tile           int
	Faction        int
	Opened         uint64
	Expires        uint64
	PackBy         uint64
	ResumeDest     int
	Defeated       bool
	Lump           string
	Cells          []int
	Raided         bool
	Clear          uint64
	Hostile        bool
	Empty          uint8
	Done           uint8
	Routed         uint8
	Land           [2]int
	HasLand        bool
	Quest          uint32
	Foe            int
	Reinforce      uint64
	Reinforced     bool
	// Inventory is what lies on the map while it is open, by item kind.
	Inventory []InventoryRow
}

// MapRequest is one pending native atlas operation, in queue order.
type MapRequest struct {
	Op       string
	Map      uint32
	Kind     string
	Tile     int
	Caravan  uint64
	Lump     string
	Quantity int
	Centre   bool
	Trouble  string
	Faction  int
	Resume   string
	Spot     bool
	X        int
	Y        int
	Quest    uint32
}

// Quest is a native quest with its full parts and reward options.
type Quest struct {
	ID            uint32
	Kind          string
	State         string
	Reason        string
	Giver         int
	Target        int
	Stars         uint8
	Points        int
	OfferedAt     uint64
	AcceptedAt    uint64
	EndedAt       uint64
	AcceptBy      uint64
	Deadline      uint64
	Dismissed     bool
	Chosen        int
	Paid          bool
	OfferLetterID uint64
	Parts         []QuestPart
	Rewards       []QuestReward
}

// QuestPart is one native quest part.
type QuestPart struct {
	Kind   string
	Tile   int
	Map    uint32
	Layout uint8
	Pawn   uint64
	Seed   uint64
	Lines  []QuestLine
	Threat uint8
	Points int
	At     uint64
	Count  int
	Done   bool
}

// QuestLine is a goods line in a quest part or reward.
type QuestLine struct {
	Kind     string
	Quantity int
	Value    int // unit market value in silver
	Building uint8
}

// QuestReward is one native quest reward option.
type QuestReward struct {
	Lines    []QuestLine
	Goodwill int
	PawnSeed uint64
	SiteLoot bool
	Value    int
}

// Letter is the native letter facts used by expedition and quest providers.
type Letter struct {
	ID           uint64
	Tick         uint64
	Until        uint64
	Kind         string
	Request      uint64
	Source       string
	DefaultKey   string
	Provider     string
	JoinPawnID   uint64
	WandererSeed uint64
	Demand       bool
	QuestID      uint32
	ChoiceKeys   []string
	// Title is the letter's title, TextKey its message's catalog key
	// (translation key; "" when it has none) and TextArgs its arguments.
	Title, TextKey string
	TextArgs       []string
}

// RouteEstimate is a native one-way caravan route estimate.
type RouteEstimate struct {
	Tiles       int
	OneWayTicks int
	Reachable   bool
}

// Clone detaches every slice, including nested native projection slices.
func (v Expeditions) Clone() Expeditions {
	out := Expeditions{
		Caravans:    slices.Clone(v.Caravans),
		Settlements: slices.Clone(v.Settlements),
		SiteMaps:    slices.Clone(v.SiteMaps),
		MapRequests: slices.Clone(v.MapRequests),
		Quests:      slices.Clone(v.Quests),
		Letters:     slices.Clone(v.Letters),
	}
	for i := range out.Caravans {
		if v.Caravans[i].Origin != nil {
			o := *v.Caravans[i].Origin
			out.Caravans[i].Origin = &o
		}
		out.Caravans[i].Members = slices.Clone(v.Caravans[i].Members)
		out.Caravans[i].Animals = slices.Clone(v.Caravans[i].Animals)
		out.Caravans[i].Out = slices.Clone(v.Caravans[i].Out)
		out.Caravans[i].Exiting = slices.Clone(v.Caravans[i].Exiting)
		out.Caravans[i].Path = slices.Clone(v.Caravans[i].Path)
		out.Caravans[i].Cargo = slices.Clone(v.Caravans[i].Cargo)
	}
	for i := range out.SiteMaps {
		if v.SiteMaps[i].Journey != nil {
			o := *v.SiteMaps[i].Journey
			out.SiteMaps[i].Journey = &o
		}
		out.SiteMaps[i].Cells = slices.Clone(v.SiteMaps[i].Cells)
	}
	for i := range out.Quests {
		out.Quests[i].Parts = slices.Clone(v.Quests[i].Parts)
		for j := range out.Quests[i].Parts {
			out.Quests[i].Parts[j].Lines = slices.Clone(v.Quests[i].Parts[j].Lines)
		}
		out.Quests[i].Rewards = slices.Clone(v.Quests[i].Rewards)
		for j := range out.Quests[i].Rewards {
			out.Quests[i].Rewards[j].Lines = slices.Clone(v.Quests[i].Rewards[j].Lines)
		}
	}
	for i := range out.Letters {
		out.Letters[i].ChoiceKeys = slices.Clone(v.Letters[i].ChoiceKeys)
	}
	return out
}
