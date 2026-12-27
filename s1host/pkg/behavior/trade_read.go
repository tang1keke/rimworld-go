// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

import "rimworld-go/internal/application/game/tradeview"

// TradeStackView is one physical colony stack eligible for a native trade
// route. Membership in Inventory.Stockpile or Inventory.Beacon records the
// native reach rule; Reserved and Unclaimed are reported, not policy-filtered.
type TradeStackView struct {
	ID       uint64
	Kind     string
	KindID   uint8 // the native item kind number (what a trade offer's Kind is)
	Category string
	Building string
	// BuildingID is the numeric construction kind of a crated building
	// (0 otherwise): the "kind/building" of a ProposeTrade offer.
	BuildingID uint8
	Qty        int
	// Unclaimed part versus native whole/count reservations on this exact
	// physical stack. Aggregate StockpileCounts/BeaconCounts remain total
	// actual inventory, not a grant to sell already claimed quantities.
	FreeCount, ReservedCount int
	X, Y                     int
	UnitValue                int
	Stuff                    string
	Quality                  int
	Wear                     int
	Unclaimed                bool
	Reserved                 bool
	GiftIndividual           bool
}

// TradeCountView is a deterministic aggregate by item kind.
type TradeCountView struct {
	Kind   string
	KindID uint8
	Qty    int
}

// TradeInventoryView separates physical caravan stockpile reach from
// orbital trade-beacon reach. The lists contain detached physical stacks.
type TradeInventoryView struct {
	Stockpile       []TradeStackView
	StockpileCounts []TradeCountView
	Beacon          []TradeStackView
	BeaconCounts    []TradeCountView
}

// TradeApparelView is the actual condition and insulation of one native
// trader stock option (ordinary delivery or an individually identified lot).
type TradeApparelView struct {
	Profile   ApparelProfile
	Condition ItemCondition
}

// TradeStockLotView is a detailed item already held by a trader.
type TradeStockLotView struct {
	ID         uint64
	Kind       string
	KindID     uint8
	Building   string
	BuildingID uint8
	Qty        int
	UnitValue  int
	Stuff      string
	Quality    int
	Wear       int
	Apparel    *TradeApparelView `json:",omitempty" cbor:",omitempty"`
}

// TradeStockLineView preserves native stock-line and lot order.
type TradeStockLineView struct {
	Kind        string
	KindID      uint8
	Name        string
	Category    string
	Building    string
	BuildingID  uint8
	Qty         int
	OrdinaryQty int
	UnitValue   int
	Lots        []TradeStockLotView
	// The physical default stack delivered by an ordinary-goods purchase.
	Apparel *TradeApparelView `json:",omitempty" cbor:",omitempty"`
}

// TradeStockView is a detached copy of the native trader stock.
type TradeStockView struct {
	Kind   string
	Silver int
	Lines  []TradeStockLineView
}

// TradeCaravanView is one live native trader visitor.
type TradeCaravanView struct {
	// Origin is "ordinary" or "radio" for witnessed creation; empty means
	// historical/unknown (never infer a request from faction or timing).
	Origin          string `json:"Origin,omitempty" cbor:"Origin,omitempty"`
	RequestProvider string `json:"RequestProvider,omitempty" cbor:"RequestProvider,omitempty"`
	RequestID       uint64 `json:"RequestID,omitempty" cbor:"RequestID,omitempty"`
	// RequestTick is the original native application tick, not the retry deadline.
	RequestTick uint64 `json:"RequestTick,omitempty" cbor:"RequestTick,omitempty"`
	TraderID    uint64
	// GroupID is the visit group the caravan came as (its arrival record);
	// Members are its pawns.
	GroupID     uint64
	Members     []uint64
	Name        string
	FactionID   int
	FactionName string
	FactionType string
	Goodwill    int
	Relation    string
	Kind        string
	KindLabel   string
	X, Y        int
	HoursLeft   int
	Silver      int
	Stock       TradeStockView
}

// TradeDeliveryStack is a positive physical arrival recorded by the
// actual native stack merge/spill owner, not the pod's planned contents.
type TradeDeliveryStack struct {
	Stack uint64
	Kind  string
	Qty   int
}

// OrbitalDeliveryView is the existing trade pod's immutable request
// identity and actual landing evidence. Old/player/quest pods without
// an original provider/request never acquire a synthetic request ID.
type OrbitalDeliveryView struct {
	Provider                                    string
	Request, RequestTick, Buyer, ShipUntil, Due uint64
	X, Y                                        int
	Landed                                      bool
	Cargo                                       []TradeCountView
	Delivered                                   []TradeDeliveryStack
	Offer                                       string
	Silver                                      int
	Sold                                        []TradeCountView
}

// TradeCommsReadModel is a detached snapshot of native trade and radio
// facts. It contains no S1 policy state, reserve thresholds, receipts, or
// settlement logic; all transaction decisions remain native commands.
type TradeCommsReadModel struct {
	Tick uint64

	Inventory TradeInventoryView
	Caravans  []TradeCaravanView

	TradeStatus          tradeview.Orbital
	TradeStatusAvailable bool
	OrbitalInRange       bool
	OrbitalStock         TradeStockView
	OrbitalUntil         uint64                `json:",omitempty" cbor:",omitempty"`
	OrbitalDeliveries    []OrbitalDeliveryView `json:",omitempty" cbor:",omitempty"`

	Trade         tradeview.Trade
	TradeOpen     bool
	TradeTraderID uint64
	// TradeNegotiator is the colonist trading in the open session (0 none).
	TradeNegotiator uint64

	// PendingCaravans and PendingAid are the radio requests: the faction
	// asked and the tick it arrives. PendingAid lists every aid group of the
	// map, the ones already here (Here) included.
	PendingCaravans, PendingAid []TradeRequestView

	Comms     tradeview.Comms
	CommsOpen bool

	// RadioConsoleIDs is the visible native building roster for radio consoles,
	// including unpowered consoles. Known distinguishes a witnessed empty roster
	// from older sources that did not expose this census.
	RadioConsoleIDsKnown bool     `json:"RadioConsoleIDsKnown,omitempty" cbor:"RadioConsoleIDsKnown,omitempty"`
	RadioConsoleIDs      []uint64 `json:"RadioConsoleIDs,omitempty" cbor:"RadioConsoleIDs,omitempty"`
	// The same visible Native radio/beacon roster and physical building fields
	// used by trade policy, without paging unrelated buildings.
	RadioFacilitiesKnown bool
	RadioFacilities      []TradeFacilityView
}

// TradeFacilityView is a compact physical projection, not an admission result.
type TradeFacilityView struct {
	ID                                             uint64
	Build                                          string
	X, Y                                           int
	Powered, Deconstruct, Ruin, Hostile, Uninstall bool
}

// TradeRequestView is a requested caravan or military aid group on its way.
type TradeRequestView struct {
	// Origin is "ordinary" or "radio" for witnessed creation; empty means
	// historical/unknown (never infer a request from faction or timing).
	Origin          string `json:"Origin,omitempty" cbor:"Origin,omitempty"`
	RequestProvider string `json:"RequestProvider,omitempty" cbor:"RequestProvider,omitempty"`
	RequestID       uint64 `json:"RequestID,omitempty" cbor:"RequestID,omitempty"`
	// RequestTick is the original native application tick, not the retry deadline.
	RequestTick uint64 `json:"RequestTick,omitempty" cbor:"RequestTick,omitempty"`
	Faction     int
	At          uint64
	// Here: an aid group already on the map.
	Here bool
}

// TradeQuote is what the native settlement would do with a proposed offer
// (nothing is settled or reserved): OK when it would be accepted, else Reject
// says why. SilverCenti is the colony's net silver in hundredths (positive:
// it receives), Goodwill the change a gift would earn; Buy and Sell are the
// goods the colony receives and gives.
type TradeQuote struct {
	OK          bool
	Reject      string
	SilverCenti int
	Silver      int
	Goodwill    int
	Buy, Sell   []TradeCountView
}
