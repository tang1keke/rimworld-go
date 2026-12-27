// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package behavior

// HaulRead is a detached snapshot of native stack claims, area access,
// storage admission and pack capacity for one pawn. Pawn 0 requests the
// map-wide colony stock view instead. It contains no Game, reservation
// table, zone map, or mutable simulation state.
type HaulRead struct {
	PackCapacityGrams int
	PackUsedGrams     int
	PackRoomGrams     int
	Stacks            []HaulStack
}

// HaulStack is the native state of one map stack. FreeCount is unclaimed by
// any pawn; AvailableToPawn includes the querying pawn's own reservation.
// The reservation breakdown is in item counts, not booleans.
type HaulStack struct {
	ID         uint64
	Kind       string
	X, Y       int
	Quantity   int
	StackLimit int
	// MassGrams is one item's mass (pack room / MassGrams items fit);
	// IsMedicine and IsCorpse classify the kind. IsCorpse includes bones
	// for burial even though native item.Kind.IsCorpse excludes inert bones.
	// RawPenaltyFree: eaten raw without the raw-food penalty; Deliverable:
	// counts toward a trade request (normal quality or better, not tainted).
	RawPenaltyFree, Deliverable  bool
	MassGrams                    int
	IsFood, IsMedicine, IsCorpse bool
	// IsAnimalCorpse: an animal's carcass (IsCorpse also holds a human's).
	IsAnimalCorpse    bool
	FreeCount         int
	CarriedCount      int
	ReservedCount     int
	AvailableToPawn   int
	ReservedForPawn   int
	ReservedForOthers int
	Carrier           uint64
	Forbidden         bool
	Unclaimed         bool
	HaulMarked        bool
	LeftFound         bool
	Stored            bool
	InAllowedArea     bool
	Reachable         bool
	// HomeReachable: the physical stack cell is walkable from the home
	// landing cell. Carried stacks have no physical home access.
	// Fogged: the stack's cell is hidden.
	HomeReachable, Fogged bool
	Storage               HaulStorage
}

// HaulStorage reports native filter/capacity facts for a stack. MatchingRoomCells
// counts cells in filter-matching zones above the source's native re-haul
// priority floor that have physical room; ReservedRoomCells is the subset
// held by a tile reservation. Destination follows the native storage search,
// including allowed-area, capacity, priority and reservation rules.
// Carried stacks use their carrier position and no re-haul priority floor.
type HaulStorage struct {
	FilterAccepted           bool
	TotalRoom                int
	UnreservedRoom           int
	ReachableRoom            int
	MatchingRoomCells        int
	ReservedRoomCells        int
	DestinationFound         bool
	DestinationX             int
	DestinationY             int
	DestinationZone          uint64
	DestinationPriority      int
	DestinationRoom          int
	DestinationInAllowedArea bool
	DestinationReachable     bool
	// AnyDestinationFound: the pawn-free native search (no allowed area, no
	// re-haul priority floor) found a cell; AnyDestinationX/Y is that cell.
	AnyDestinationFound bool
	AnyDestinationX     int
	AnyDestinationY     int
	// Cells lists every storage-zone cell whose filter takes the stack, all
	// priorities, in zone order then native cell order.
	Cells []HaulCell
}

// HaulCell is one storage cell that takes a stack: Room the native free
// room for that stack kind there, Reserved a held tile reservation,
// InAllowedArea the querying pawn's area, Walkable the native walk grid.
type HaulCell struct {
	X, Y           int
	Zone           uint64
	Priority       int
	StackLimit     int
	Slots          int
	OccupiedStacks int
	OccupiedCount  int
	Room           int
	AvailableRoom  int
	Reserved       bool
	ReservedOwner  uint64
	InAllowedArea  bool
	Walkable       bool
	HomeReachable  bool
	Reachable      bool
}

// CargoRecoverySource is the original Game's immutable physical recovery
// identity for exactly one on-map stack. It is not an approval to load a
// caravan; the native RecoverCargoToCaravan command rechecks the same
// source and the actual caravan/route/crew/capacity at execution time.
type CargoRecoverySource struct {
	Map        uint32
	PackageID  uint64
	Holder     uint64
	SourceRoot string
	Kind       string
	Quantity   int
}

// StockProbe supplies whole-map inventory and native storage room on demand.
// MapStock includes carried, forbidden, fogged, found and reserved stacks;
// HaulFacts(map, 0) remains the subset admissible as colony free stock.
// Kind queries use a default stack; ForStack applies its real special filters.
type StockProbe interface {
	MapStock(mapID uint32) (HaulRead, bool)
	StorageForStack(mapID uint32, pawn, stack uint64) (HaulStorage, bool)
	StorageForKind(mapID uint32, pawn uint64, kind string) (HaulStorage, bool)
	// CargoRecoverySource exposes the existing Game-owned source root for
	// an eligible physical map stack, including its actual holder and free
	// quantity. Never synthesize SourceRoot from a label or item name.
	CargoRecoverySource(mapID uint32, packageID uint64) (CargoRecoverySource, bool)
}

// NativeStockPageProbe optionally projects only the requested ordinary
// stock rows in original source order. It grants no additional coverage;
// false retains the historical full-reader path.
type NativeStockPageProbe interface {
	StockFactsPage(mapID, cursor, limit uint32, colony bool) ([]HaulStack, uint32, bool)
	ProductionFactsPage(mapID, cursor, limit uint32) ([]NativeStack, uint32, bool)
}
