// SPDX-License-Identifier: GPL-3.0-only

package behavior

import (
	"strings"
	"unicode/utf8"
)

// TradeQuoteRequest is one exact physical native quote selection. Trader
// zero explicitly selects the orbital ship, never a nearby caravan.
type TradeQuoteRequest struct {
	Buyer, Trader uint64
	Gift          bool
	Offer         string
}

// TradeQuoteResult retains request order and identity even for unavailable
// sources. Known distinguishes visible native identities from unknown pairs;
// Available is the actual native TradeQuote bool. A preview is not permission
// to settle. SessionMatch additionally proves the original open session.
type TradeQuoteResult struct {
	TradeQuoteRequest
	Known, Available, SessionMatch bool
	Quote                          *TradeQuote `json:",omitempty" cbor:",omitempty"`
	// Basis is an optional versioned fingerprint of the complete native
	// quote input, independent of the offer text and observation Tick.
	// Only compare within authenticated same-map/epoch source continuity.
	// Never use this as settlement authority or a session-lifetime proof.
	Basis string `json:",omitempty" cbor:",omitempty"`
	// ReviewBasis binds the shared exact market input and the complete
	// visible home-resident quote-eligibility/terms census. Unlike Basis
	// it does not depend on the requested buyer. Continuations still need
	// authenticated same-map/epoch source, the exact current candidate
	// ordering and session, and a fresh individual quote for settlement.
	ReviewBasis string `json:",omitempty" cbor:",omitempty"`
}

const TradeQuoteSelectionMax = 16
const TradeQuoteChannelMax = 2065

func ValidTradeQuoteRequests(requests []TradeQuoteRequest) bool {
	if len(requests) == 0 || len(requests) > TradeQuoteSelectionMax {
		return false
	}
	seen := make(map[TradeQuoteRequest]bool, len(requests))
	size := 13
	for _, r := range requests {
		if r.Buyer == 0 || len(r.Offer) == 0 || len(r.Offer) > 2048 || !utf8.ValidString(r.Offer) || strings.IndexByte(r.Offer, 0) >= 0 || seen[r] {
			return false
		}
		seen[r] = true
		size += 19 + len(r.Offer)
	}
	return size <= TradeQuoteChannelMax
}

// TradeQuoteSelectionProbe reads the entire bounded list in one original
// selected-map observation. It never opens a session or makes a policy choice.
type TradeQuoteSelectionProbe interface {
	TradeQuoteSelection(mapID uint32, requests []TradeQuoteRequest) ([]TradeQuoteResult, bool)
}
