// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"slices"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/recipe"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// BehaviorBillRows projects bench bid's bills into the public contract shape,
// attaching the exclusive bench-claim worker from the live production job.
// Guard stays nil until guarded bills are supported.
func BehaviorBillRows(b *craft.Bills, bid entity.EntityID) []behavior.Bill {
	owner, active := coreview.ActiveBillRun(b, bid)
	views := b.AppendViews(nil, bid)
	var out []behavior.Bill
	for i, bl := range views {
		allowed := make(map[string]bool, bl.Ingredients.Len())
		for k := range bl.Ingredients.Len() {
			ing := bl.Ingredients.At(k)
			allowed[ing.Label] = ing.Allowed
		}
		mode := "count"
		switch recipe.Mode(bl.ModeID) {
		case recipe.Forever:
			mode = "forever"
		case recipe.UntilHave:
			mode = "until_have"
		}
		var worker uint64
		if i == active {
			worker = uint64(owner)
		}
		out = append(out, behavior.Bill{
			Recipe:            bl.Recipe,
			Mode:              mode,
			Target:            bl.Target,
			Done:              bl.Done,
			Suspended:         bl.Suspended,
			Waiting:           bl.Waiting,
			ResumeAt:          bl.ResumeAt,
			Status:            bl.Status,
			ActiveWorker:      worker,
			IngredientAllowed: allowed,
			Settings: behavior.BillSettings{
				Store:     bl.Store,
				Zone:      bl.StoreZone,
				Radius:    bl.Radius,
				SkillMin:  bl.SkillMin,
				SkillMax:  bl.SkillMax,
				Worker:    bl.Worker,
				UnpauseAt: bl.UnpauseAt,
				Stuff:     bl.Stuff,
			},
		})
	}
	return out
}

// benchBills are the bills of bench bid in the words of the contract. Guards
// come with the guarded bills.
func benchBills(b *craft.Bills, bid entity.EntityID) (rows []behavior.BenchBill, edit command.ConfigEdit) {
	bills, edit := b.Configuration(bid)
	for _, r := range bills {
		rows = append(rows, behavior.BenchBill{Identity: r.Identity, Revision: r.Revision, Recipe: r.Recipe, Mode: r.Mode,
			Target: r.Target, Done: r.Done, Suspended: r.Suspended, Waiting: r.Waiting, Store: r.Store, Zone: r.Zone,
			Radius: r.Radius, SkillMin: r.SkillMin, SkillMax: r.SkillMax, Worker: r.Worker, UnpauseAt: r.UnpauseAt,
			Forbid: r.Forbid, SearchAt: r.SearchAt, Stuff: r.Stuff, Source: r.Source})
	}
	return rows, edit
}

// configMutations are the settings changed in the last batch on m, with the
// command as it was sent: the core keeps neither its sender nor its request.
func configMutations(g *game.Game, m *game.S1MapState) (out []behavior.ConfigMutation) {
	host, _ := game.S1HostOf(g).(interface {
		SentEdit(command.ConfigMutation) (behavior.Command, bool)
	})
	for _, e := range game.S1MapConfigEdits(m) {
		c, sent := behavior.Command{}, false
		if host != nil {
			c, sent = host.SentEdit(e)
		}
		if !sent {
			c = playerCommand(e.Command)
		}
		out = append(out, behavior.ConfigMutation{Map: e.Map, Owner: e.Owner, Edit: e.Edit, Command: c})
	}
	return out
}

// playerCommand is a command of the core's own queue as the contract has it.
func playerCommand(c command.Command) behavior.Command {
	return behavior.Command{Kind: c.Kind, Pawn: c.Pawn, X: c.X, Y: c.Y, X2: c.X2, Y2: c.Y2, Work: c.Work, Enabled: c.Enabled,
		Build: c.Build, Facing: c.Facing, Order: c.Order, Layer: c.Layer, Stuff: c.Stuff, Recipe: c.Recipe, Index: c.Index,
		Mode: c.Mode, Count: c.Count, Queue: c.Queue, Target: c.Target, Name: c.Name, Store: c.Store, Zone: c.Zone,
		Radius: c.Radius, SkillMin: c.SkillMin, SkillMax: c.SkillMax, Worker: c.Worker, UnpauseAt: c.UnpauseAt,
		Map: c.Map, MapSet: c.MapSet}
}

func behaviorPenSettings(s game.PenSettings) behavior.PenSettings {
	var species []behavior.NativePenSpecies
	if s.Species != nil {
		species = make([]behavior.NativePenSpecies, len(s.Species))
		for i, sp := range s.Species {
			species[i] = behavior.NativePenSpecies{Key: sp.Key, Allow: sp.Allow, Male: sp.Male, Female: sp.Female}
		}
	}
	return behavior.PenSettings{Species: species, AutoCut: slices.Clone(s.AutoCut)}
}

func observationFacilityFullConfig(g *game.Game, m *game.S1MapState, id uint64, mask modapi.FamilyMask) (map[string]any, bool) {
	if id == nativeObsConfigMutationID {
		return observationWorkFoodFieldsConfiguration(g, m, modapi.ObservationFacetConfiguration, id, mask)
	}
	eid := entity.EntityID(id)
	b, ok := game.S1MapBldgs(m).Get(eid)
	if !ok {
		return nil, false
	}
	switch b.Kind {
	case construction.PenMarker:
		previous := game.S1CurrentMap(g)
		game.S1SetMap(g, m)
		defer func() { game.S1SetMap(g, previous) }()
		fields := make(map[string]any)
		valid := true
		game.S1ReadPens(g, func() {
			if mask&nativeObsConfigPenIdentity != 0 {
				fields["Pens.ID"], fields["Pens.X"], fields["Pens.Y"], fields["Pens.Name"] = eid, b.X, b.Y, game.S1PenName(g, eid)
			}
			if mask&nativeObsConfigPenSettings != 0 {
				var edit command.ConfigEdit
				if i := game.S1PenIndex(g, eid); i >= 0 {
					edit = game.S1MapPens(m)[i].Edit
				}
				fields["Pens.Settings"], fields["Pens.LastEdit"] = behaviorPenSettings(game.S1PenSettings(g, eid)), edit
			}
			if mask&(nativeObsConfigPenGeometry|nativeObsConfigPenPopulation|nativeObsConfigPenFeed) != 0 {
				c := game.S1PenRegion(g, eid)
				if c == nil {
					valid = false
					return
				}
				if mask&nativeObsConfigPenGeometry != 0 {
					fields["Pens.Enclosed"], fields["Pens.Bits"] = game.S1PenCacheEnclosed(c), slices.Clone(game.S1PenCacheBits(c))
				}
				if mask&(nativeObsConfigPenPopulation|nativeObsConfigPenFeed) != 0 {
					herd := game.S1PenHerds(g)[eid]
					if mask&nativeObsConfigPenPopulation != 0 {
						var occupants []entity.EntityID
						for _, aid := range game.S1MapAnimalIDs(m) {
							a, ok := game.S1MapAnimals(m).Get(aid)
							pos, present := game.S1MapPositions(m).Get(aid)
							if ok && !a.Dead() && present && game.S1InPenCells(g, c, pos.X, pos.Y) {
								occupants = append(occupants, aid)
							}
						}
						fields["Pens.Animals"], fields["Pens.Occupants"] = len(herd), occupants
					}
					if mask&nativeObsConfigPenFeed != 0 {
						troughs := game.S1PenTroughs(g, eid, c)
						graze, demand, stock := game.S1PenFood(g, eid, c, herd)
						fields["Pens.Troughs"], fields["Pens.GrazePerDay"], fields["Pens.DemandPerDay"], fields["Pens.TroughStock"] = slices.Clone(troughs), graze, demand, stock
					}
				}
			}
		})
		if !valid {
			return nil, false
		}
		return fields, len(fields) != 0
	case construction.FeedingTrough:
		previous := game.S1CurrentMap(g)
		game.S1SetMap(g, m)
		defer func() { game.S1SetMap(g, previous) }()
		fields := make(map[string]any)
		if mask&nativeObsConfigTroughIdentity != 0 {
			var pen entity.EntityID
			game.S1ReadPens(g, func() { pen, _ = game.S1TroughMarker(g, b) })
			fields["Troughs.ID"], fields["Troughs.Pen"], fields["Troughs.X"], fields["Troughs.Y"] = eid, pen, b.X, b.Y
		}
		if mask&nativeObsConfigTroughFilter != 0 {
			t, init := game.S1Troughs(g)[eid]
			fields["Troughs.Filter"], fields["Troughs.Initialized"], fields["Troughs.LastEdit"] = t.Filter, init, t.Edit
		}
		return fields, len(fields) != 0
	default:
		return observationWorkFoodFieldsConfiguration(g, m, modapi.ObservationFacetConfiguration, id, mask)
	}
}
