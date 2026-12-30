// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/application/game/letters"
	"rimworld-go/internal/application/game/maps"
	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/difficulty"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/economy/trade"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/incident"
	qd "rimworld-go/internal/domain/quest"
	"rimworld-go/internal/domain/scenario"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/biome"
	"rimworld-go/internal/domain/world/caravan"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/planet"
	"rimworld-go/internal/domain/world/site"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
	"rimworld-go/pkg/randx"
)

var (
	worldTestParams = planet.Params{SeedText: "caravan", Coverage: 30, Rain: 2, Temp: 2, Pop: 1, Factions: faction.DefaultSlots()}
	worldTestOnce   sync.Once
	worldTestPlanet *planet.Planet
)

func testWorldPlanet() *planet.Planet {
	worldTestOnce.Do(func() { worldTestPlanet = planet.Build(worldTestParams) })
	return worldTestPlanet
}

func setupColony(t *testing.T, withPlanet bool, neutralHumanCount int) *game.Game {
	t.Helper()
	d, ok := scenario.Builtin("broken_hull")
	if !ok {
		t.Fatal("missing broken_hull scenario")
	}
	s := &game.Setup{
		Scenario: d, Storyteller: "steady", Preset: difficulty.Seasoned, Difficulty: difficulty.Of(difficulty.Seasoned),
		Site: site.Site{Biome: biome.TemperateForest, Climate: biome.DefOf(biome.TemperateForest).Climate,
			Stones: []geology.Stone{geology.Granite, geology.Marble}},
		Factions: faction.Generate(faction.DefaultSlots(), randx.New(7)),
		MapSize:  60, Season: game.SeasonSpring, Seed: 4242,
	}
	if withPlanet {
		p := testWorldPlanet()
		tile := p.RandomLanding(0)
		if tile < 0 {
			t.Fatal("no landing tile")
		}
		s.World, s.Tile, s.Site = worldTestParams, tile, p.Site(tile)
		s.Factions = make([]faction.Faction, len(p.Factions))
		for i, f := range p.Factions {
			f.Settlements = slices.Clone(f.Settlements)
			f.History = slices.Clone(f.History)
			s.Factions[i] = f
		}
	}
	s.Colonists = game.NewCandidatePool(s.Seed, s.Scenario.Apply()).Selected()
	b := game.NewColonyBuilder(game.Config{Setup: s})
	for range setupview.BuildSteps() + 1 {
		if _, _, done := b.Step(1); done {
			break
		}
	}
	g := b.Game()
	if g == nil {
		t.Fatal("colony builder did not finish")
	}
	for range 20 {
		g.Step(60)
		if len(game.S1MapPawnIDs(game.S1CurrentMap(g))) >= 3 {
			break
		}
	}
	if len(game.S1MapPawnIDs(game.S1CurrentMap(g))) == 0 {
		t.Fatal("colonists never landed")
	}
	factions := game.S1Ng1StateFactions(game.S1Ng(g))
	neutralized := 0
	for i := range factions {
		f := &factions[i]
		if !f.Type.Human() {
			continue
		}
		f.Defeated = false
		if neutralized < neutralHumanCount {
			f.Relation = faction.Neutral
			f.Goodwill = 0
			neutralized++
		} else {
			f.Relation = faction.Hostile
		}
	}
	return g
}

func liveTraders(g *game.Game) []entity.EntityID {
	var out []entity.EntityID
	m := game.S1CurrentMap(g)
	tr := game.S1Trade(g)
	for _, id := range game.S1MapRaiderIDs(m) {
		if game.S1CaravanByTrader(tr, id) != nil {
			out = append(out, id)
		}
	}
	return out
}

func caravanScene(t *testing.T, neutralFactions int) (*game.Game, entity.EntityID) {
	t.Helper()
	g := setupColony(t, false, neutralFactions)
	if !g.FireIncident(incident.DefOf(incident.TraderCaravan).Key) {
		t.Fatal("trader caravan incident did not fire")
	}
	traders := liveTraders(g)
	if len(traders) == 0 {
		t.Fatal("no caravan trader spawned")
	}
	return g, traders[0]
}

func freeSpotNear(t *testing.T, g *game.Game, x, y int) (int, int) {
	t.Helper()
	grid := game.S1MapGrid(game.S1CurrentMap(g))
	for r := 1; r <= 5; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				nx, ny := x+dx, y+dy
				if grid.InBounds(nx, ny) && grid.Walkable(nx, ny) && !game.S1Fogged(g, nx, ny) {
					return nx, ny
				}
			}
		}
	}
	t.Fatalf("no walkable tile near (%d,%d)", x, y)
	return 0, 0
}

func stepUntil(t *testing.T, g *game.Game, ticks int, what string, ok func() bool) {
	t.Helper()
	for range ticks {
		if ok() {
			return
		}
		g.Step(1)
	}
	if !ok() {
		t.Fatalf("timed out waiting for %s", what)
	}
}

func tradeYard(t *testing.T, g *game.Game, neg entity.EntityID, silver, comps int) {
	t.Helper()
	m := game.S1CurrentMap(g)
	grid := game.S1MapGrid(m)
	p, _ := game.S1MapPositions(m).Get(neg)
	var cells [][2]int
	for d := 1; d <= 6 && len(cells) < 2; d++ {
		for _, o := range [][2]int{{d, 0}, {-d, 0}, {0, d}, {0, -d}, {d, d}, {-d, -d}} {
			x, y := p.X+o[0], p.Y+o[1]
			if !grid.InBounds(x, y) || !grid.Walkable(x, y) || game.S1Fogged(g, x, y) {
				continue
			}
			if _, hasBldg := game.S1MapBldgs(m).Get(game.S1LayerBldgAt(g, x, y, construction.LayerObject)); hasBldg {
				continue
			}
			cells = append(cells, [2]int{x, y})
			if len(cells) == 2 {
				break
			}
		}
	}
	if len(cells) < 2 {
		t.Fatal("no room for trade stockpile")
	}
	for _, cell := range cells {
		g.Enqueue(command.Command{Kind: command.DesignateStockpile, X: cell[0], Y: cell[1], X2: cell[0], Y2: cell[1]})
	}
	g.ApplyPending()
	if _, err := g.SpawnStack(item.Silver, silver, cells[0][0], cells[0][1]); err != nil {
		t.Fatal(err)
	}
	if _, err := g.SpawnStack(item.Components, comps, cells[1][0], cells[1][1]); err != nil {
		t.Fatal(err)
	}
}

func totalItemQty(g *game.Game, k item.Kind) int {
	m := game.S1CurrentMap(g)
	total := 0
	for _, id := range game.S1MapItemIDs(m) {
		if st := game.S1MapStacks(m).Ref(id); st != nil && st.Kind == k {
			total += st.Qty
		}
	}
	return total
}

func openCaravanTradeSession(t *testing.T, g *game.Game, trader entity.EntityID) entity.EntityID {
	t.Helper()
	m := game.S1CurrentMap(g)
	neg := game.S1MapPawnIDs(m)[0]
	g.SetNeeds(neg, 1000, 1000)
	tp, _ := game.S1MapPositions(m).Get(trader)
	x, y := freeSpotNear(t, g, tp.X, tp.Y)
	game.S1MapPositions(m).Set(neg, game.Position{X: x, Y: y})
	g.Enqueue(command.Command{Kind: command.Prioritize, Pawn: uint64(neg), Order: command.OrderTrade, X: tp.X, Y: tp.Y})
	g.ApplyPending()
	stepUntil(t, g, 2000, "trade session", func() bool { _, ok := g.TradeView(); return ok })
	return neg
}

func orbitalScene(t *testing.T) (colony, entity.EntityID, entity.EntityID, entity.EntityID) {
	t.Helper()
	c := openGrass(t, 40, 24)
	gen := c.build(construction.WoodGenerator.String(), "steel", 2, 2)
	spec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(c.g)[gen] = spec.CapTicks
	for x := 2; x <= 12; x++ {
		c.build(construction.PowerConduit.String(), "steel", x, 4)
	}
	console := c.build(construction.RadioConsole.String(), "steel", 12, 5)
	pawn := c.pawn(12, 9)
	c.g.SetNeeds(pawn, 1000, 1000)
	c.g.Step(60)
	return c, gen, console, pawn
}

func orderReasonAt(g *game.Game, pawn entity.EntityID, x, y int, prefix string) (string, bool) {
	for _, o := range g.OrdersAt(pawn, x, y) {
		if strings.HasPrefix(o.Label, prefix) {
			return o.Reason, o.Disabled
		}
	}
	return "", false
}

func TestWorldTradeOrderReadinessActualSession(t *testing.T) {
	g, trader := caravanScene(t, 1)
	m := game.S1CurrentMap(g)
	id := game.S1MapPawnIDs(m)[0]
	g.SetNeeds(id, 1000, 1000)
	tp, _ := game.S1MapPositions(m).Get(trader)
	x, y := freeSpotNear(t, g, tp.X, tp.Y)
	game.S1MapPositions(m).Set(id, game.Position{X: x, Y: y})

	pair := behavior.TradeOrderPair{Pawn: uint64(id), Target: uint64(trader)}
	before := g.StateHash()
	rows, known := BehaviorTradeOrderReadiness(g, []behavior.TradeOrderPair{pair})
	if !known || len(rows) != 1 || !rows[0].Known || !rows[0].Ready || !rows[0].PreviewKnown || !rows[0].PreviewAvailable {
		t.Fatalf("readiness %+v", rows)
	}
	if g.StateHash() != before {
		t.Fatal("trade readiness mutated persistent state")
	}
	r := rows[0]
	if r.Order != uint8(command.OrderTrade) || r.TargetCell != (behavior.Cell{X: tp.X, Y: tp.Y}) {
		t.Fatalf("order target mismatch %+v", r)
	}

	g.Enqueue(command.Command{Kind: command.Prioritize, Pawn: uint64(id), Order: command.Order(r.Order), X: r.TargetCell.X, Y: r.TargetCell.Y})
	g.ApplyPending()
	j, _ := game.S1MapJobs(m).Get(id)
	if j.Kind != job.Trade || j.Target != trader || j.TX != r.JobCell.X || j.TY != r.JobCell.Y {
		t.Fatalf("started job %+v differs from readiness %+v", j, r)
	}
	var want []behavior.Cell
	for _, pt := range j.Path {
		want = append(want, behavior.Cell{X: pt.X, Y: pt.Y})
	}
	if len(want) != len(r.Path) || len(want) > 0 && !reflect.DeepEqual(want, r.Path) {
		t.Fatalf("actual path mismatch %+v / %+v", want, r.Path)
	}
	stepUntil(t, g, 2000, "trade session", func() bool { _, ok := g.TradeView(); return ok })
	s := game.S1TradeStateSession(game.S1Trade(g))
	if s == nil || game.S1TradeSessionTrader(s) != trader || game.S1TradeSessionNegotiator(s) != id {
		t.Fatal("wrong trade session")
	}

	unknown, ok := BehaviorTradeOrderReadiness(g, []behavior.TradeOrderPair{{Pawn: uint64(id), Target: 99999999}})
	if !ok || len(unknown) != 1 || unknown[0].Known || unknown[0].Ready || unknown[0].PreviewKnown || unknown[0].PreviewAvailable {
		t.Fatalf("absent target %+v", unknown)
	}
}

func TestWorldCommsOrderReadinessPowerAndReservation(t *testing.T) {
	c, gen, console, pawn := orbitalScene(t)
	pair := behavior.TradeOrderPair{Pawn: uint64(pawn), Target: uint64(console)}
	read := func() behavior.TradeOrderReadiness {
		t.Helper()
		before := c.g.StateHash()
		rs, ok := BehaviorTradeOrderReadiness(c.g, []behavior.TradeOrderPair{pair})
		if !ok || len(rs) != 1 || !rs[0].Known {
			t.Fatalf("unavailable console %+v", rs)
		}
		if c.g.StateHash() != before {
			t.Fatal("comms query changed state")
		}
		return rs[0]
	}

	r := read()
	b, _ := game.S1MapBldgs(c.m).Get(console)
	if !r.Ready || r.PreviewKnown || r.PreviewAvailable || r.Order != uint8(command.OrderUseComms) {
		t.Fatalf("console readiness %+v", r)
	}

	// Reserved console refusal must match the core's reason.
	if !game.S1MapReserve(c.m).TryEntity(entity.EntityID(999999), console) {
		t.Fatal("reserve console")
	}
	wantWhy, disabled := orderReasonAt(c.g, pawn, b.X, b.Y, "Use radio console")
	if rr := read(); rr.Ready || !disabled || rr.Reason == "" || rr.Reason != wantWhy {
		t.Fatalf("reserved console readiness %+v, core reason %q (disabled=%v)", rr, wantWhy, disabled)
	}
	game.S1MapReserve(c.m).ReleaseOwner(entity.EntityID(999999))

	// Unpowered console refusal must match the core's reason.
	game.S1Fuel(c.g)[gen] = 0
	c.g.Step(120)
	wantWhy, disabled = orderReasonAt(c.g, pawn, b.X, b.Y, "Use radio console")
	if rr := read(); rr.Ready || !disabled || rr.Reason != game.ReasonNoPower || rr.Reason != wantWhy {
		t.Fatalf("unpowered console readiness %+v, core reason %q", rr, wantWhy)
	}

	// Refuel and verify accepted readiness matches the started job.
	spec, _ := industry.FuelSpec(construction.WoodGenerator)
	game.S1Fuel(c.g)[gen] = spec.CapTicks
	c.g.Step(120)
	r = read()
	if !r.Ready {
		t.Fatalf("powered console %+v", r)
	}
	c.do(command.Command{Kind: command.Prioritize, Pawn: uint64(pawn), Order: command.Order(r.Order), X: r.TargetCell.X, Y: r.TargetCell.Y})
	j, _ := game.S1MapJobs(c.m).Get(pawn)
	if j.Kind != job.UseComms || j.Target != console || j.TX != r.JobCell.X || j.TY != r.JobCell.Y {
		t.Fatalf("started comms job %+v differs from readiness %+v", j, r)
	}
	stepUntil(t, c.g, 600, "comms session", func() bool { _, ok := c.g.CommsView(); return ok })
}

func TestWorldTradeOrderTwoTradersOnOneCell(t *testing.T) {
	g, t1 := caravanScene(t, 2)
	if !g.FireIncident(incident.DefOf(incident.TraderCaravan).Key) {
		t.Fatal("second trader caravan did not arrive")
	}
	traders := liveTraders(g)
	if len(traders) < 2 {
		t.Fatalf("expected 2 live traders, got %v", traders)
	}
	t2 := traders[1]
	if t2 == t1 {
		t2 = traders[0]
	}

	m := game.S1CurrentMap(g)
	id := game.S1MapPawnIDs(m)[0]
	g.SetNeeds(id, 1000, 1000)

	// Place both traders on the exact same cell, with the pawn nearby.
	tp, _ := game.S1MapPositions(m).Get(t1)
	game.S1MapPositions(m).Set(t2, tp)
	x, y := freeSpotNear(t, g, tp.X, tp.Y)
	game.S1MapPositions(m).Set(id, game.Position{X: x, Y: y})

	before := g.StateHash()
	rows, ok := BehaviorTradeOrderReadiness(g, []behavior.TradeOrderPair{
		{Pawn: uint64(id), Target: uint64(t1)},
		{Pawn: uint64(id), Target: uint64(t2)},
	})
	if !ok || len(rows) != 2 || !rows[0].Known || !rows[1].Known {
		t.Fatalf("two traders readiness %+v", rows)
	}
	if g.StateHash() != before {
		t.Fatal("readiness changed state")
	}

	// Exactly one trader resolves at the cell; the second answers "gone".
	readyCount, goneCount := 0, 0
	for _, r := range rows {
		if r.Ready && r.Reason == "" {
			readyCount++
		} else if !r.Ready && r.Reason == game.ReasonGone {
			goneCount++
		}
	}
	if readyCount != 1 || goneCount != 1 {
		t.Fatalf("expected one ready and one gone on shared cell: %+v", rows)
	}
}

func TestWorldTradeQuoteSelectionCaravanAndSettlement(t *testing.T) {
	g, trader := caravanScene(t, 1)
	m := game.S1CurrentMap(g)
	buyer := game.S1MapPawnIDs(m)[0]
	tradeYard(t, g, buyer, 900, 10)

	offer := trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}})
	bad := trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -10000}})
	reqs := []behavior.TradeQuoteRequest{
		{Buyer: uint64(buyer), Trader: uint64(trader), Offer: bad},
		{Buyer: uint64(buyer), Trader: uint64(trader), Offer: offer},
		{Buyer: uint64(buyer), Trader: 99999999, Offer: offer},
		{Buyer: 99999999, Trader: uint64(trader), Offer: offer},
	}

	read := func() []behavior.TradeQuoteResult {
		t.Helper()
		before := g.StateHash()
		rows, ok := BehaviorTradeQuoteSelection(g, reqs)
		if !ok || len(rows) != len(reqs) {
			t.Fatalf("selection %+v", rows)
		}
		for i, r := range rows {
			if r.TradeQuoteRequest != reqs[i] {
				t.Fatalf("order changed: %+v", r)
			}
			if i < 2 {
				in, inOK := quoteInput(g, buyer, trader)
				if !inOK {
					t.Fatal("missing quote input")
				}
				q, qok := quoteFromInput(in, r.Offer, r.Gift)
				if !r.Known || r.Available != qok || !qok || r.Quote == nil || !reflect.DeepEqual(*r.Quote, q) {
					t.Fatalf("quote mismatch %d %+v vs %+v", i, r, q)
				}
				if !strings.HasPrefix(r.Basis, "TQB1:") || len(r.Basis) != len("TQB1:")+32 {
					t.Fatalf("unexpected basis format: %q", r.Basis)
				}
				if !strings.HasPrefix(r.ReviewBasis, "TQC1:") || len(r.ReviewBasis) != len("TQC1:")+32 {
					t.Fatalf("unexpected review basis format: %q", r.ReviewBasis)
				}
			} else if r.Known || r.Available || r.SessionMatch || r.Quote != nil {
				t.Fatalf("unknown pair acquired evidence: %+v", r)
			}
		}
		if rows[0].Quote.OK || rows[0].Quote.Reject == "" || !rows[1].Quote.OK {
			t.Fatalf("rejected/accepted quote fixture %+v %+v", rows[0].Quote, rows[1].Quote)
		}
		if g.StateHash() != before {
			t.Fatal("read mutated state")
		}
		return rows
	}

	pre := read()
	if pre[0].SessionMatch || pre[1].SessionMatch {
		t.Fatal("pre-open quote reported SessionMatch")
	}
	if got, ok := BehaviorTradeQuoteSelection(g, append(reqs, reqs[0])); ok || got != nil {
		t.Fatal("duplicate request accepted")
	}

	if openCaravanTradeSession(t, g, trader) != buyer {
		t.Fatal("wrong buyer")
	}
	post := read()
	if !post[0].SessionMatch || !post[1].SessionMatch {
		t.Fatal("open session not matched")
	}
	post[1].Quote.Sell[0].Qty = 50000
	_ = read()

	// Quote and settled barter must agree on silver, goods, and goodwill.
	tv, ok := g.TradeView()
	if !ok {
		t.Fatal("trade session not open")
	}
	caravan := game.S1CaravanByTrader(game.S1Trade(g), trader)
	if caravan == nil || len(caravan.Stock.Lines) == 0 {
		t.Fatal("caravan has no stock")
	}
	buyKind := caravan.Stock.Lines[0].Kind
	barterDeltas := []trade.Delta{{Kind: buyKind, Qty: 1}, {Kind: item.Components, Qty: -2}}
	if buyKind > item.Components {
		barterDeltas[0], barterDeltas[1] = barterDeltas[1], barterDeltas[0]
	}
	barterOffer := trade.EncodeOffer(barterDeltas)
	qRows, ok := BehaviorTradeQuoteSelection(g, []behavior.TradeQuoteRequest{{Buyer: uint64(buyer), Trader: uint64(trader), Offer: barterOffer}})
	if !ok || len(qRows) != 1 || qRows[0].Quote == nil || !qRows[0].Quote.OK {
		t.Fatalf("barter quote failed: %+v", qRows)
	}
	bq := *qRows[0].Quote
	silver0, comps0, bought0 := totalItemQty(g, item.Silver), totalItemQty(g, item.Components), totalItemQty(g, buyKind)
	gw0 := tv.Goodwill

	g.Enqueue(command.Command{Kind: command.ProposeTrade, Name: barterOffer})
	g.ApplyPending()
	tvAfter, ok := g.TradeView()
	if !ok || tvAfter.Reason != "" {
		t.Fatalf("barter settlement failed: %+v %v", tvAfter, ok)
	}
	if got := totalItemQty(g, item.Silver) - silver0; got != bq.Silver {
		t.Fatalf("settled silver delta %d, quote %d", got, bq.Silver)
	}
	if got := comps0 - totalItemQty(g, item.Components); got != 2 {
		t.Fatalf("settled sold components %d, want 2", got)
	}
	if got := totalItemQty(g, buyKind) - bought0; got != 1 {
		t.Fatalf("settled bought %s %d, want 1", buyKind, got)
	}
	if tvAfter.Goodwill-gw0 != bq.Goodwill {
		t.Fatalf("settled barter goodwill delta %d, quote %d", tvAfter.Goodwill-gw0, bq.Goodwill)
	}

	// Quote and settled gift must agree on silver, goods, and goodwill.
	giftOffer := trade.EncodeOffer([]trade.Delta{{Kind: item.Silver, Qty: -200}})
	gRows, ok := BehaviorTradeQuoteSelection(g, []behavior.TradeQuoteRequest{{Buyer: uint64(buyer), Trader: uint64(trader), Offer: giftOffer, Gift: true}})
	if !ok || len(gRows) != 1 || gRows[0].Quote == nil || !gRows[0].Quote.OK || gRows[0].Quote.Goodwill <= 0 {
		t.Fatalf("gift quote failed: %+v", gRows)
	}
	gq := *gRows[0].Quote
	silver1 := totalItemQty(g, item.Silver)
	gw1 := tvAfter.Goodwill
	g.Enqueue(command.Command{Kind: command.ProposeTrade, Name: giftOffer, Enabled: true})
	g.ApplyPending()
	tvGift, ok := g.TradeView()
	if !ok || tvGift.Reason != "" {
		t.Fatalf("gift settlement failed: %+v %v", tvGift, ok)
	}
	if got := silver1 - totalItemQty(g, item.Silver); got != 200 {
		t.Fatalf("gifted silver %d, want 200", got)
	}
	if got := tvGift.Goodwill - gw1; got != gq.Goodwill {
		t.Fatalf("settled gift goodwill delta %d, quote %d", got, gq.Goodwill)
	}
}

func TestWorldTradeQuoteSelectionOrbital(t *testing.T) {
	c, _, _, buyer := orbitalScene(t)
	req := behavior.TradeQuoteRequest{Buyer: uint64(buyer), Trader: 0, Offer: trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: 1}})}
	read := func() behavior.TradeQuoteResult {
		t.Helper()
		h := c.g.StateHash()
		rows, ok := BehaviorTradeQuoteSelection(c.g, []behavior.TradeQuoteRequest{req})
		if !ok || len(rows) != 1 || !rows[0].Known || rows[0].SessionMatch || rows[0].TradeQuoteRequest != req {
			t.Fatalf("orbital result %+v", rows)
		}
		in, avail := quoteInput(c.g, entity.EntityID(req.Buyer), 0)
		var q behavior.TradeQuote
		if avail {
			q, avail = quoteFromInput(in, req.Offer, false)
		}
		if rows[0].Available != avail || avail && (rows[0].Quote == nil || !reflect.DeepEqual(*rows[0].Quote, q)) || !avail && rows[0].Quote != nil {
			t.Fatalf("orbital quote mismatch %+v vs %+v", rows[0], q)
		}
		if h != c.g.StateHash() {
			t.Fatal("orbital quote changed game")
		}
		return rows[0]
	}

	if read().Available {
		t.Fatal("absent orbital ship yielded quote")
	}
	if !c.g.FireIncident(incident.DefOf(incident.OrbitalTrader).Key) {
		t.Fatal("orbital arrival failed")
	}
	r := read()
	if !r.Available || !strings.HasPrefix(r.Basis, "TQB1:") || !strings.HasPrefix(r.ReviewBasis, "TQC1:") {
		t.Fatalf("orbital quote missing or bad basis: %+v", r)
	}
}

func TestWorldCommsPreviewExactAndAbsent(t *testing.T) {
	c, gen, console, pawn := orbitalScene(t)
	if !c.g.FireIncident(incident.DefOf(incident.OrbitalTrader).Key) {
		t.Fatal("orbital arrival failed")
	}
	pair := behavior.TradeOrderPair{Pawn: uint64(pawn), Target: uint64(console)}
	missing := behavior.TradeOrderPair{Pawn: uint64(pawn), Target: 99999999}
	read := func() behavior.CommsPreviewWitness {
		t.Helper()
		before := c.g.StateHash()
		rows, ok := BehaviorCommsPreviews(c.g, []behavior.TradeOrderPair{pair, missing})
		if !ok || len(rows) != 2 || !rows[0].Known || rows[1].Known || rows[1].Preview != nil {
			t.Fatalf("preview scope %+v", rows)
		}
		raw, exists := CommsPreview(c.g, pawn, console)
		want := behaviorCommsView(raw)
		if (rows[0].Preview != nil) != exists || exists && !reflect.DeepEqual(*rows[0].Preview, want) {
			t.Fatalf("preview parity %+v / %+v", rows[0], want)
		}
		if before != c.g.StateHash() {
			t.Fatal("preview mutated state")
		}
		return rows[0]
	}

	if row := read(); row.Preview == nil || !row.Preview.Orbital.Present || row.Preview.Orbital.CallReason != game.ReasonNoBeacon {
		t.Fatalf("actual preview %+v", row)
	}
	pos, _ := game.S1MapPositions(c.m).Get(pawn)
	game.S1MapPositions(c.m).Set(pawn, game.Position{X: game.S1MapGrid(c.m).Width(), Y: pos.Y})
	if rows, ok := BehaviorCommsPreviews(c.g, []behavior.TradeOrderPair{pair}); !ok || len(rows) != 1 || rows[0].Known || rows[0].Preview != nil {
		t.Fatal("out-of-bounds comms actor admitted")
	}
	game.S1MapPositions(c.m).Set(pawn, pos)
	if _, open := c.g.CommsView(); open {
		t.Fatal("preview opened session")
	}

	game.S1Fuel(c.g)[gen] = 0
	c.g.Step(120)
	if row := read(); row.Preview != nil {
		t.Fatal("unpowered preview still available")
	}
	if rows, ok := BehaviorCommsPreviews(c.g, []behavior.TradeOrderPair{pair, pair}); ok || rows != nil {
		t.Fatal("duplicate pair accepted")
	}
}

func TestWorldSelectedForeignMap(t *testing.T) {
	g := setupColony(t, true, 1)
	home := game.S1Maps(g)[0]
	member := game.S1MapPawnIDs(home)[0]
	p := game.S1WorldPlanet(g)
	homeTile := game.S1ColonyTile(g)
	tile := -1
	for _, nb := range p.Neighbours(homeTile) {
		if int(nb) != homeTile && p.Settlement[nb] < 0 && len(p.Route(homeTile, int(nb))) == 2 {
			tile = int(nb)
			break
		}
	}
	if tile < 0 {
		t.Fatal("no free neighbour tile")
	}

	g.Enqueue(command.Command{Kind: command.FormCaravan, Name: fmt.Sprint(member), Count: tile})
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
	if cid == 0 {
		t.Fatal("caravan did not arrive")
	}
	// While the member is in the caravan off-map, worldPawnReadHost projects
	// its identity without legacyDetachedWhere and leaves fatal guard unknown.
	if wpFields, ok := observationWorldPawnFields(g, uint64(member), nativeObsWorldPawnIdentity|nativeObsWorldPawnPresence|nativeObsWorldPawnGuard); !ok ||
		wpFields["WorldPawns.ID"] != uint64(member) || wpFields["WorldPawns.State"] != "caravan" ||
		wpFields["WorldPawns.Colonist"] != true || wpFields["WorldPawns.FatalGuardKnown"] != false {
		t.Fatalf("off-map caravan member world pawn fields: %+v (ok=%v)", wpFields, ok)
	}
	g.Enqueue(command.Command{Kind: command.EnterMap, Target: cid})
	stepUntil(t, g, 60, "site map open", func() bool { return len(game.S1Maps(g)) >= 2 })

	siteMap := game.S1Maps(g)[1]
	if !game.S1MapPositions(siteMap).Has(member) {
		t.Fatal("member is not on the foreign site map")
	}
	active := game.S1CurrentMap(g)
	before := g.StateHash()

	routeSel := &nativeWorldSelection{facet: modapi.ObservationFacetCaravanRoute, member: uint64(member), destination: homeTile}
	commsSel := &nativeWorldSelection{facet: modapi.ObservationFacetCommsPreview, pairs: []behavior.TradeOrderPair{{Pawn: uint64(member), Target: ^uint64(0)}}}
	orderSel := &nativeWorldSelection{facet: modapi.ObservationFacetTradeOrderReadiness, pairs: []behavior.TradeOrderPair{{Pawn: uint64(member), Target: ^uint64(0)}}}
	quoteReq := behavior.TradeQuoteRequest{Buyer: uint64(member), Offer: trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}})}

	// Foreign map must never serve home-scoped facets.
	if fields, ok := routeSel.fields(g, siteMap, 1, nativeObsWorldSelected|nativeObsWorldComputed); ok || len(fields) != 0 {
		t.Fatalf("foreign map route: %+v", fields)
	}
	if fields, ok := commsSel.fields(g, siteMap, 1, nativeObsWorldSelected|nativeObsWorldComputed); ok || len(fields) != 0 {
		t.Fatalf("foreign map comms preview: %+v", fields)
	}
	if fields, ok := orderSel.fields(g, siteMap, 1, nativeObsWorldSelected|nativeObsWorldComputed|nativeObsWorldTradeRoute|nativeObsWorldTradePreview); ok || len(fields) != 0 {
		t.Fatalf("foreign map trade readiness: %+v", fields)
	}
	if fields, ok := observationTradeQuoteFields(g, siteMap, quoteReq, nativeObsQuoteSelection|nativeObsQuoteComputed); ok || len(fields) != 0 {
		t.Fatalf("foreign map trade quote: %+v", fields)
	}

	// On home map, a member standing on a foreign site map gets only selection
	// fields, never a computed route estimate.
	fields, ok := routeSel.fields(g, home, 1, nativeObsWorldSelected|nativeObsWorldComputed)
	if !ok || len(fields) != 2 || fields["Member"] != uint64(member) || fields["Destination"] != homeTile {
		t.Fatalf("foreign-map member on home route: %+v (ok=%v)", fields, ok)
	}
	if game.S1CurrentMap(g) != active || g.StateHash() != before {
		t.Fatal("foreign-map reads changed active map or state")
	}
}

func TestWorldQuestOfferLetterFoundAndIgnoresFailure(t *testing.T) {
	g := setupColony(t, true, 1)
	g.Enqueue(command.Command{Kind: command.DevOfferQuest, Index: int(qd.Camp)})
	g.Step(1)

	qs := WorldQuestSources(g).Queries()
	var questID uint32
	for id := range qs.QuestIDs() {
		questID = id
		break
	}
	if questID == 0 {
		t.Fatal("no quest offered")
	}
	offered, ok := qs.Quest(questID)
	if !ok || offered.OfferLetterID == 0 {
		t.Fatalf("offer letter not found: %+v", offered)
	}
	var foundInfo bool
	for _, l := range game.S1OpenLetters(g) {
		if l.ID == offered.OfferLetterID && l.Quest == questID && l.Kind == letters.Info {
			foundInfo = true
		}
	}
	if !foundInfo {
		t.Fatalf("offer letter %d is not an Info letter for quest %d", offered.OfferLetterID, questID)
	}

	// Offer letter is still found after the quest is accepted.
	g.Enqueue(command.Command{Kind: command.AcceptQuest, Index: int(questID), Count: 0})
	g.Step(1)
	accepted, ok := WorldQuestSources(g).Queries().Quest(questID)
	if !ok || accepted.State != "active" || accepted.OfferLetterID != offered.OfferLetterID {
		t.Fatalf("accepted quest lost offer letter: %+v (want %d)", accepted, offered.OfferLetterID)
	}

	// A failure (Caution) or completion (Good) letter must never be mistaken
	// for the offer letter.
	n := qd.Quest{ID: qd.ID(77), Kind: qd.Camp, State: qd.Failed}
	onlyEnded := coreview.BehaviorQuest(item.Book{}, n, []letters.Letter{
		{ID: 10, Quest: 77, Kind: letters.Caution},
		{ID: 11, Quest: 77, Kind: letters.Good},
	})
	if onlyEnded.OfferLetterID != 0 {
		t.Fatalf("failure/success letter taken for offer: %+v", onlyEnded)
	}
	withOffer := coreview.BehaviorQuest(item.Book{}, n, []letters.Letter{
		{ID: 10, Quest: 77, Kind: letters.Caution},
		{ID: 12, Quest: 77, Kind: letters.Info},
		{ID: 13, Quest: 77, Kind: letters.Good},
	})
	if withOffer.OfferLetterID != 12 {
		t.Fatalf("wrong offer letter picked: %d, want 12", withOffer.OfferLetterID)
	}

	// SiteMap leaves journey fields empty until slice 22.
	sm := coreview.BehaviorSiteMap(maps.Meta{ID: 2, Tile: 5, Quest: 77})
	if sm.Journey != nil || sm.JourneyCarrier != 0 || sm.JourneyMixed || sm.ID != 2 || sm.Tile != 5 || sm.Quest != 77 {
		t.Fatalf("unexpected site map projection: %+v", sm)
	}

	// All but the goods and the radio stays unknown until slice 22.
	want := modapi.ObservationFamilyMask(modapi.ObservationFacetTradeState) &^
		(nativeObservationFamily(modapi.ObservationFacetTradeState, "Inventory") | nativeObservationFamily(modapi.ObservationFacetTradeState, "Comms"))
	if got := Unknown(modapi.ObservationFacetTradeState); got != want {
		t.Fatalf("unknown trade state mask %b, want %b", got, want)
	}
}

func TestWorldReadsLeaveStateHashAndAreaBypassAlone(t *testing.T) {
	g, trader := caravanScene(t, 1)
	m := game.S1CurrentMap(g)
	id := game.S1MapPawnIDs(m)[0]
	g.SetNeeds(id, 1000, 1000)
	tp, _ := game.S1MapPositions(m).Get(trader)
	x, y := freeSpotNear(t, g, tp.X, tp.Y)
	game.S1MapPositions(m).Set(id, game.Position{X: x, Y: y})

	// Restrict the pawn to a tiny area around itself that excludes the trader
	// so tradeOrderReadiness exercises S1ReadAreaBypass.
	g.Enqueue(command.Command{Kind: command.CreateArea})
	g.Enqueue(command.Command{Kind: command.PaintArea, Index: 1, X: x, Y: y, X2: x, Y2: y, Enabled: true})
	g.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(id), Index: 1})
	g.ApplyPending()

	before := g.StateHash()
	rows, ok := BehaviorTradeOrderReadiness(g, []behavior.TradeOrderPair{{Pawn: uint64(id), Target: uint64(trader)}})
	if !ok || len(rows) != 1 || !rows[0].Ready {
		t.Fatalf("readiness with area bypass %+v", rows)
	}
	_, _ = TradePreview(g, id, trader)
	_ = behaviorVisitRelations(g, trader)
	_, _ = BehaviorTradeQuoteSelection(g, []behavior.TradeQuoteRequest{{
		Buyer: uint64(id), Trader: uint64(trader),
		Offer: trade.EncodeOffer([]trade.Delta{{Kind: item.Components, Qty: -1}}),
	}})
	if g.StateHash() != before {
		t.Fatal("world reads changed StateHash")
	}
	// After the read, an unforced area check still restricts the pawn to its area.
	if game.S1AreaAllows(g, id, tp.X, tp.Y) {
		t.Fatal("area restriction did not hold after readiness read")
	}
	// Confirm S1ReadAreaBypass does not leak pathFree into the core's path search.
	var unforcedOutside bool
	game.S1ReadAreaBypass(g, id, job.Record{Kind: job.Trade, Forced: false}, func() {
		unforcedOutside = game.S1AreaAllows(g, id, tp.X, tp.Y)
	})
	if unforcedOutside || g.StateHash() != before {
		t.Fatal("area bypass leaked or changed StateHash")
	}
}
