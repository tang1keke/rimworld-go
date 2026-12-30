// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scene

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/incident"
	qd "rimworld-go/internal/domain/quest"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/planet"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/modapi"
)

func init() { Scenes["world"] = World }

// World plays the scene of facets 10, 67, 68, 73, 103 and 112:
// visitors who come and leave, a trader and a quote, a quote for goods that are
// gone, a comms console with and without power, a caravan that leaves and
// returns, a letter opened/dismissed, a quest offered and accepted.
func World(out io.Writer, content game.Content, attach func(g *game.Game) Read) error {
	params := planet.Params{SeedText: "caravan", Coverage: 30, Rain: 2, Temp: 2, Pop: 1, Factions: faction.DefaultSlots()}
	p := planet.Build(params)
	tile := p.RandomLanding(0)
	if tile < 0 {
		return fmt.Errorf("no landing tile")
	}
	dest := -1
	for _, nb := range p.Neighbours(tile) {
		if int(nb) != tile && p.Settlement[nb] < 0 && len(p.Route(tile, int(nb))) == 2 {
			dest = int(nb)
			break
		}
	}
	if dest < 0 {
		return fmt.Errorf("no free neighbour tile")
	}

	def, ok := scenario.Builtin("broken_hull")
	if !ok {
		return fmt.Errorf("missing broken_hull scenario")
	}
	def.People, def.Arrival, def.Parts = 3, scenario.Standing, nil
	factions := make([]faction.Faction, len(p.Factions))
	neutral := 0
	for i, f := range p.Factions {
		f.Settlements = slices.Clone(f.Settlements)
		f.History = slices.Clone(f.History)
		if f.Type.Human() {
			f.Defeated = false
			if neutral < 2 {
				f.Relation, f.Goodwill = faction.Neutral, 0
				neutral++
			} else {
				f.Relation = faction.Hostile
			}
		}
		factions[i] = f
	}
	st := p.Site(tile)
	st.Hills, st.Caves = site.Flat, false
	setup := &game.Setup{
		Scenario: def, Storyteller: "steady", Preset: difficulty.Seasoned, Difficulty: difficulty.Of(difficulty.Seasoned),
		World: params, Tile: tile, Site: st, Factions: factions,
		MapSize: 60, Season: game.SeasonSpring, Seed: 4242,
	}
	setup.Colonists = game.NewCandidatePool(setup.Seed, setup.Scenario.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: setup, Seed: setup.Seed, Content: content})
	for {
		if _, _, done := b.Step(1 << 10); done {
			break
		}
	}
	g := b.Game()
	if g == nil {
		return fmt.Errorf("colony builder did not finish")
	}

	pawns := g.Snapshot()
	if len(pawns) < 2 {
		return fmt.Errorf("need at least 2 colonists, got %d", len(pawns))
	}
	buyer, traveler := pawns[0], pawns[1]
	for _, pw := range pawns {
		g.SetNeeds(pw.ID, 1<<20, 1<<20)
	}

	// Clear the map to open grass so both cores walk identical paths.
	g.SetGround(0, 0, g.Width()-1, g.Height()-1, "grass", "", "")
	g.ClearPlants(0, 0, g.Width()-1, g.Height()-1)
	x0 := max(4, min(g.Width()-18, buyer.X-2))
	y0 := max(4, min(g.Height()-14, buyer.Y-2))

	// Build an unpowered radio console first.
	consoleX, consoleY := x0+6, y0+2
	if !g.BuildNow(construction.RadioConsole.String(), "steel", "south", consoleX, consoleY) {
		return fmt.Errorf("could not build radio console at %d,%d", consoleX, consoleY)
	}
	var consoleID uint64
	for _, bv := range g.World().Buildings {
		if bv.Kind == construction.RadioConsole.String() && bv.X == consoleX && bv.Y == consoleY {
			consoleID = uint64(bv.ID)
			break
		}
	}
	if consoleID == 0 {
		return fmt.Errorf("radio console missing from world")
	}

	// Stockpile with silver, components and steel.
	g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: x0 + 1, Y: y0 + 1, X2: x0 + 3, Y2: y0 + 1})
	g.ApplyPending()
	if _, err := g.SpawnStack(item.Silver, 400, x0+1, y0+1); err != nil {
		return err
	}
	if _, err := g.SpawnStack(item.Components, 6, x0+2, y0+1); err != nil {
		return err
	}
	steelID, err := g.SpawnStack(item.Steel, 8, x0+3, y0+1)
	if err != nil {
		return err
	}

	// Lanes covering the readable families of facets 10, 67, 73, 103 and 112.
	// Open slice-22 families (Caravans of 10; Caravans/Orbital/Trade/Requests of 67)
	// are omitted so both cores answer the same scope.
	worldKnown := modapi.ObservationFamilyMask(modapi.ObservationFacetVisitsWorld) &^ (1 << 7)
	tradeStateKnown := modapi.FamilyMask(1<<1 | 1<<6)
	routeSel := encodeRoute(uint64(traveler.ID), dest)
	consolePairs := encodePairs([2]uint64{uint64(buyer.ID), consoleID}, [2]uint64{uint64(buyer.ID), ^uint64(0)})

	s := tell(out, g, attach(g),
		modapi.FacetFamilies{Facet: modapi.ObservationFacetVisitsWorld, Families: worldKnown},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetVisitsWorld, Families: modapi.ObservationWorldStashStableFamilies(), Selector: modapi.ObservationWorldStashStableSelector()},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetVisitsWorld, Families: 1 << 2, Selector: modapi.ObservationWorldPersonSelector(uint64(traveler.ID))},
		modapi.FacetFamilies{Facet: modapi.ObservationFacetTradeState, Families: tradeStateKnown},
		Whole(modapi.ObservationFacetCaravanRoute, routeSel...),
		Whole(modapi.ObservationFacetTradeOrderReadiness, consolePairs...),
		Whole(modapi.ObservationFacetCommsPreview, consolePairs...),
	)
	watch := func(l modapi.FacetFamilies) {
		s.lanes = append(s.lanes, l)
		s.at = append(s.at, modapi.ChangeBatch{})
	}
	look, do := s.look, s.do

	look("start without power")

	// Power the console with a solar panel and conduits.
	if !g.BuildNow(construction.SolarPanel.String(), "steel", "south", x0+6, y0+5) {
		return fmt.Errorf("could not build solar panel")
	}
	for y := y0 + 2; y <= y0+6; y++ {
		g.BuildNow(construction.PowerConduit.String(), "steel", "south", x0+6, y)
	}
	g.Step(120)
	look("console with power")

	// Visitors arrive and leave.
	if !g.FireIncident(incident.DefOf(incident.VisitorGroup).Key) {
		return fmt.Errorf("visitor group did not fire")
	}
	look("visitors arrive")
	groups := g.World().VisitorGroups
	if len(groups) == 0 {
		return fmt.Errorf("no visitor group")
	}
	do("dismiss visitors", command.Command{Kind: command.DismissVisitorGroup, Pawn: uint64(buyer.ID), Target: uint64(groups[0].Leader)})
	for range 4000 {
		if len(g.World().VisitorGroups) == 0 {
			break
		}
		g.Step(10)
	}
	if len(g.World().VisitorGroups) != 0 {
		return fmt.Errorf("visitors did not leave")
	}
	look("visitors left")

	// A trader caravan arrives; watch TradeQuote (68) and TradeOrderReadiness (103) for it.
	if !g.FireIncident(incident.DefOf(incident.TraderCaravan).Key) {
		return fmt.Errorf("trader caravan did not fire")
	}
	var traderID uint64
	for _, gr := range g.World().VisitorGroups {
		if gr.Kind == "trade caravan" {
			traderID = uint64(gr.Leader)
			break
		}
	}
	if traderID == 0 {
		return fmt.Errorf("no caravan trader")
	}
	compOffer := trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}})
	steelOffer := trade.EncodeOffer([]trade.Delta{{Kind: item.Steel, Qty: -1}})
	quoteSel := encodeQuotes(
		quoteEntry{buyer: uint64(buyer.ID), trader: traderID, offer: compOffer},
		quoteEntry{buyer: uint64(buyer.ID), trader: traderID, offer: steelOffer},
		quoteEntry{buyer: uint64(buyer.ID), trader: ^uint64(0), offer: compOffer},
	)
	traderPairs := encodePairs([2]uint64{uint64(buyer.ID), traderID}, [2]uint64{uint64(buyer.ID), ^uint64(0)})
	watch(Whole(modapi.ObservationFacetTradeQuote, quoteSel...))
	watch(Whole(modapi.ObservationFacetTradeOrderReadiness, traderPairs...))
	look("a trader and a quote")

	// Forbid the steel stack so the quoted goods are gone from tradeable stock.
	do("goods for quote gone", command.Command{Kind: command.SetForbidden, Target: uint64(steelID), Enabled: true})

	// Dismiss a letter from the stack.
	letters := g.World().Letters
	if len(letters) == 0 {
		return fmt.Errorf("no letter to dismiss")
	}
	do("a letter dismissed", command.Command{Kind: command.DismissLetter, Target: letters[0].ID})

	// Offer and accept a quest.
	do("a quest offered", command.Command{Kind: command.DevOfferQuest, Index: int(qd.Camp)})
	quests := g.World().Quests
	if len(quests) == 0 {
		return fmt.Errorf("no quest offered")
	}
	do("a quest accepted", command.Command{Kind: command.AcceptQuest, Index: int(quests[0].ID), Count: 0})

	// A caravan leaves and returns.
	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(traveler.ID), Count: dest})
	g.ApplyPending()
	var cid uint64
	for range 1200 {
		if cs := g.WorldMap().Caravans; len(cs) > 0 && !slices.ContainsFunc(g.Snapshot(), func(p game.PawnView) bool { return p.ID == traveler.ID }) {
			cid = cs[0].ID
			break
		}
		g.Step(10)
	}
	if cid == 0 {
		return fmt.Errorf("caravan did not leave")
	}
	look("a caravan left")

	g.Enqueue(command.Command{Kind: command.CaravanReturn, Target: cid})
	g.ApplyPending()
	for range 1200 {
		if len(g.WorldMap().Caravans) == 0 && slices.ContainsFunc(g.Snapshot(), func(p game.PawnView) bool { return p.ID == traveler.ID }) {
			break
		}
		g.Step(10)
	}
	if len(g.WorldMap().Caravans) != 0 {
		return fmt.Errorf("caravan did not return")
	}
	look("a caravan returned")

	return s.failed
}

type quoteEntry struct {
	buyer, trader uint64
	gift          bool
	offer         string
}

func encodeQuotes(reqs ...quoteEntry) []byte {
	b := append(make([]byte, 8), "TQ01"...)
	b = append(b, byte(len(reqs)))
	for _, req := range reqs {
		r := binary.LittleEndian.AppendUint64(nil, req.buyer)
		r = binary.LittleEndian.AppendUint64(r, req.trader)
		if req.gift {
			r = append(r, 1)
		} else {
			r = append(r, 0)
		}
		r = append(r, req.offer...)
		b = binary.LittleEndian.AppendUint16(b, uint16(len(r)))
		b = append(b, r...)
	}
	return b
}

func encodePairs(pairs ...[2]uint64) []byte {
	var out []byte
	for _, p := range pairs {
		out = binary.LittleEndian.AppendUint64(out, p[0])
		out = binary.LittleEndian.AppendUint64(out, p[1])
	}
	return out
}

func encodeRoute(member uint64, dest int) []byte {
	out := binary.LittleEndian.AppendUint64(nil, member)
	return binary.LittleEndian.AppendUint64(out, uint64(dest))
}
