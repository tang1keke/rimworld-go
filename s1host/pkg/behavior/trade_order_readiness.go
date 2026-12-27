// SPDX-License-Identifier: GPL-3.0-only

package behavior

// TradeOrderPair selects a current local resident and an original native
// trader or radio console. The two entity IDs are not interchangeable.
type TradeOrderPair struct{ Pawn, Target uint64 }

// TradeOrderReadiness is a current native order admission and physical path,
// not a promise of a later transaction or an autonomous policy decision.
type TradeOrderReadiness struct {
	Pawn, Target                   uint64
	Known, Ready                   bool
	Reason                         string
	Order                          uint8
	From, TargetCell, JobCell, End Cell
	Path                           []Cell
	// The exact pre-open Native TradePreview is independent of path/order admission.
	PreviewKnown     bool `json:",omitempty" cbor:",omitempty"`
	PreviewAvailable bool `json:",omitempty" cbor:",omitempty"`
}

type TradeOrderReadinessProbe interface {
	TradeOrderReadiness(mapID uint32, pairs []TradeOrderPair) ([]TradeOrderReadiness, bool)
}
