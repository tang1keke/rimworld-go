// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import (
	"encoding/json"
	"strings"

	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/look"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// LegacySave is a save written before selected modules owned part of it.
type LegacySave struct {
	Version int
	Stream  []byte
}

// LegacyCommand is a command an older save queued for a module.
type LegacyCommand struct {
	Kind    uint16
	Payload []byte
}

// LegacyState is what a module takes from an older save.
type LegacyState struct {
	State     []byte
	Commands  []LegacyCommand
	Providers []ProviderState
}

// ProviderState is one provider's opaque state at its own StateVersion.
type ProviderState struct {
	ID      string
	Version uint32
	Data    []byte
}

// LegacyReader reads a module's part of an older save.
type LegacyReader func(LegacySave) (LegacyState, error)

// IngredientGuard is an immutable single-object witness on a one-run bill.
type IngredientGuard struct {
	Stack                      uint64
	Kind                       string
	HP, MaxHP                  int
	Quality, Stuff             string
	Tainted, Rotten, Unclaimed bool
	CorpsePawn                 uint64
	CorpseOrigin               string
}

const guardedBillPrefix = "guarded-bill:"

// EncodeIngredientGuard encodes a guarded bill witness for AddBill.Name.
func EncodeIngredientGuard(g IngredientGuard) string {
	b, _ := json.Marshal(g)
	return guardedBillPrefix + string(b)
}

// DecodeIngredientGuard accepts only a complete canonical witness.
func DecodeIngredientGuard(s string) (g IngredientGuard, ok bool) {
	body, ok := strings.CutPrefix(s, guardedBillPrefix)
	if !ok || len(body) > 1024 || json.Unmarshal([]byte(body), &g) != nil || g.Stack == 0 || g.Kind == "" || EncodeIngredientGuard(g) != s {
		return IngredientGuard{}, false
	}
	return g, true
}

// MatchesCondition checks a stack against the physical fields of g.
func (g IngredientGuard) MatchesCondition(book item.Book, st item.Stack) bool {
	if st.Qty != 1 || st.Forbidden || g.Kind != book.Name(st.Kind) || g.HP != st.HP() || g.MaxHP != st.MaxHP() || g.Tainted != st.Tainted() || g.Rotten != st.Rotten() || g.Unclaimed != st.Unclaimed {
		return false
	}
	var quality, stuff string
	if st.MaxHP() != 0 {
		if q, ok := st.QualityLevel(); ok {
			quality = q.String()
		}
		if m := st.StuffOfStack(); m != 0 && item.MadeFrom(st.Kind) != 0 {
			stuff = m.String()
		}
	}
	return g.Quality == quality && g.Stuff == stuff
}

// GuardedBillRemoval pins the exact completed one-shot bill row.
type GuardedBillRemoval struct {
	Row, Revision uint64
	Guard         IngredientGuard
	InvalidInput  bool `json:",omitempty"`
}

const guardedRemovePrefix = "guarded-remove:"

// EncodeGuardedBillRemoval encodes a guarded bill removal witness.
func EncodeGuardedBillRemoval(w GuardedBillRemoval) string {
	b, _ := json.Marshal(w)
	return guardedRemovePrefix + string(b)
}

// DecodeGuardedBillRemoval accepts only a complete canonical witness.
func DecodeGuardedBillRemoval(s string) (w GuardedBillRemoval, ok bool) {
	body, ok := strings.CutPrefix(s, guardedRemovePrefix)
	if !ok || len(body) > 1200 || json.Unmarshal([]byte(body), &w) != nil || w.Row == 0 || w.Revision == 0 || w.Guard.Stack == 0 || w.Guard.Kind == "" || EncodeGuardedBillRemoval(w) != s {
		return GuardedBillRemoval{}, false
	}
	return w, true
}

// ConfigMutation resolves an applied command to its map, owner and edit.
type ConfigMutation struct {
	Map     uint32
	Owner   uint64
	Edit    command.ConfigEdit
	Command Command
}

// Configuration is a detached map configuration read with recent edit stamps.
type Configuration struct {
	Map       uint32
	Tick      uint64
	Benches   []BenchConfig
	Pens      []NativePenConfig
	Troughs   []TroughConfig
	Mutations []ConfigMutation
}

// BenchBill is one bench bill row in Configuration, keeping the Guard field.
type BenchBill struct {
	Guard              IngredientGuard
	Identity, Revision uint64
	Recipe             recipe.ID
	Mode               recipe.Mode
	Target             int
	Done               int
	Suspended          bool
	Waiting            bool
	Store              recipe.StoreMode
	Zone               uint64
	Radius             int
	SkillMin, SkillMax uint8
	Worker             entity.EntityID
	UnpauseAt          int
	Forbid             []item.Kind
	SearchAt           uint64
	Stuff              item.Kind
	Source             uint64
}

// BenchConfig is one production bench in Configuration.
type BenchConfig struct {
	NoDefaultBills     bool `json:",omitempty" cbor:",omitempty"`
	ID                 entity.EntityID
	Kind               construction.Kind
	X, Y               int
	WorkSpot           [2]int
	HasWorkSpot        bool
	Bills              []BenchBill
	LastEdit           command.ConfigEdit
	InvalidGuardedRows []uint64 `json:",omitempty" cbor:",omitempty"`
}

// NativePenSpecies is one penned species' acceptance in PenSettings.
type NativePenSpecies struct {
	Key                 string
	Allow, Male, Female bool
}

// PenSettings is a pen marker's configuration in PenView.
type PenSettings struct {
	Species []NativePenSpecies
	AutoCut []string
}

// PenView is one pen's geometry, settings and feed totals.
type PenView struct {
	ID                                     entity.EntityID
	X, Y                                   int
	Name                                   string
	Enclosed                               bool
	Bits                                   []uint64
	Settings                               PenSettings
	Animals                                int
	Troughs                                []entity.EntityID
	GrazePerDay, DemandPerDay, TroughStock int
}

// NativePenConfig is one pen in Configuration.
type NativePenConfig struct {
	PenView
	LastEdit  command.ConfigEdit
	Occupants []entity.EntityID
}

// TroughConfig is one feeding trough in Configuration.
type TroughConfig struct {
	ID, Pen     entity.EntityID
	X, Y        int
	Filter      uint8
	Initialized bool
	LastEdit    command.ConfigEdit
}

// TradeView is the open trade session view with SessionID and Book preserved.
type TradeView struct {
	SessionID                   uint64 `json:",omitempty" cbor:",omitempty"`
	Book                        item.Book
	Trader, TraderKind, Faction string
	FactionID                   int
	FactionType                 faction.Type
	Orbital                     bool
	HoursLeft                   int
	Negotiator                  entity.EntityID
	NegotiatorName              string
	Social                      int
	PriceModPct                 int
	Goodwill                    int
	ColonySilver                int
	TraderSilver                int
	Rows                        []TradeRow
	GiftRows                    []TradeRow
	Reason                      string
}

// TradeRow is one row of TradeView.
type TradeRow struct {
	Kind, Label, Category string
	ColonyQty, TraderQty  int
	BuyC, SellC           int
	GiftC                 int
	StackID               uint64
	WillBuy, WillSell     bool
}

// CommsView is the open comms session view at a radio console.
type CommsView struct {
	Operator     entity.EntityID
	OperatorName string
	Console      entity.EntityID
	Factions     []CommsFaction
	Orbital      OrbitalView
	BeaconSilver int
}

// CommsFaction is one faction row in CommsView.
type CommsFaction struct {
	ID          int
	Name        string
	Type        string
	FactionType faction.Type
	Goodwill    int
	Relation    string
	Gift        CommsAction
	Caravan     CommsAction
	Aid         CommsAction
}

// CommsAction is one comms action in CommsFaction.
type CommsAction struct {
	Allowed bool
	Cost    int
	Reason  string
}

// OrbitalView is the orbital trader status in radio range.
type OrbitalView struct {
	Present          bool
	Ship, Kind       string
	HoursLeft        int
	CallOK           bool
	CallReason       string
	CaravanVisiting  bool
	CaravanFaction   string
	CaravanHoursLeft int
}

// MaxVisitorPeople is the most people one visitor group payload names.
const MaxVisitorPeople = 8

// VisitorPerson is one visitor's identity in a visitor_group payload.
type VisitorPerson struct {
	First      string                  `json:"first,omitempty"`
	Nick       string                  `json:"nick,omitempty"`
	Last       string                  `json:"last,omitempty"`
	Sex        string                  `json:"sex,omitempty"`
	AgeYears   int                     `json:"age_years,omitempty"`
	Childhood  string                  `json:"childhood,omitempty"`
	Adulthood  string                  `json:"adulthood,omitempty"`
	Traits     []string                `json:"traits,omitempty"`
	Skills     map[string]VisitorSkill `json:"skills,omitempty"`
	Look       *look.Look              `json:"look,omitempty"`
	ExistingID uint64                  `json:"existing,omitempty"`
}

// VisitorSkill is a skill's level (0..20) and passion (0..2).
type VisitorSkill struct {
	Level   uint8 `json:"level"`
	Passion uint8 `json:"passion,omitempty"`
}

// VisitorPayload is the JSON a visitor_group FireIncident carries in Payload.
type VisitorPayload struct {
	People     []VisitorPerson `json:"people"`
	StayTicks  uint64          `json:"stay_ticks,omitempty"`
	ColonyFood bool            `json:"colony_food,omitempty"`
}
