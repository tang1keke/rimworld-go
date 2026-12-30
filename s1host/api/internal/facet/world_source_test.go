// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/faction"
	qd "rimworld-go/internal/domain/quest"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/caravan"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

func tradeQuoteSelector(reqs ...behavior.TradeQuoteRequest) []byte {
	b := append(make([]byte, 8), "TQ01"...)
	b = append(b, byte(len(reqs)))
	for _, req := range reqs {
		r := binary.LittleEndian.AppendUint64(nil, req.Buyer)
		r = binary.LittleEndian.AppendUint64(r, req.Trader)
		if req.Gift {
			r = append(r, 1)
		} else {
			r = append(r, 0)
		}
		r = append(r, req.Offer...)
		b = binary.LittleEndian.AppendUint16(b, uint16(len(r)))
		b = append(b, r...)
	}
	return b
}

func worldPairSelector(pairs ...behavior.TradeOrderPair) []byte {
	var out []byte
	for _, p := range pairs {
		out = binary.LittleEndian.AppendUint64(out, p.Pawn)
		out = binary.LittleEndian.AppendUint64(out, p.Target)
	}
	return out
}

func routeSelector(member uint64, dest int) []byte {
	out := binary.LittleEndian.AppendUint64(nil, member)
	return binary.LittleEndian.AppendUint64(out, uint64(dest))
}

func nearFreeTile(t *testing.T, g *game.Game) int {
	t.Helper()
	p := game.S1WorldPlanet(g)
	home := game.S1ColonyTile(g)
	for _, nb := range p.Neighbours(home) {
		if int(nb) != home && p.Settlement[nb] < 0 && len(p.Route(home, int(nb))) == 2 {
			return int(nb)
		}
	}
	t.Fatal("no free neighbour tile")
	return -1
}

func TestWorldVisitsQuestsLettersAndOpenCaravans(t *testing.T) {
	g := setupColony(t, true, 1)
	w := watchOver(colony{t, g, game.S1CurrentMap(g)}, worldGroups()...)

	// Caravans family stays open (needs travel/read.CaravanFacts) and must be
	// reported in Unknown, never filled with an empty list.
	all := modapi.ObservationFamilyMask(modapi.ObservationFacetVisitsWorld)
	batch := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetVisitsWorld, Families: all}}, 128)
	if batch.Epoch == 0 || batch.Unknown[0] != nativeObsWorldCaravans {
		t.Fatalf("expected only Caravans unknown, got epoch=%d unknown=%x", batch.Epoch, batch.Unknown)
	}

	r := w.whole(modapi.ObservationFacetVisitsWorld, nativeObsWorldQuests|nativeObsWorldLetters)
	hx, hy := game.S1Home(g)
	if _, err := g.SpawnStack(item.Wood, 5, hx, hy); err != nil {
		t.Fatal(err)
	}
	r.changed("a stack")

	g.Enqueue(command.Command{Kind: command.DevOfferQuest, Index: int(qd.Camp)})
	g.Step(1)
	r.changed("quest offered", "Expeditions.Letters", "Expeditions.Quests")
	quest := func() behavior.Quest {
		t.Helper()
		var quests []behavior.Quest
		if err := cbor.Unmarshal(r.was["Expeditions.Quests"], &quests); err != nil || len(quests) != 1 {
			t.Fatalf("quests %+v, %v", quests, err)
		}
		return quests[0]
	}
	q := quest()
	if q.OfferLetterID == 0 {
		t.Fatalf("missing offer letter: %+v", q)
	}
	g.Enqueue(command.Command{Kind: command.DismissLetter, Target: q.OfferLetterID})
	g.Step(1)
	r.changed("offer letter dismissed", "Expeditions.Letters", "Expeditions.Quests")
	if left := quest(); left.OfferLetterID != 0 {
		t.Fatalf("the dismissed letter is still named: %+v", left)
	}
	g.Enqueue(command.Command{Kind: command.AcceptQuest, Index: int(q.ID), Count: 0})
	g.Step(1)
	r.read()
	if now := quest(); now.State == q.State {
		t.Fatalf("accepted: %+v", now)
	}
}

// wholeRead is a read of families that are sent whole each time.
type wholeRead struct {
	w   *watched
	at  modapi.FacetFamilies
	was map[string]cbor.RawMessage
}

func (w *watched) whole(facet modapi.FacetID, families modapi.FamilyMask) *wholeRead {
	w.Helper()
	r := &wholeRead{w: w, at: modapi.FacetFamilies{Facet: facet, Families: families}}
	r.read()
	return r
}

func (r *wholeRead) read() {
	r.w.Helper()
	page := r.w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{r.at}, 8)
	if len(page.Rows) != 1 || page.Unknown[0] != 0 || page.FullOnlyFamilies != r.at.Families || page.WriterFamilies != 0 {
		r.w.Fatalf("whole read: %+v", page)
	}
	r.was = raw(r.w.T, page.Rows[0])
}

// changed reads again; the fields named must differ from the last read, and only they.
func (r *wholeRead) changed(when string, fields ...string) {
	r.w.Helper()
	was := r.was
	r.read()
	var got []string
	for name, v := range r.was {
		if !bytes.Equal(v, was[name]) {
			got = append(got, name)
		}
	}
	if slices.Sort(got); !slices.Equal(got, fields) {
		r.w.Errorf("%s: %v changed, want %v", when, got, fields)
	}
}

func TestWorldSelectorsStashStableAndPerson(t *testing.T) {
	g := setupColony(t, true, 1)
	w := watchOver(colony{t, g, game.S1CurrentMap(g)}, worldGroups()...)
	m := game.S1CurrentMap(g)
	pawns := game.S1MapPawnIDs(m)
	if len(pawns) < 3 {
		t.Fatalf("need 3 pawns, got %d", len(pawns))
	}
	a, b, c := pawns[0], pawns[1], pawns[2]

	// Invalid selector is rejected.
	bad := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{
		Facet: modapi.ObservationFacetVisitsWorld, Families: nativeObsWorldPawnMask, Selector: []byte{2},
	}}, 8)
	if bad.Unknown[0] != nativeObsWorldPawnMask || len(bad.Rows) != 0 || bad.More {
		t.Fatalf("bad selector admitted: %+v", bad)
	}

	// Stable stash rejects non-stable families (Health).
	badStable := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{
		Facet: modapi.ObservationFacetVisitsWorld, Families: nativeObsWorldPawnHealth, Selector: modapi.ObservationWorldStashStableSelector(),
	}}, 8)
	if badStable.Unknown[0] != nativeObsWorldPawnHealth || len(badStable.Rows) != 0 {
		t.Fatalf("stable stash granted health: %+v", badStable)
	}

	// One-person selector starts empty while pawn is on map.
	personScope := w.lane(modapi.FacetFamilies{
		Facet:    modapi.ObservationFacetVisitsWorld,
		Families: nativeObsWorldPawnPresence,
		Selector: modapi.ObservationWorldPersonSelector(uint64(a)),
	})
	if len(personScope.rows) != 0 {
		t.Fatalf("on-map person present: %+v", personScope.rows)
	}

	// Stable stash starts empty.
	stableScope := w.lane(modapi.FacetFamilies{
		Facet:    modapi.ObservationFacetVisitsWorld,
		Families: modapi.ObservationWorldStashStableFamilies(),
		Selector: modapi.ObservationWorldStashStableSelector(),
	})
	if len(stableScope.rows) != 0 {
		t.Fatalf("empty stash had rows: %+v", stableScope.rows)
	}

	// Send pawn a on a caravan -> stashed off-map on map 0.
	dest := nearFreeTile(t, g)
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(a), Count: dest})
	var cid uint64
	stepUntil(t, g, 12000, "caravan departure", func() bool {
		if ws := game.S1WorldSt(g); ws != nil {
			for _, cv := range game.S1WorldStateCaravans(ws) {
				if slices.Contains(cv.C.Members, uint64(a)) && observationWorldPawnPresent(g, a) {
					cid = cv.C.ID
					return true
				}
			}
		}
		return false
	})
	if cid == 0 {
		t.Fatal("caravan did not depart")
	}

	// Person selector receives a true Delta for a's departure.
	pRows := personScope.expect("departed person", wantRow{a, nativeObsWorldPawnPresence, false})
	if pRows[0]["WorldPawns.State"] != "caravan" || pRows[0]["WorldPawns.Stashed"] != true || pRows[0]["WorldPawns.CaravanID"] != cid {
		t.Fatalf("departed person fields: %+v", pRows[0])
	}
	personScope.expect("quiet departed person")

	// Stable stash delivers one row on departure WITHOUT restarting its cursor.
	stableScope.expect("stable stash after departure", wantRow{a, modapi.ObservationWorldStashStableFamilies(), false})
	stableScope.expect("quiet stable stash")

	g.Enqueue(command.Command{Kind: command.RenamePawn, Pawn: uint64(a), Name: command.RenameName("Alpha", "Ali", "One")})
	g.ApplyPending()
	rRows := stableScope.expect("rename stashed pawn", wantRow{a, nativeObsWorldPawnIdentity, false})
	if rRows[0]["WorldPawns.Name"] != "Ali" {
		t.Fatalf("renamed stashed pawn: %+v", rRows[0])
	}

	// Current stash selector (Full-only, bound by stash roster).
	// Also send b & c out to test paged continuation with budget=1.
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprintf("%d,%d", b, c), Count: dest})
	stepUntil(t, g, 12000, "second caravan", func() bool {
		return observationWorldStashPresent(g, 0, b) && observationWorldStashPresent(g, 0, c)
	})
	// Stable stash gets b and c as pure Deltas (no cursor restart).
	stableScope.expect("stable stash b and c", wantRow{b, modapi.ObservationWorldStashStableFamilies(), false}, wantRow{c, modapi.ObservationWorldStashStableFamilies(), false})

	stashRead := []modapi.FacetFamilies{{
		Facet:    modapi.ObservationFacetVisitsWorld,
		Families: nativeObsWorldPawnIdentity | nativeObsWorldPawnHealth,
		Selector: modapi.ObservationWorldStashSelector(),
	}}
	first := w.e.ChangesSince(0, 0, 0, stashRead, 1)
	if !first.More || len(first.Rows) != 1 || first.Rows[0].ID != uint64(a) || first.Unknown[0] != 0 || first.WriterFamilies != 0 {
		t.Fatalf("first stash page: %+v", first)
	}
	// Rename while roster unchanged: paged Full continues cleanly.
	g.Enqueue(command.Command{Kind: command.RenamePawn, Pawn: uint64(b), Name: command.RenameName("Beta", "Bee", "Two")})
	g.ApplyPending()
	second := w.e.ChangesSince(0, first.Epoch, first.To, stashRead, 1)
	if second.From != first.To || !second.More || len(second.Rows) != 1 || second.Rows[0].ID != uint64(b) {
		t.Fatalf("second stash page: %+v", second)
	}
	// Return pawn a home: current-only stash Full restarts, while stable stash
	// delivers a tombstone for a and the rename for b WITHOUT restarting!
	g.Enqueue(command.Command{Kind: command.CaravanReturn, Target: cid})
	stepUntil(t, g, 12000, "caravan return", func() bool { return !observationWorldPawnPresent(g, a) })
	restarted := w.e.ChangesSince(0, second.Epoch, second.To, stashRead, 1)
	if restarted.From != 0 || !restarted.More || len(restarted.Rows) != 1 || restarted.Rows[0].ID != uint64(b) {
		t.Fatalf("stash roster change did not restart Full: %+v", restarted)
	}
	stableScope.expect("stable stash rename b and remove a", wantRow{b, nativeObsWorldPawnIdentity, false}, wantRow{a, modapi.ObservationWorldStashStableFamilies(), true})
	stableScope.expect("quiet stable stash after return")
	// Person selector receives a Tombstone when a returns onto map 0.
	personScope.expect("returned person", wantRow{a, nativeObsWorldPawnPresence, true})
	personScope.expect("quiet after return")
}

func TestWorldTradeStateOpenFamiliesAndReads(t *testing.T) {
	c, gen, console, pawn := orbitalScene(t)
	w := watchOver(c, worldGroups()...)

	// Asking for all families of 67 must leave Clock, Caravans, Orbital,
	// Session (Trade) and Requests in Unknown, and deliver Inventory + Comms.
	all := modapi.ObservationFamilyMask(modapi.ObservationFacetTradeState)
	batch := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeState, Families: all}}, 8)
	wantUnknown := all &^ readable(modapi.ObservationFacetTradeState)
	if batch.Epoch == 0 || batch.Unknown[0] != wantUnknown || len(batch.Rows) != 1 || batch.Rows[0].Families != readable(modapi.ObservationFacetTradeState) {
		t.Fatalf("trade state coverage: unknown=%x want=%x rows=%+v", batch.Unknown, wantUnknown, batch.Rows)
	}
	if bad := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeState, Families: readable(modapi.ObservationFacetTradeState), Selector: []byte{1}}}, 8); bad.Unknown[0] != readable(modapi.ObservationFacetTradeState) || len(bad.Rows) != 0 {
		t.Fatalf("non-empty selector admitted on 67: %+v", bad)
	}

	s := w.whole(modapi.ObservationFacetTradeState, readable(modapi.ObservationFacetTradeState))
	s.changed("quiet start")

	// Inventory changes when a stockpile + silver appears and is reserved/forbidden.
	c.do(command.Command{Kind: command.DesignateStockpile, X: 14, Y: 8, X2: 15, Y2: 8})
	silver := c.stack(item.Silver, 250, 14, 8, nil)
	s.changed("silver in stockpile", "Inventory")
	c.do(command.Command{Kind: command.SetForbidden, Target: uint64(silver), Enabled: true})
	s.changed("forbid silver", "Inventory")
	c.do(command.Command{Kind: command.SetForbidden, Target: uint64(silver)})
	s.changed("allow silver", "Inventory")

	// Comms changes when console loses power and regains power.
	game.S1Fuel(c.g)[gen] = 0
	c.g.Step(120)
	s.changed("console unpowered", "RadioFacilities")

	spec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(c.g)[gen] = spec.CapTicks
	c.g.Step(120)
	s.changed("console powered", "RadioFacilities")

	// Open comms session and a change of goodwill change the radio.
	factions := game.S1Ng1StateFactions(game.S1Ng(c.g))
	b, _ := game.S1MapBldgs(c.m).Get(console)
	c.do(command.Command{Kind: command.Prioritize, Pawn: uint64(pawn), Order: command.OrderUseComms, X: b.X, Y: b.Y})
	stepUntil(t, c.g, 600, "comms open", func() bool { _, ok := c.g.CommsView(); return ok })
	s.changed("comms opened", "Comms", "CommsOpen")
	if len(factions) > 0 {
		for i := range factions {
			if !faction.DefOf(factions[i].Type).Hidden {
				faction.Adjust(&factions[i], 5, "test")
				s.changed("goodwill changed", "Comms")
				break
			}
		}
	}
	c.do(command.Command{Kind: command.CloseComms})
	s.changed("comms closed", "Comms", "CommsOpen")
}

func TestWorldTradeStateGoodwill(t *testing.T) {
	g := setupColony(t, false, 1)
	m := game.S1CurrentMap(g)
	pawn := game.S1MapPawnIDs(m)[0]
	g.SetNeeds(pawn, 1000, 1000)
	hx, hy := game.S1Home(g)
	// Place powered generator + radio console on clear open cells near home.
	grid := game.S1MapGrid(m)
	var cx, cy int
	found := false
	for dy := -8; dy <= 8 && !found; dy++ {
		for dx := -8; dx <= 8 && !found; dx++ {
			x, y := hx+dx, hy+dy
			if !grid.InBounds(x, y) || !grid.InBounds(x+4, y+4) {
				continue
			}
			ok := true
			for oy := range 5 {
				for ox := range 5 {
					if !grid.Walkable(x+ox, y+oy) || game.S1Fogged(g, x+ox, y+oy) {
						ok = false
					}
				}
			}
			if ok {
				cx, cy, found = x, y, true
			}
		}
	}
	if !found {
		t.Fatal("no clear 5x5 patch for radio console")
	}
	if !g.BuildNow(construction.WoodGenerator.String(), "steel", "south", cx, cy) {
		t.Fatal("build generator")
	}
	gen := game.S1LayerBldgAt(g, cx, cy, construction.LayerObject)
	spec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(g)[gen] = spec.CapTicks
	for x := cx; x <= cx+3; x++ {
		g.BuildNow(construction.PowerConduit.String(), "steel", "south", x, cy+2)
	}
	if !g.BuildNow(construction.RadioConsole.String(), "steel", "south", cx+2, cy+3) {
		t.Fatal("build console")
	}
	console := game.S1LayerBldgAt(g, cx+2, cy+3, construction.LayerObject)
	g.Step(120)
	w := watchOver(colony{t, g, m}, worldGroups()...)
	s := w.whole(modapi.ObservationFacetTradeState, nativeObsWorldTradeComms)
	b, _ := game.S1MapBldgs(m).Get(console)
	game.S1MapPositions(m).Set(pawn, game.Position{X: b.X, Y: b.Y + 1})
	g.Enqueue(command.Command{Kind: command.Prioritize, Pawn: uint64(pawn), Order: command.OrderUseComms, X: b.X, Y: b.Y})
	g.ApplyPending()
	stepUntil(t, g, 600, "comms open", func() bool { _, ok := g.CommsView(); return ok })
	s.changed("comms opened", "Comms", "CommsOpen")
	factions := game.S1Ng1StateFactions(game.S1Ng(g))
	adjusted := false
	for i := range factions {
		if !faction.DefOf(factions[i].Type).Hidden && !factions[i].Defeated {
			before := factions[i].Goodwill
			faction.Adjust(&factions[i], 10, "test")
			if factions[i].Goodwill != before {
				adjusted = true
				break
			}
		}
	}
	if !adjusted {
		t.Fatal("no non-hidden faction goodwill changed")
	}
	s.changed("goodwill changed", "Comms")
}

func TestWorldQueryFacetsSelectionAndMissingRows(t *testing.T) {
	// 68 TradeQuote: selection in Delta, computed Full-only; missing trader keeps selection row.
	g, trader := caravanScene(t, 1)
	m := game.S1CurrentMap(g)
	buyer := game.S1MapPawnIDs(m)[0]
	tradeYard(t, g, buyer, 900, 10)
	w := watchOver(colony{t, g, m}, worldGroups()...)

	offer := trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}})
	req1 := behavior.TradeQuoteRequest{Buyer: uint64(buyer), Trader: uint64(trader), Offer: offer}
	req2 := behavior.TradeQuoteRequest{Buyer: uint64(buyer), Trader: ^uint64(0), Offer: offer}
	qMask := nativeObsQuoteSelection | nativeObsQuoteComputed
	qReads := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeQuote, Families: qMask, Selector: tradeQuoteSelector(req1, req2)}}
	p1 := w.e.ChangesSince(0, 0, 0, qReads, 1)
	if !p1.More || p1.Unknown[0] != 0 || len(p1.Rows) != 1 || p1.Rows[0].ID != 1 || p1.Rows[0].Families != qMask || p1.WriterFamilies != nativeObsQuoteSelection || p1.FullOnlyFamilies != nativeObsQuoteComputed {
		t.Fatalf("quote page 1: %+v", p1)
	}
	p2 := w.e.ChangesSince(0, p1.Epoch, p1.To, qReads, 1)
	if p2.From != p1.To || p2.More || p2.Unknown[0] != nativeObsQuoteComputed || len(p2.Rows) != 1 || p2.Rows[0].ID != 2 || p2.Rows[0].Families != nativeObsQuoteSelection {
		t.Fatalf("quote page 2 (missing trader): %+v", p2)
	}
	// Computed-only read for missing trader reports Unknown without emitting a row.
	compOnly := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeQuote, Families: nativeObsQuoteComputed, Selector: tradeQuoteSelector(req2)}}
	co := w.e.ChangesSince(0, 0, 0, compOnly, 4)
	if co.Unknown[0] != nativeObsQuoteComputed || len(co.Rows) != 0 {
		t.Fatalf("computed-only missing quote: %+v", co)
	}
	// Selection-only read continues cleanly across a trade session change and stays idle after.
	selReads := []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeQuote, Families: nativeObsQuoteSelection, Selector: tradeQuoteSelector(req1, req2)}}
	sp1 := w.e.ChangesSince(0, 0, 0, selReads, 1)
	if !sp1.More || len(sp1.Rows) != 1 || sp1.Rows[0].ID != 1 {
		t.Fatalf("selection page 1: %+v", sp1)
	}
	openCaravanTradeSession(t, g, trader)
	sp2 := w.e.ChangesSince(0, sp1.Epoch, sp1.To, selReads, 1)
	if sp2.From != sp1.To || sp2.More || len(sp2.Rows) != 1 || sp2.Rows[0].ID != 2 {
		t.Fatalf("selection page 2 interrupted: %+v", sp2)
	}
	sp3 := w.e.ChangesSince(0, sp2.Epoch, sp2.To, selReads, 1)
	if sp3.From != sp2.To || sp3.To != sp2.To || len(sp3.Rows) != 0 {
		t.Fatalf("selection idle read not a no-op: %+v", sp3)
	}

	// 103 TradeOrderReadiness and 112 CommsPreview: compare missing pair behaviour.
	oc, _, console, pawn := orbitalScene(t)
	ow := watchOver(oc, worldGroups()...)
	sel := worldPairSelector(
		behavior.TradeOrderPair{Pawn: uint64(pawn), Target: uint64(console)},
		behavior.TradeOrderPair{Pawn: uint64(pawn), Target: ^uint64(0)},
	)
	for _, tc := range []struct {
		facet      modapi.FacetID
		full       modapi.FamilyMask
		delta      modapi.FamilyMask
		missingRow bool
	}{
		{modapi.ObservationFacetCommsPreview, nativeObsWorldSelected | nativeObsWorldComputed, nativeObsWorldSelected, true},
		{modapi.ObservationFacetTradeOrderReadiness, nativeObsWorldSelected | nativeObsWorldComputed | nativeObsWorldTradeRoute | nativeObsWorldTradePreview, 0, false},
	} {
		reads := []modapi.FacetFamilies{{Facet: tc.facet, Families: tc.full, Selector: sel}}
		a := ow.e.ChangesSince(0, 0, 0, reads, 1)
		if !a.More || a.Unknown[0] != 0 || len(a.Rows) != 1 || a.Rows[0].ID != 1 || a.Rows[0].Families != tc.full || a.WriterFamilies != tc.delta {
			t.Fatalf("facet %d page 1: %+v", tc.facet, a)
		}
		b := ow.e.ChangesSince(0, a.Epoch, a.To, reads, 1)
		wantMissing := tc.full &^ tc.delta
		if b.From != a.To || b.More || b.Unknown[0] != wantMissing {
			t.Fatalf("facet %d page 2: %+v (want unknown=%x)", tc.facet, b, wantMissing)
		}
		if tc.missingRow {
			if len(b.Rows) != 1 || b.Rows[0].ID != 2 || b.Rows[0].Families != tc.delta {
				t.Fatalf("facet %d missing row should keep selection: %+v", tc.facet, b.Rows)
			}
		} else if len(b.Rows) != 0 {
			t.Fatalf("facet %d missing row should not emit derived Order: %+v", tc.facet, b.Rows)
		}
	}
}

func TestWorldTwoMapsOpen(t *testing.T) {
	g := setupColony(t, true, 1)
	home := game.S1Maps(g)[0]
	member := game.S1MapPawnIDs(home)[0]
	dest := nearFreeTile(t, g)
	w := watchOver(colony{t, g, home}, worldGroups()...)

	// Form caravan, arrive at tile, and enter the second map.
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(member), Count: dest})
	var cid uint64
	stepUntil(t, g, 12000, "caravan arrival", func() bool {
		if ws := game.S1WorldSt(g); ws != nil {
			for _, cv := range game.S1WorldStateCaravans(ws) {
				if slices.Contains(cv.C.Members, uint64(member)) && cv.C.State == caravan.Arrived {
					cid = cv.C.ID
					return true
				}
			}
		}
		return false
	})
	// Route for active caravan member works on map 0.
	rMask := nativeObsWorldSelected | nativeObsWorldComputed
	rSel := routeSelector(uint64(member), game.S1ColonyTile(g))
	routeOnCaravan := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetCaravanRoute, Families: rMask, Selector: rSel}}, 4)
	if routeOnCaravan.Unknown[0] != 0 || len(routeOnCaravan.Rows) != 1 || routeOnCaravan.Rows[0].Families != rMask {
		t.Fatalf("caravan member route on map 0: %+v", routeOnCaravan)
	}

	g.Enqueue(command.Command{Kind: command.EnterMap, Target: cid})
	stepUntil(t, g, 60, "site map open", func() bool { return len(game.S1Maps(g)) >= 2 })
	siteMap := game.S1Maps(g)[1]
	siteID := game.S1MapId(siteMap)
	active := game.S1CurrentMap(g)
	before := g.StateHash()

	// Home-scoped query facets (68, 73, 103, 112) must return Unknown on the foreign map.
	pairSel := worldPairSelector(behavior.TradeOrderPair{Pawn: uint64(member), Target: ^uint64(0)})
	req := behavior.TradeQuoteRequest{Buyer: uint64(member), Trader: ^uint64(0), Offer: trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}})}
	for _, read := range []modapi.FacetFamilies{
		{Facet: modapi.ObservationFacetCaravanRoute, Families: rMask, Selector: rSel},
		{Facet: modapi.ObservationFacetCommsPreview, Families: rMask, Selector: pairSel},
		{Facet: modapi.ObservationFacetTradeOrderReadiness, Families: 0xf, Selector: pairSel},
		{Facet: modapi.ObservationFacetTradeQuote, Families: nativeObsQuoteSelection | nativeObsQuoteComputed, Selector: tradeQuoteSelector(req)},
	} {
		b := w.e.ChangesSince(siteID, 0, 0, []modapi.FacetFamilies{read}, 4)
		if b.MapID != siteID || b.More || b.Unknown[0] != read.Families || len(b.Rows) != 0 {
			t.Fatalf("foreign map served home-scoped facet %d: %+v", read.Facet, b)
		}
	}

	// On home map, member standing on site map has no computed route estimate.
	routeOnSite := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetCaravanRoute, Families: rMask, Selector: rSel}}, 4)
	if routeOnSite.Unknown[0] != nativeObsWorldComputed || len(routeOnSite.Rows) != 1 || routeOnSite.Rows[0].Families != nativeObsWorldSelected {
		t.Fatalf("foreign-map member got route estimate on home: %+v", routeOnSite)
	}

	// Facet 10 on the second map sees global sites, settlements, quests, letters,
	// and empty visit groups.
	aggMask := nativeObsWorldVisits | nativeObsWorldSettlements | nativeObsWorldSites | nativeObsWorldQuests | nativeObsWorldLetters
	homeAgg := w.e.ChangesSince(0, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetVisitsWorld, Families: aggMask}}, 8)
	siteAgg := w.e.ChangesSince(siteID, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetVisitsWorld, Families: aggMask}}, 8)
	if homeAgg.Unknown[0] != 0 || siteAgg.Unknown[0] != 0 || len(homeAgg.Rows) != 1 || len(siteAgg.Rows) != 1 {
		t.Fatalf("aggregate reads on two maps: home=%+v site=%+v", homeAgg, siteAgg)
	}
	hf, sf := fieldsOf(t, homeAgg.Rows[0]), fieldsOf(t, siteAgg.Rows[0])
	for _, k := range []string{"Expeditions.Settlements", "Expeditions.SiteMaps", "Expeditions.MapRequests", "Expeditions.Quests", "Expeditions.Letters"} {
		if !reflect.DeepEqual(hf[k], sf[k]) {
			t.Fatalf("global field %s differs across maps: home=%v site=%v", k, hf[k], sf[k])
		}
	}
	if groups, _ := sf["Groups"].([]any); len(groups) != 0 {
		t.Fatalf("foreign map had visit groups: %v", sf["Groups"])
	}
	if siteMaps, _ := sf["Expeditions.SiteMaps"].([]any); len(siteMaps) == 0 {
		t.Fatalf("expected open site map in Expeditions.SiteMaps: %v", sf)
	}

	// Facet 67 on the second map reads cleanly without mutating active map or hash.
	siteTrade := w.e.ChangesSince(siteID, 0, 0, []modapi.FacetFamilies{{Facet: modapi.ObservationFacetTradeState, Families: readable(modapi.ObservationFacetTradeState)}}, 8)
	if siteTrade.Unknown[0] != 0 || len(siteTrade.Rows) != 1 {
		t.Fatalf("trade state on second map: %+v", siteTrade)
	}
	if game.S1CurrentMap(g) != active || g.StateHash() != before {
		t.Fatal("two-map reads changed active map or state")
	}
}

func TestWorldEndOfTickDoesNothing(t *testing.T) {
	c, _, _, _ := orbitalScene(t)
	w := watchOver(c, worldGroups()...)
	for _, f := range []modapi.FacetID{
		modapi.ObservationFacetVisitsWorld,
		modapi.ObservationFacetTradeState,
		modapi.ObservationFacetTradeQuote,
		modapi.ObservationFacetCaravanRoute,
		modapi.ObservationFacetTradeOrderReadiness,
		modapi.ObservationFacetCommsPreview,
	} {
		if got := modapi.ObservationNotificationFamilies(f, nil); got != 0 {
			t.Fatalf("facet %d announced %x", f, got)
		}
	}
	w.scope(modapi.ObservationFacetVisitsWorld, readable(modapi.ObservationFacetVisitsWorld))
	w.scope(modapi.ObservationFacetTradeState, readable(modapi.ObservationFacetTradeState))
	w.take()
	clear(w.told)
	c.g.Step(10)
	if len(w.told) != 0 {
		t.Fatalf("world facets announced at end of tick: %v", w.told)
	}
}

// TestWorldFollowsCaravans reads the two selectors with changes while people
// leave and come home, against reads from the start.
func TestWorldFollowsCaravans(t *testing.T) {
	g, plain := setupColony(t, true, 1), setupColony(t, true, 1)
	w := watchOver(colony{t, g, game.S1CurrentMap(g)}, worldGroups()...)
	dest := nearFreeTile(t, g)
	var lanes []*scope
	for _, id := range game.S1MapPawnIDs(game.S1CurrentMap(g)) {
		lanes = append(lanes, w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetVisitsWorld,
			Families: nativeObsWorldPawnPresence, Selector: modapi.ObservationWorldPersonSelector(uint64(id))}))
	}
	lanes = append(lanes, w.lane(modapi.FacetFamilies{Facet: modapi.ObservationFacetVisitsWorld,
		Families: modapi.ObservationWorldStashStableFamilies(), Selector: modapi.ObservationWorldStashStableSelector()}))
	came, went := 0, 0
	r, same := randx.New(77), randx.New(77)
	for tick := 0; tick < 20000; {
		n := 1 + r.IntN(40)
		same.IntN(40)
		for _, c := range [2]struct {
			g *game.Game
			r *randx.Rand
		}{{g, r}, {plain, same}} {
			pawns := game.S1MapPawnIDs(game.S1CurrentMap(c.g))
			switch k := c.r.IntN(30); {
			case k == 0 && len(pawns) > 1:
				c.g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(pawns[c.r.IntN(len(pawns))]), Count: dest})
			case k == 1:
				for _, cv := range game.S1WorldStateCaravans(game.S1WorldSt(c.g)) {
					c.g.Enqueue(command.Command{Kind: command.CaravanReturn, Target: cv.C.ID})
				}
			case k == 2:
				if out := game.S1WorldStateStashed(game.S1WorldSt(c.g)); len(out) > 0 {
					c.g.Enqueue(command.Command{Kind: command.RenamePawn, Pawn: uint64(out[0].ID), Name: command.RenameName("A", fmt.Sprint("N", c.r.IntN(99)), "B")})
				}
			}
			c.g.Step(n)
		}
		tick += n
		for i, s := range lanes {
			if tick%7 == 0 && i != 0 {
				continue // a lane that is not due
			}
			rows := s.next(uint32(1 + tick%5))
			if s.over { // the reads from the start use up the cursors
				rows = nil
			}
			for _, row := range rows {
				if row.Tombstone {
					came++
				} else {
					went++
				}
			}
			s.agree(fmt.Sprint("tick ", tick))
		}
	}
	if g.StateHash() != plain.StateHash() {
		t.Fatal("the reads changed the colony")
	}
	if came < 4 || went < 8 {
		t.Fatalf("%d rows ended and %d were told: nobody travelled", came, went)
	}
}
