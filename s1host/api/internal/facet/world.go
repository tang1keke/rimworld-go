// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/worldpawnread"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/setupview"
	"rimworld-go/internal/application/game/tradeview"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/faction"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
)

// TradePreview projects the trade dialog for a negotiator and live trader
// before the Trade job opens (trader 0 selects the orbital ship).
func TradePreview(g *game.Game, negotiator, trader entity.EntityID) (game.TradeView, bool) {
	if session := game.S1TradeStateSession(game.S1Trade(g)); session != nil &&
		game.S1TradeSessionNegotiator(session) == negotiator && game.S1TradeSessionTrader(session) == trader {
		return g.TradeView()
	}
	if negotiator == 0 || !game.S1Alive(g, negotiator) || game.S1Capacity(g, negotiator, body.Talking) <= 0 {
		return game.TradeView{}, false
	}
	if trader != 0 && !game.S1TraderOpen(g, trader) {
		return game.TradeView{}, false
	}

	now := uint64(game.S1Clock(g).Now())
	party, ok := game.S1Party(g, game.S1NewTradeSessionNegotiatorTrader(negotiator, trader))
	if !ok || game.S1TradePartyStock(&party) == nil || game.S1TradePartyUntil(&party) <= now || (trader != 0 && game.S1TradePartyF(&party) == nil) {
		return game.TradeView{}, false
	}
	terms := game.S1TermsFor(g, negotiator, game.S1TradePartyF(&party))
	if terms.Hostile {
		return game.TradeView{}, false
	}
	factionID, factionName, factionType := -1, "", faction.Player
	if f := game.S1TradePartyF(&party); f != nil {
		factionID, factionName, factionType = f.ID, f.Name, f.Type
	}
	goods := game.S1ColonyGoods(g, trader == 0)
	v := game.TradeView{Negotiator: negotiator, NegotiatorName: game.S1Name(g, negotiator), Orbital: trader == 0}
	return tradeview.Compose(v, tradeview.Market{
		Items: game.S1SkillStateContent(game.S1Sk(g)).Items, Label: setupview.ItemLabel,
		Kind: game.S1TradePartyKind(&party), Stock: *game.S1TradePartyStock(&party), Terms: terms,
		Colony: goods.Counts(), GiftStacks: goods.Stacks(), TraderName: game.S1TradePartyName(&party),
		FactionName: factionName, FactionID: factionID, FactionType: factionType,
		HoursLeft: tradeview.HoursLeft(game.S1TradePartyUntil(&party), now),
	}), true
}

// behaviorOrbitalView copies the core's orbital view into the contract type.
func behaviorOrbitalView(v tradeview.Orbital) behavior.OrbitalView {
	return behavior.OrbitalView{
		Present:          v.Present,
		Ship:             v.Ship,
		Kind:             v.Kind,
		HoursLeft:        v.HoursLeft,
		CallOK:           v.CallOK,
		CallReason:       v.CallReason,
		CaravanVisiting:  v.CaravanVisiting,
		CaravanFaction:   v.CaravanFaction,
		CaravanHoursLeft: v.CaravanHoursLeft,
	}
}

// behaviorCommsView copies the core's comms view into the contract type.
func behaviorCommsView(v tradeview.Comms) behavior.CommsView {
	out := behavior.CommsView{
		Operator:     v.Operator,
		OperatorName: v.OperatorName,
		Console:      v.Console,
		Orbital:      behaviorOrbitalView(v.Orbital),
		BeaconSilver: v.BeaconSilver,
	}
	if len(v.Factions) > 0 {
		out.Factions = make([]behavior.CommsFaction, len(v.Factions))
		for i, f := range v.Factions {
			out.Factions[i] = behavior.CommsFaction{
				ID:          f.ID,
				Name:        f.Name,
				Type:        f.Type,
				FactionType: f.FactionType,
				Goodwill:    f.Goodwill,
				Relation:    f.Relation,
				Gift:        behavior.CommsAction{Allowed: f.Gift.Allowed, Cost: f.Gift.Cost, Reason: f.Gift.Reason},
				Caravan:     behavior.CommsAction{Allowed: f.Caravan.Allowed, Cost: f.Caravan.Cost, Reason: f.Caravan.Reason},
				Aid:         behavior.CommsAction{Allowed: f.Aid.Allowed, Cost: f.Aid.Cost, Reason: f.Aid.Reason},
			}
		}
	}
	return out
}

func behaviorCommsViewOK(v game.CommsView, ok bool) (behavior.CommsView, bool) {
	if !ok {
		return behavior.CommsView{}, false
	}
	return behaviorCommsView(v), true
}

func BehaviorCommsPreviews(g *game.Game, pairs []behavior.TradeOrderPair) ([]behavior.CommsPreviewWitness, bool) {
	if g == nil || game.S1CurrentMap(g) == nil || game.S1MapGrid(game.S1CurrentMap(g)) == nil || !validSocialPairs(pairs) {
		return nil, false
	}
	rows := make([]behavior.CommsPreviewWitness, 0, len(pairs))
	read := func() {
		for _, pair := range pairs {
			row := behavior.CommsPreviewWitness{Pawn: pair.Pawn, Target: pair.Target}
			pawn, target := entity.EntityID(pair.Pawn), entity.EntityID(pair.Target)
			if b, ok := game.S1MapBldgs(game.S1CurrentMap(g)).Get(target); ok && b.Kind == construction.RadioConsole && game.S1MapGrid(game.S1CurrentMap(g)).InBounds(b.X, b.Y) && !game.S1Fogged(g, b.X, b.Y) && visibleHomeResident(g, pawn) {
				row.Known = true
				if preview, ok := CommsPreview(g, pawn, target); ok {
					v := behaviorCommsView(preview)
					row.Preview = &v
				}
			}
			rows = append(rows, row)
		}
	}
	if game.S1MapRoomDirty(game.S1CurrentMap(g)) || game.S1MapRoomGrid(game.S1CurrentMap(g)) == nil {
		game.S1ReadRooms(g, read)
	} else {
		read()
	}
	return rows, true
}

func tradeOrderReadiness(g *game.Game, p behavior.TradeOrderPair) behavior.TradeOrderReadiness {
	unknown := behavior.TradeOrderReadiness{Pawn: p.Pawn, Target: p.Target}
	id, target := entity.EntityID(p.Pawn), entity.EntityID(p.Target)
	if !visibleHomeResident(g, id) || !game.S1Colonist(g, id) || !game.S1StandingPawn(g, id) || game.S1Care(g).Carry.Carrier(id) != 0 {
		return unknown
	}
	var order command.Order
	var x, y int
	if c := game.S1CaravanByTrader(game.S1Trade(g), target); c != nil {
		pos, ok := game.S1MapPositions(game.S1CurrentMap(g)).Get(target)
		if !ok {
			return unknown
		}
		order, x, y = command.OrderTrade, pos.X, pos.Y
	} else if b, ok := game.S1MapBldgs(game.S1CurrentMap(g)).Get(target); ok && b.Kind == construction.RadioConsole {
		order, x, y = command.OrderUseComms, b.X, b.Y
	} else {
		return unknown
	}
	if game.S1Fogged(g, x, y) {
		return unknown
	}
	pos, _ := game.S1MapPositions(game.S1CurrentMap(g)).Get(id)
	row := unknown
	row.Known = true
	row.Order = uint8(order)
	row.From = behavior.Cell{X: pos.X, Y: pos.Y}
	row.TargetCell = behavior.Cell{X: x, Y: y}
	if order == command.OrderTrade {
		row.PreviewKnown = true
		_, row.PreviewAvailable = TradePreview(g, id, target)
	}
	// Trade resolves the selected identity at execution. The stationary
	// console still requires its exact original building at the cell.
	if order == command.OrderUseComms && game.S1LayerBldgAt(g, x, y, construction.LayerObject) != target {
		row.Reason = game.ReasonGone
		return row
	}
	rec, reason := game.S1ForcedJob(g, id, order, x, y, construction.LayerObject)
	if reason != "" {
		row.Reason = reason
		return row
	}
	if rec.Target != target {
		row.Reason = game.ReasonGone
		return row
	}
	row.JobCell = behavior.Cell{X: rec.TX, Y: rec.TY}
	if game.S1Fogged(g, rec.TX, rec.TY) {
		return unknown
	}
	rec.Forced = true
	var path []pathing.Point
	var ok bool
	game.S1ReadAreaBypass(g, id, rec, func() {
		path, ok = game.S1PathTo(g, id, rec.TX, rec.TY)
	})
	if !ok {
		row.Reason = game.ReasonUnreachable
		return row
	}
	row.Path = make([]behavior.Cell, len(path))
	row.End = row.From
	for i, point := range path {
		if game.S1Fogged(g, point.X, point.Y) {
			return unknown
		}
		row.Path[i] = behavior.Cell{X: point.X, Y: point.Y}
		row.End = row.Path[i]
	}
	row.Ready = true
	return row
}

// behaviorVisitRelations projects a visitor's latest social interaction tick
// and mutual opinions with each home colonist from the per-pawn social log ring.
func behaviorVisitRelations(g *game.Game, id entity.EntityID) (out []behavior.VisitRelation) {
	soc := game.S1Soc(g)
	if soc == nil {
		return nil
	}
	latest := map[entity.EntityID]uint64{}
	for _, e := range game.S1SocialStateLogs(soc)[id] {
		var other entity.EntityID
		switch id {
		case e.A:
			other = e.B
		case e.B:
			other = e.A
		default:
			continue
		}
		if other == 0 || other == id {
			continue
		}
		latest[other] = max(latest[other], e.Tick)
	}
	for _, other := range game.S1HomeColonists(g) {
		if tick, ok := latest[other]; ok {
			out = append(out, behavior.VisitRelation{
				Other:               uint64(other),
				Opinion:             int(game.S1Opinion(g, id, other)),
				OtherOpinion:        int(game.S1Opinion(g, other, id)),
				LastInteractionTick: tick,
			})
		}
	}
	return
}

func (h worldPawnReadHost) personIdentity(id entity.EntityID) (worldpawnread.Person, bool) {
	g := h.g
	p := game.S1PersonOf(g, id)
	if p == nil {
		return worldpawnread.Person{}, false
	}
	bio, _ := game.S1PersonBio(g, id)
	_, skilled := game.S1SkillStateBios(game.S1Sk(g))[id]
	dead := false
	if v, ok := game.S1Vital(g).Get(id); ok && v.Status == health.Dead {
		dead = true
	}
	return worldpawnread.Person{
		Name: coreview.BioName(bio), Where: whereKey(p.Where), Faction: p.Faction,
		HasBio: p.HasBio, HasSkills: skilled, Resident: game.S1IsPawn(g, id), Dead: dead,
	}, true
}

// tradeQuoteFingerprint hashes a stable encoding of the named fields with
// SHA-256 and formats the first 16 bytes in hex with prefix and ":".
func tradeQuoteFingerprint(prefix string, fields map[string]any) string {
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	slices.Sort(names)
	var e quoteHashEncoder
	for _, n := range names {
		e.str(n)
		e.value(reflect.ValueOf(fields[n]))
	}
	sum := sha256.Sum256(e.buf)
	return fmt.Sprintf("%s:%x", prefix, sum[:16])
}

type quoteHashEncoder struct {
	buf []byte
}

func (e *quoteHashEncoder) tag(b byte) { e.buf = append(e.buf, b) }

func (e *quoteHashEncoder) u64(x uint64) { e.buf = binary.LittleEndian.AppendUint64(e.buf, x) }

func (e *quoteHashEncoder) str(s string) {
	e.u64(uint64(len(s)))
	e.buf = append(e.buf, s...)
}

func (e *quoteHashEncoder) value(v reflect.Value) {
	if !v.IsValid() {
		e.tag(0)
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			e.tag(1)
		} else {
			e.tag(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.u64(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		e.u64(v.Uint())
	case reflect.Float32, reflect.Float64:
		e.u64(math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		c := v.Complex()
		e.u64(math.Float64bits(real(c)))
		e.u64(math.Float64bits(imag(c)))
	case reflect.String:
		e.str(v.String())
	case reflect.Array:
		e.u64(uint64(v.Len()))
		for i := range v.Len() {
			e.value(v.Index(i))
		}
	case reflect.Slice:
		if v.IsNil() {
			e.tag(0)
			return
		}
		e.tag(1)
		e.u64(uint64(v.Len()))
		for i := range v.Len() {
			e.value(v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() {
			e.tag(0)
			return
		}
		e.tag(1)
		e.u64(uint64(v.Len()))
		type kv struct{ k, v []byte }
		entries := make([]kv, 0, v.Len())
		it := v.MapRange()
		for it.Next() {
			var ke, ve quoteHashEncoder
			ke.value(it.Key())
			ve.value(it.Value())
			entries = append(entries, kv{ke.buf, ve.buf})
		}
		slices.SortFunc(entries, func(a, b kv) int { return bytes.Compare(a.k, b.k) })
		for _, en := range entries {
			e.buf = append(e.buf, en.k...)
			e.buf = append(e.buf, en.v...)
		}
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			e.tag(0)
			return
		}
		e.tag(1)
		e.value(v.Elem())
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			if t.Field(i).IsExported() {
				e.value(v.Field(i))
			}
		}
	}
}
