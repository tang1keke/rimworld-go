// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/activity"
	"rimworld-go/internal/application/game/pathstage"
	"rimworld-go/internal/application/game/sense"
	"slices"

	"rimworld-go/internal/application/commands"
	"rimworld-go/internal/application/game/evlog"
	"rimworld-go/internal/application/game/furnish"
	"rimworld-go/internal/application/game/haul"
	"rimworld-go/internal/application/game/industry"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/pathing"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/building/zone"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/research"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/plant"
)

// ApplyPending applies every queued command now, in order: what the next
// Step would do first. While paused the clock does not move, so this is the
// same state the first phase of that Step would reach (the UI calls it so
// paused actions show at once).
func (g *Game) ApplyPending() {
	g.viewGen++ // view cache (indexes.go): commands may change the state
	g.configEdits = g.configEdits[:0]
	g.phaseCommands()
}

func (g *Game) phaseCommands() {
	if w := g.worldSt; primary(g) && w != nil && (len(w.caravans) != 0 || w.markets.RestorationPending()) {
		market := fleetOf(g).Market()
		market.RestoreVisits(uint64(g.clock.Now()))
		market.RefreshVisits(uint64(g.clock.Now()))
	}
	route := func(c command.Command) commands.Route {
		switch m := cmdMap(g, c); {
		case m == g.mapState:
			return commands.Apply
		case m != nil:
			return commands.Keep // another map's pass applies it (MAP-0)
		}
		return commands.Drop // its map is closed
	}
	for _, c := range g.cmds.Take(uint64(g.clock.Now()), route) {
		g.applyOne(c)
	}
}

// cmdMap is the map c acts on: Command.Map when set, else the viewed map;
// nil for a map that is no longer open (the command is dropped).
func cmdMap(g *Game, c command.Command) *mapState {
	if !c.MapSet {
		return g.view
	}
	return mapByID(g, c.Map)
}

func (g *Game) applyOne(c command.Command) {
	if scriptVetoed(g, c) { // scripts.go: a plugin's validate_command
		return
	}
	if g.fogRefuses(c) { // fog_view.go: no walking into the dark
		return
	}
	if c.Kind == command.MovePawn || c.Kind == command.Prioritize || c.Kind == command.DraftPawn {
		if !slices.Contains(g.pawnIDs, entity.EntityID(c.Pawn)) || !g.onMap(entity.EntityID(c.Pawn)) {
			return
		}
		if _, breaking := g.breaks[entity.EntityID(c.Pawn)]; breaking {
			return // a colonist in a mental break won't take orders
		}
	}
	if c.Kind == command.Prioritize && c.Order == command.OrderDoBill && !g.craft.Bills.BindOrder(&c) {
		return
	}
	if c.Kind == command.MovePawn || c.Kind == command.Prioritize || c.Kind == command.EmergencyTend || c.Kind == command.DropGear && c.Queue { // GEAR-1: a plain drop leaves the queue alone
		id := entity.EntityID(c.Pawn)
		if c.Queue {
			g.queueOrder(id, c)
			return
		}
		if c.Kind == command.Prioritize && (c.Order.NativeOrder() || c.Mode == command.PrioritizeInterrupt) {
			g.replaceOrder(id, c)
			return
		}
		delete(g.orderQueue, id)        // a plain order replaces the queue
		defer g.followPlainOrder(id, c) // order_queue.go: kept to retry if blocked
	}
	switch c.Kind {
	case command.AddOperation, command.RemoveOperation, command.SetDrugPolicy, command.AssignBedOwner,
		command.SetAnimalMaster, command.SetTraining, command.GiftAnimal, command.Capture, command.Arrest,
		command.SetPrisonerMode, command.SetBedForPrisoners, command.FormCaravan, command.CaravanReturn, command.WorldCaravanTrade, command.RecoverCargoToCaravan, command.CaravanSplit, command.EnterMap, command.AttackSettlement, command.CaravanReform, command.AbandonMap, command.SettleHere, command.EncounterAnswer, command.CaravanTravel, command.SetColonyCap, command.SetTankStock, command.NewWanderers,
		command.PaintArea, command.RenameArea, command.AssignArea, command.ReleasePrisoner,
		command.CreateArea, command.DeleteArea, command.InvertArea, // areas.go (PLAY-015)
		command.SetAnimalFollow,                       // train_animals.go (PLAY-015)
		command.SetBedMedical, command.SetPawnBedRest, // care/rest.go (PLAY-020)
		command.SetZoneSow, command.SetZoneCut, command.SetZoneHidden, command.RenameZone,
		command.SetZoneCrop, command.ExpandZone, command.RemoveZoneCells, command.DeleteZone, // zone_cmds.go (PLAY-020)
		command.SetPowerWanted, command.SetThermostat, // power_flick.go, power_heat.go (PLAY-021)
		command.ReconnectPower,                                              // power_flick.go (PWR-4)
		command.SetMedicalCare, command.SetDefaultCare, command.SetSelfTend, // care package (MED-00)
		command.EmergencyTend, command.ReorderOperation, // care package, surgery.go
		command.SetZonePriority, // haul_priority.go (PLAY-023)
		command.ProposeTrade, command.CloseTrade, command.CommsCallTrader, command.CommsGift,
		command.CommsRequestCaravan, command.CommsRequestAid, command.CloseComms, command.DismissVisitorGroup, // trade_session.go, comms.go (PLAY-024)
		command.AcceptQuest, command.DismissQuest, command.RestoreQuest, command.FulfilRequest, command.Negotiate, command.SetRewardPref, command.DevOfferQuest: // quest_host.go (QST-1)
		g.applyHostCommand(c) // host_commands.go (ENG-003)
	case command.SetGameplayToggle, command.SetGameplayLimit, command.SetBenchClean, command.MarkUnload, command.DropGear, command.ConsumeFromPack, command.SetApparelForced:
		senseOf(g).Apply(c) // game/sense (CSE)
	case command.SetName:
		applySetName(g, c) // bio_view.go (RHUD-025)
	case command.RenamePawn:
		applyRenamePawn(g, c)
	case command.SetColonistOrder:
		g.sk.bar.Move(barColonists(g), entity.EntityID(c.Pawn), c.Count) // game/roster (CTL-011)
	case command.EditPawnGroup, command.EditWorkPreset, command.ApplyToPawns: // game/pawngroup (#22): never expands to a group kind
		for _, e := range g.sk.groups.Apply(c, groupHost(g)) {
			g.applyOne(e)
		}
	case command.SetStoryteller:
		g.cmdSetStoryteller(c.Name) // story.go (NG-1)
	case command.SetDifficulty:
		g.cmdSetDifficulty(c.Name) // story.go (NG-1)
	case command.StartReactor, command.LaunchShip, command.BoardShip, command.LeaveShip:
		shipOf(g).Apply(shipHost{g}, c) // story.go: game/ship (AX-8)
	case command.EnterCasket, command.EjectCasket, command.LoadPods, command.LaunchPods, command.SetScannerTarget:
		travelOf(g).Apply(c) // world_stash.go: game/travel (AX-9)
	case command.SetPotPlant: // game/furnish (A2): Build is the construction.PotPlant
		furnish.NewPots(furnishHost{restBedding{g}}).SetPlant(entity.EntityID(c.Target), construction.PotPlant(c.Build))
	case command.ClearOrders:
		delete(g.orderQueue, entity.EntityID(c.Pawn))
	case command.MovePawn:
		g.cmdMove(entity.EntityID(c.Pawn), c.X, c.Y)
	case command.DesignateStockpile:
		kind, proto := stockpileProto(c.Build) // zones.go: Build 1 is a dumping stockpile (PLAY-023)
		proto.AdmitPlugins(g.sk.content.Items) // the run's plugin goods with components (PLG-026)
		g.paintZone(kind, proto, c.X, c.Y, c.X2, c.Y2)
		g.autoHomeRect(c.X, c.Y, c.X2, c.Y2) // home.go
	case command.DesignateWall:
		g.placeFrame(construction.Wall, c.X, c.Y)
	case command.DesignateBed:
		g.placeFrame(construction.Bed, c.X, c.Y)
	case command.DesignateHarvest:
		minX, minY, maxX, maxY := zone.Normalize(c.X, c.Y, c.X2, c.Y2)
		for _, id := range g.plantIDs {
			p, ok := g.plants.Get(id)
			if !ok || !p.HarvestableNow() || g.fogged(p.X, p.Y) { // FOOD-2: from 65 % growth
				continue
			}
			if p.X >= minX && p.X <= maxX && p.Y >= minY && p.Y <= maxY {
				p.Designated = true
				g.setPlant(id, p)
				g.notePlantMark(id) // jobindex.go
			}
		}
	case command.DesignateCancel:
		g.cancelRect(c.X, c.Y, c.X2, c.Y2)
	case command.DesignateBuild:
		kind, stuff := construction.Kind(c.Build), item.Kind(c.Stuff)
		if !construction.StuffOK(kind, stuff) {
			stuff = construction.DefaultStuff(kind) // zero value or a mismatch: default material
		}
		if !g.buildLocked(kind) {
			g.placeFrameStuff(kind, stuff, construction.ParseFacing(c.Facing), c.X, c.Y)
			construction.TintFrame(g.frames.Ref(g.layerFrameAt(c.X, c.Y, construction.LayerFloor)), c.Index) // AX-3: a carpet floor's colour
		}
	case command.DesignateCut:
		g.markCut(c.X, c.Y, c.X2, c.Y2, true)
	case command.DesignateMine:
		g.markMine(c.X, c.Y, c.X2, c.Y2, true)
	case command.DesignateSmooth:
		g.markSmooth(c.X, c.Y, c.X2, c.Y2, true) // smooth.go
	case command.AddBill, command.SetBill, command.RemoveBill, command.ConfigureBill, command.SetBillIngredient, command.ReorderBill, command.SetStorageSource, command.SetBillRange:
		id, stamp := g.craft.Bills.Apply(c)
		remapSuspendedBill(g, c, id, stamp)
		recordConfigEdit(g, c, id, stamp)
	case command.DesignateGrowZone:
		if !g.cropLocked(plant.Species(c.Build)) {
			g.addGrowZone(c.X, c.Y, c.X2, c.Y2, c.Build)
			g.autoHomeRect(c.X, c.Y, c.X2, c.Y2) // home.go
		}
	case command.SetResearch:
		g.lab.Pick(research.Project(c.Build)) // game/research
	case command.DevFinishResearch:
		g.lab.DevFinish() // game/research (RSCH-1): the Research tab's dev finish
	case command.DesignateTame:
		g.markTame(c.X, c.Y, c.X2, c.Y2, true)
	case command.SetPenSettings:
		recordConfigEdit(g, c, entity.EntityID(c.Target), g.setPenSettings(entity.EntityID(c.Target), c.Name))
	case command.DesignatePen:
		g.paintZone(zone.KindPen, zone.Zone{}, c.X, c.Y, c.X2, c.Y2)
		g.autoHomeRect(c.X, c.Y, c.X2, c.Y2) // home.go
	case command.ReleaseAnimal:
		g.releaseAnimal(entity.EntityID(c.Pawn))
	case command.SetTroughFilter:
		recordConfigEdit(g, c, entity.EntityID(c.Target), g.setTroughFilter(entity.EntityID(c.Target), c.Mode))
	case command.CancelFrame:
		g.cancelFrame(entity.EntityID(c.Target)) // frame_view.go
	case command.SetAutoRefuel: // REF-1: a burner's Auto refuel switch; fish tanks, beds, hostile burners ignore it
		if b, ok := g.bldgs.Get(entity.EntityID(c.Target)); ok && industry.Controllable(b) {
			b.NoAutoRefuel, g.viewGen = !c.Enabled, g.viewGen+1
			g.bldgs.Set(entity.EntityID(c.Target), b)
		}
	case command.SetForbidden:
		g.setForbidden(entity.EntityID(c.Target), c.Enabled) // forbid.go
	case command.DesignateForbid:
		g.markForbidden(c.X, c.Y, c.X2, c.Y2, c.Enabled)
	case command.SetHaulMark:
		g.setHaulMark(entity.EntityID(c.Target), c.Enabled) // haul_claim.go
	case command.DesignateHaul:
		g.markHaul(c.X, c.Y, c.X2, c.Y2, c.Enabled)
	case command.DismissLetter:
		g.dismissLetter(c.Target) // letters.go: an unknown id is ignored
	case command.AcceptLetter:
		g.acceptLetter(c.Target) // letters.go (SIM-063): a rescued stranger joins
	case command.AnswerLetter: // EAI-031
		g.answerLetter(c.Target, int(c.Mode)) // incident_queue.go
	case command.DesignateDeconstruct:
		g.markDeconstruct(c.X, c.Y, c.X2, c.Y2, true)
	case command.DesignateHunt:
		g.markHunt(c.X, c.Y, c.X2, c.Y2, true)
	case command.DraftPawn:
		g.setDraft(entity.EntityID(c.Pawn), c.Enabled)
	case command.Prioritize:
		if c.Order.TargetsPawn() { // care/forced.go (SIM-062): orders on a pawn
			g.care.Force(entity.EntityID(c.Pawn), c.Order, entity.EntityID(c.Target))
			return
		}
		g.prioritize(entity.EntityID(c.Pawn), c.Order, c.X, c.Y, construction.Layer(c.Layer))
	case command.SetWorkEnabled:
		t, ok := work.FromCommand(c.Work)
		if !ok {
			return
		}
		v := 0
		if c.Enabled {
			v = work.DefaultPriority
		}
		g.setPriority(entity.EntityID(c.Pawn), t, v)
	case command.SetWorkPriority:
		if t, ok := work.FromCommand(c.Work); ok {
			g.setPriority(entity.EntityID(c.Pawn), t, c.Count)
		}
	case command.SetSchedule:
		g.setSchedule(entity.EntityID(c.Pawn), c.Index, schedule.Activity(c.Mode))
	case command.DesignateRoof:
		g.designateRoof(c.X, c.Y, c.X2, c.Y2, true)
	case command.DesignateRemoveRoof:
		g.designateRoof(c.X, c.Y, c.X2, c.Y2, false)
	case command.Undesignate:
		g.undesignate(c.Order, c.X, c.Y, c.X2, c.Y2)
	case command.MoveBuilding:
		g.moveBuilding(entity.EntityID(c.Target), construction.Facing(c.Facing), c.X, c.Y) // move.go
	case command.DesignatePlan:
		g.paintPlan(c.X, c.Y, c.X2, c.Y2, c.Enabled) // plan.go
	case command.OpenCasket:
		g.orderOpenCasket(entity.EntityID(c.Target)) // casket.go
	case command.SetHomeAuto:
		g.setHomeAuto(c.Enabled) // home.go
	case command.DesignateSnowClear:
		g.paintSnowClear(c.X, c.Y, c.X2, c.Y2, c.Enabled) // game/snow
	case command.DesignateHome:
		g.paintHome(c.X, c.Y, c.X2, c.Y2, c.Enabled) // home.go
	case command.DevStartFire:
		g.devStartFire(c.X, c.Y) // fire.go (PLAY-015)
	case command.ScriptMessage, command.ScriptSpawn, command.ScriptOrder, command.ScriptPlace, command.ScriptAction:
		applyScript(g, c) // scripts.go (PLG-060)
	case command.SetDoorHoldOpen, command.SetMortarTarget, command.ClearMortarTarget, command.SetTurretHold:
		if g.combat.Orders.Apply(c) { // combat/orders.go (DEF-3): doors, turrets, mortars
			g.structVer++ // a door held open (or let close) changes the hostiles' way (defense.go shutDoors)
		}
	case command.SetStockpileFilter, command.SetStockpileSpecial, command.PasteStockpile, command.HaulUrgently, command.LinkStorage,
		command.UnlinkStorage:
		g.cmdStockpile(c) // zones.go (PRD-4, STO-2): storage filters, groups, urgent hauls
	case command.SetFireAtWill, command.SetHoldPosition, command.ThrowGrenade, command.DropWeapon, command.PopSmokepop,
		command.SetThreatResponse:
		g.combat.Drafts.Apply(c) // combat/draft.go (DEF-4, CBT-2): drafted control, drop or stow a weapon
	case command.SetZoneOverlay: // STO-2: a view toggle the UI keeps
	case command.ToggleVent: // TEMP-1: a colonist flicks the vent open or shut, like a power toggle (power_flick.go)
		if b := g.bldgs.Ref(entity.EntityID(c.Target)); b != nil && b.Kind == construction.Vent {
			g.cmdSetPowerWanted(entity.EntityID(c.Target), c.Enabled)
		}
	case command.SetAutoSlaughter:
		g.herdOf().Auto.Apply(c) // game/herd (FOOD-3)
	case command.SetFoodPolicy, command.EditFoodPolicy:
		g.sk.diet.Apply(c, dietEaters{g}) // game/diet (FOOD-4): food policies
	case command.SetApparelPolicy, command.EditApparelPolicy, command.ClearForcedApparel:
		applyOutfit(g, c) // apparel.go: game/outfit (GEAR-3)
	case command.DesignateUninstall, command.Reinstall, command.DesignateStrip, command.DesignateOpen, command.DesignateClaim,
		command.DesignateChopWood, command.DesignateSlaughter, command.DesignateRemoveFloor, command.DesignateDeleteZone,
		command.DesignateClearRoofArea, command.DesignateClearNoRoofArea:
		applyOrder(g, c) // move.go, game/orders (AX-1)
	}
}

func (g *Game) cmdMove(id entity.EntityID, x, y int) {
	if !g.alive(id) {
		return
	}
	g.interrupt(id, job.Cancelled)
	rec := job.Record{Kind: job.Move, TX: x, TY: y, Forced: true}
	g.startJob(id, rec)
}

// undesignate clears only the designation named by o in the rectangle;
// zones, blueprints and other marks stay (unlike cancelRect).
func (g *Game) undesignate(o command.Order, x1, y1, x2, y2 int) {
	minX, minY, maxX, maxY := zone.Normalize(x1, y1, x2, y2)
	switch o {
	case command.OrderHarvest:
		g.unmarkHarvest(minX, minY, maxX, maxY)
	case command.OrderCut:
		g.markCut(minX, minY, maxX, maxY, false)
	case command.OrderHunt:
		g.markHunt(minX, minY, maxX, maxY, false)
	case command.OrderTame:
		g.markTame(minX, minY, maxX, maxY, false)
	case command.OrderMine:
		g.markMine(minX, minY, maxX, maxY, false)
	case command.OrderSmooth:
		g.markSmooth(minX, minY, maxX, maxY, false)
	case command.OrderDeconstruct:
		g.markDeconstruct(minX, minY, maxX, maxY, false)
	default:
		unmarkOrder(g, o, minX, minY, maxX, maxY) // move.go (AX-1)
	}
}

// unmarkHarvest drops harvest marks on plants in the (normalized) rectangle.
func (g *Game) unmarkHarvest(minX, minY, maxX, maxY int) {
	for _, id := range g.plantIDs {
		p, ok := g.plants.Get(id)
		if !ok {
			continue
		}
		if p.X >= minX && p.X <= maxX && p.Y >= minY && p.Y <= maxY {
			p.Designated = false
			g.setPlant(id, p)
		}
	}
}

func (g *Game) cancelRect(x1, y1, x2, y2 int) {
	minX, minY, maxX, maxY := zone.Normalize(x1, y1, x2, y2)
	keptFrames := g.frameIDs[:0]
	var refund []entity.EntityID
	for _, id := range g.frameIDs {
		fr, ok := g.frames.Get(id)
		if !ok {
			continue
		}
		if fr.X >= minX && fr.X <= maxX && fr.Y >= minY && fr.Y <= maxY {
			refund = append(refund, id)
			continue
		}
		keptFrames = append(keptFrames, id)
	}
	g.frameIDs = keptFrames
	for _, id := range refund {
		fr, _ := g.frames.Get(id)
		g.unmarkReplaced(fr)
		g.frames.Delete(id)
		g.refundFrame(id, fr)                               // frame_view.go: delivered materials back
		g.reorientFootprint(fr.Kind, fr.Facing, fr.X, fr.Y) // a cancelled wall no longer lines doors up
	}
	g.markDeconstruct(x1, y1, x2, y2, false)
	g.markCut(x1, y1, x2, y2, false)
	g.markMine(x1, y1, x2, y2, false)
	g.markSmooth(x1, y1, x2, y2, false)
	g.markHunt(x1, y1, x2, y2, false)
	g.markTame(x1, y1, x2, y2, false)
	g.markHaul(x1, y1, x2, y2, false)                                        // haul_claim.go
	g.zones.Clear(zone.Rect{MinX: minX, MinY: minY, MaxX: maxX, MaxY: maxY}) // zones.go: shrinks or splits
	g.clearRoofPlans(minX, minY, maxX, maxY, roofCancel)
	ordersOf(g).Cancel(minX, minY, maxX, maxY) // game/orders (AX-1): uninstall, strip and open marks
	g.unmarkGrass(minX, minY, maxX, maxY)      // grass.go
	g.unmarkHarvest(minX, minY, maxX, maxY)
}

func (g *Game) phaseNeeds() {
	now := uint64(g.clock.Now())
	for roster, ids := range [...][]entity.EntityID{g.pawnIDs, g.raiderIDs} {
		for _, id := range ids {
			if roster == 1 && !g.onMap(id) {
				continue
			}
			v, ok := g.vital.Get(id)
			if !ok || v.Status == health.Dead {
				continue
			}
			g.wakeFromAnaesthetic(id, &v, now)
			g.heal(id, &v, now)
			doseOf(g).Tick(id, now)
			if v, _ = g.vital.Get(id); v.Status == health.Dead {
				continue
			}
			if roster == 1 && (now+uint64(id)*moodStagger)%moodPeriod == 0 {
				g.stepMood(id)
			}
			if v.Status == health.Downed {
				g.stainDowned(id, now)
				j, _ := g.jobs.Get(id)
				g.downedHunger(id, now, j.Kind == job.Sleep && j.State == job.Do && !g.care.BeingCaptured(id))
				continue
			}
			j, _ := g.jobs.Get(id)
			n, _ := g.need.Get(id)
			if j.Kind != job.Sleep || j.State != job.Do {
				n = g.decayNeeds(id, n, now)
				g.need.Set(id, n)
				if roster == 0 {
					g.drainJoy(id, now)
				}
				if roster == 0 || g.prison.Is(id) {
					g.rest.Needs.Tick(id, now)
				}
			}
			if roster == 0 {
				g.skillsDaily(id, now)
			}
			if n.Exhausted() {
				g.down(id, health.CauseNoBed)
				g.rest.InPlace(id)
			}
		}
	}
}

func (g *Game) down(id entity.EntityID, cause health.Cause) {
	g.interrupt(id, job.Cancelled)
	if cause == health.CauseNoBed {
		g.logEvent(id, logEntry{Kind: evlog.Collapsed})
	} else {
		g.logEvent(id, logEntry{Kind: evlog.Downed})
	}
	delete(g.calm, id) // lying down ends any flight
	v, _ := g.vital.Get(id)
	adaptationLoss(g, id, cause, false)
	v.Status, v.Cause, v.DownedTick = health.Downed, cause, uint64(g.clock.Now())
	g.vital.Set(id, v)
}

func (g *Game) releaseBed(id entity.EntityID) {
	for _, bid := range g.bldgIDs {
		b, ok := g.bldgs.Get(bid)
		if !ok || construction.BedSlot(b, uint64(id)) < 0 {
			continue
		}
		g.bldgs.Set(bid, construction.ReleaseBed(b, uint64(id)))
	}
}

// sleepCellFor is where pawn id lies in bed b: its own slot's head cell
// (the slot it holds, else the slot it would get).
func (g *Game) sleepCellFor(id entity.EntityID, b construction.Building) (int, int) {
	slot := construction.BedSlot(b, uint64(id))
	if slot < 0 {
		slot = construction.BedSlot(construction.ClaimBed(b, uint64(id)), uint64(id))
	}
	return construction.SleepCell(b.Kind, b.Facing, b.X, b.Y, slot)
}

func (g *Game) alive(id entity.EntityID) bool {
	v, ok := g.vital.Get(id)
	return ok && v.Status == health.Alive
}

func (g *Game) interrupt(id entity.EntityID, reason job.FailReason) {
	j, ok := g.jobs.Get(id)
	if !ok {
		return
	}
	senseOf(g).Tidy.Forget(id) // game/sense: an interrupted tidy is not resumed
	g.dropCarry(id)
	g.care.DropPatient(id)
	g.reserve.ReleaseOwner(id)
	g.releaseDelivery(id)
	if j.Kind != job.None && j.State != job.Idle && j.State != job.Complete {
		j.State = job.Fail
		j.Fail = reason
		j.Path = nil
		g.jobs.Set(id, j)
	}
	g.jobs.Set(id, job.Record{})
}

func (g *Game) dropCarry(id entity.EntityID) {
	j, ok := g.jobs.Get(id)
	if !ok || j.Carry == 0 {
		return
	}
	if senseOf(g).Gear.BackToPack(id, j.Carry) { // game/sense (CSE-037)
		j.Carry = 0
		g.jobs.Set(id, j)
		return
	}
	pos, _ := g.positions.Get(id)
	st, ok := g.stacks.Get(j.Carry)
	if !ok {
		return
	}
	st.Carrier = 0
	st.X, st.Y = pos.X, pos.Y
	claim(&st) // haul_claim.go: what a colonist put down is the colony's
	g.mergeOrSet(j.Carry, st)
	j.Carry = 0
	g.jobs.Set(id, j)
}

func (g *Game) phaseAI() {
	g.postSweep() // postpone.go: hourly
	for _, id := range g.pawnIDs {
		act := g.activityOf(id)
		if act == schedule.Recreation && !recreationEligible(g, id) {
			act = schedule.Anything
		}
		if act != schedule.Sleep {
			g.rest.Unmark(id) // free time ends with the Sleep block
		}
		v, _ := g.vital.Get(id)
		if v.Status == health.Dead {
			delete(g.calm, id)
			g.rest.Unmark(id)
			g.care.Rest.Clear(id) // care/rest.go
			g.reserve.ReleaseOwner(id)
			g.releaseDelivery(id)
			continue
		}
		if v.Status == health.Downed {
			g.mind.Downed(id) // mind: a catatonic pawn recovers; a downed breaker calms
			j, _ := g.jobs.Get(id)
			if v.Cause == health.CauseNoBed && j.Kind != job.Sleep {
				g.rest.InPlace(id)
			}
			continue
		}
		j, _ := g.jobs.Get(id)
		was := j // for Guard.Defend: a walk it started goes on into the attack on arrival
		if j.State == job.Complete || j.State == job.Fail {
			g.postponeJob(id, j) // postpone.go: blocked or out of reach
			if j.Forced {
				g.forcedJobEnded(id, j) // a blocked order goes back on the queue
			}
			g.dropCarry(id)
			g.care.DropPatient(id)
			g.reserve.ReleaseOwner(id)
			g.releaseDelivery(id)
			g.jobs.Set(id, job.Record{})
			if senseOf(g).Tidy.After(id, j) { // game/sense: back to what a tidy interrupted
				was, _ = g.jobs.Get(id)
			}
			j, _ = g.jobs.Get(id)
		}
		g.releaseStaleDelivery(id, j) // a delivery swapped out without an interrupt
		g.updateRestWork(id)          // care/rest.go: starts and ends bed rest
		if g.mind.Tick(id, j) {
			continue // acting out: no orders, no work
		}
		if g.fireDanger(id, j) {
			continue // fire_danger.go: caught in fire, or idling beside it
		}
		if g.socialDuty(id, j) {
			continue // gathering.go: a party, wedding or social fight
		}
		// an unarmed colonist runs from an attacker before its orders,
		// work or sleep; queued orders wait for it to calm down (flee.go)
		if !g.drafted(id) && !g.fightsBack(id) && g.combat.Guard.Defend(id, was) {
			continue
		}
		if g.orderDue(id) && !g.followingOrder(id) && (g.drafted(id) || !needs.SleepScheduled(act)) {
			g.nextOrder(id)
			continue
		}
		if g.drafted(id) {
			// drafted pawns only follow direct orders, but fire at
			// hostiles in range when standing idle
			if j.Kind == job.None || j.State == job.Idle {
				g.combat.Strikes.AutoEngage(id)
			}
			continue
		}
		if g.fightsBack(id) && g.combat.Guard.Defend(id, was) {
			continue
		}
		if thermalRecovery(g, id, j) {
			continue
		}
		j, _ = g.jobs.Get(id)
		if g.care.Rest.On(id) {
			if g.care.Rest.Slot(id, j) { // care/rest.go: in bed until well again
				continue
			}
			j, _ = g.jobs.Get(id) // no bed to be had: it carries on
		}
		n, _ := g.need.Get(id)

		busy := j.Kind != job.None && j.State != job.Idle
		// A tired colonist sleeps whenever its schedule allows it (not in
		// Work hours, where it keeps going until it collapses). Rest at
		// zero never reaches here: phaseNeeds has already collapsed it.
		tired := n.Tired() && needs.SleepAllowed(act)
		// The schedule comes first: at bedtime a colonist drops whatever it
		// is doing (even a prioritized order) and goes to bed, eating first
		// if it is hungry. Only drafting overrides it. One that already
		// woke fully rested this block has free time until it tires.
		if needs.SleepScheduled(act) && n.Rest >= needs.Full {
			g.rest.MarkRested(id)
		}
		bedtime := needs.SleepScheduled(act) && (!g.rest.RestedFree(id) || n.Tired())
		if bedtime && j.Kind != job.Sleep && !j.Kind.Eating() && j.Kind != job.Warm {
			if busy {
				g.interrupt(id, job.Interrupted)
			}
			if n.Hungry() && g.seekFood(id) {
				g.assignEat(id)
			} else {
				g.rest.Assign(id)
			}
			continue
		}
		if busy && j.Kind.IsIdle() {
			needy := n.Hungry() && g.seekFood(id) || tired
			if !needy && (uint64(g.clock.Now())+uint64(id))%idleRecheck != 0 {
				continue // keep idling; look for real work now and then
			}
			busy = false
		}
		if busy && j.Forced {
			continue // player-prioritized: finish it first
		}
		if busy {
			if n.Hungry() && !j.Kind.Eating() && (j.Kind != job.Sleep || n.Hunger <= needs.RavenousAt) && g.seekFood(id) { // FOOD-1: sleepers wake ravenous
				g.interrupt(id, job.Interrupted)
				g.assignEat(id)
				continue
			}
			if tired && j.Kind != job.Sleep && !j.Kind.Eating() && j.Kind != job.Warm {
				g.interrupt(id, job.Interrupted)
				g.rest.Assign(id)
				continue
			}
			g.dressInterrupt(id, j) // apparel.go: drop work for a better outfit
			continue
		}

		if senseOf(g).Gear.Assign(id) { // game/sense (CSE-005, 039): a meal from the pack, a marked unload, a spare meal
			continue
		}
		if n.Hungry() && g.seekFood(id) {
			g.assignEat(id)
			continue
		}
		if tired || bedtime {
			g.rest.Assign(id)
			continue
		}
		// a free-time activity still running when work was looked for
		var idling job.Record
		if j.Kind.IsIdle() && j.Active() {
			idling = j
		}
		if !needs.WorkScheduled(act) || needs.JoyPriority(act, joyForScheduling(g, id)) {
			if g.assignWear(id) || doseOf(g).Assign(id) { // game/dose: a drink or a craving first
				continue
			}
			if !senseOf(g).TopOff.Wants(id, joyForScheduling(g, id)) && g.assignWorkByPriority(id) { // game/sense (CSE-002)
				continue
			}
			g.keepIdling(id, idling) // recreation: free time
			continue
		}
		if g.dressCheck(id) { // apparel.go: change into a better outfit before work
			continue
		}
		if g.assignWorkByPriority(id) {
			continue
		}
		if g.assignWear(id) || doseOf(g).Assign(id) {
			continue
		}
		g.keepIdling(id, idling) // nothing to do: free time
	}
}

// keepIdling carries on with a running free-time activity, or picks a new
// one. A work giver that tried and failed may have written a failed job
// over the activity; that must not restart it every idle recheck.
func (g *Game) keepIdling(id entity.EntityID, idling job.Record) {
	cur, _ := g.jobs.Get(id)
	if cur.Kind.IsIdle() && cur.Active() {
		return
	}
	if idling.Kind != job.None && (cur.Kind == job.None || cur.State == job.Fail) &&
		(idling.Target == 0 || g.reserve.TryEntity(id, idling.Target)) {
		g.jobs.Set(id, idling)
		return
	}
	g.assignIdle(id)
}

func (g *Game) startJob(id entity.EntityID, rec job.Record) bool {
	return startJobWithPath(g, id, rec, nil, false)
}

// startJobWithPath consumes a route already admitted by the forced-order
// owner. Normal autonomous work still uses the ordinary budgeted search.
func startJobWithPath(g *Game, id entity.EntityID, rec job.Record, path []pathing.Point, prepared bool) bool {
	if r, ok := senseOf(g).Tidy.Before(id, rec); ok { // game/sense (CSE-017)
		rec = r
	}
	if j, _ := g.jobs.Get(id); (j.Kind == job.Read || j.Kind == job.SocialRelax) && rec.Kind != j.Kind {
		g.dropCarry(id) // game/books (AX-7), CSE-008: work replaces reading or a relax; the book or drink is put down
	}
	g.reserve.ReleaseOwner(id)
	g.releaseDelivery(id) // a replaced delivery gives its shares back
	// areas.go: a job outside the pawn's allowed area fails fast
	if g.areaRejects(id, rec) {
		g.rejectOutOfArea(id, rec)
		return false
	}
	if g.areaBypass(id, rec) { // areas.go: a forced or exempt job paths anywhere
		defer g.endAreaBypass()
	}
	if rec.Target != 0 && rec.Kind != job.Attack && rec.Kind != job.Move && rec.Kind != job.Sleep && !claimJobTarget(g, id, rec) || // a Move's Target is a foe: several may go for one
		!haul.ClaimAll(g.reserve, haulHost{g}, id, rec.Pickups) {
		g.reserve.ReleaseOwner(id)
		rec.State = job.Fail
		rec.Fail = job.Reserved
		g.jobs.Set(id, rec)
		return false
	}
	// a move or a sow holds its tile: one pawn per sowing cell (PLAY-020)
	if (rec.Kind == job.Move || rec.Kind == job.Sow) && !g.reserve.TryTile(id, rec.TX, rec.TY) {
		g.reserve.ReleaseOwner(id)
		rec.State = job.Fail
		rec.Fail = job.Reserved
		g.jobs.Set(id, rec)
		return false
	}
	// a delivery route (HAUL-001) books frames through incoming shares
	// and holds only its spare stockpile cell
	if rec.Kind.Hauls() && len(rec.Route) == 0 && !g.reserve.TryTile(id, rec.DestX, rec.DestY) ||
		rec.HasSpare && !g.reserve.TryTile(id, rec.SpareX, rec.SpareY) {
		g.reserve.ReleaseOwner(id)
		rec.State = job.Fail
		rec.Fail = job.Reserved
		g.jobs.Set(id, rec)
		return false
	}
	ok := prepared
	if !prepared {
		path, ok = g.pathToJob(id, rec.TX, rec.TY) // paths.go: long searches are budgeted
	}
	if !ok && g.pathDeferred() {
		g.reserve.ReleaseOwner(id)
		rec.State = job.Fail
		rec.Fail = job.Reserved // not unreachable: tried again next tick
		g.jobs.Set(id, rec)
		return false
	}
	if !ok {
		g.reserve.ReleaseOwner(id)
		rec.State = job.Fail
		rec.Fail = job.Unreachable
		g.jobs.Set(id, rec)
		g.postponeJob(id, rec) // postpone.go: givers move on to the next target
		return false
	}
	rec.Path = path
	rec.PathI = 0
	if len(path) == 0 {
		if rec.Kind == job.Move {
			rec.State = job.Complete
		} else {
			rec.State = job.Do
		}
	} else {
		rec.State = job.Goto
	}
	g.jobs.Set(id, rec)
	return true
}

func (g *Game) pathTo(id entity.EntityID, tx, ty int) ([]pathing.Point, bool) {
	return g.pathToVia(id, tx, ty, !g.noRegions())
}

// pathToVia is pathTo; with regions, targets in another component fail at
// once instead of costing a flood of the start's (paths.go).
func (g *Game) pathToVia(id entity.EntityID, tx, ty int, regions bool) ([]pathing.Point, bool) {
	pos, _ := g.positions.Get(id)
	if pos.X == tx && pos.Y == ty {
		return nil, true
	}
	q := g.pathQuery(id)
	reach := g.reachFrom(id, pos, regions)
	if !regions {
		q = plainSoft(q) // area_soft.go: a plain search (self-check reference), same costs
	}
	if q.Walkable(tx, ty) && cellStandable(g, tx, ty) {
		if !reach.OK(tx, ty) {
			return nil, false
		}
		return g.findPathVia(id, q, regions, pos.X, pos.Y, tx, ty)
	}
	if pathing.Adjacent(pos.X, pos.Y, tx, ty) {
		return nil, true
	}
	return pathstage.BestAdjacent(tx, ty, q.Walkable, func(x, y int) bool { return cellStandable(g, x, y) },
		reach.OK, func(x, y int) ([]pathing.Point, bool) {
			return g.findPathVia(id, q, regions, pos.X, pos.Y, x, y)
		})
}

// hasEdible reports free food anywhere; corpses count for a pawn that
// eats them (malnourished, FOOD-1).
func (g *Game) hasEdible(corpses bool) bool {
	for _, id := range g.itemIDs {
		st, ok := g.stacks.Get(id)
		if !ok || !st.Kind.IsFood() && !(corpses && animal.EdibleCorpse(st)) || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden {
			continue
		}
		if g.reserve.Free(id, st.Qty) <= 0 {
			continue // RES-1: every portion claimed by eaters already on their way
		}
		return true
	}
	return false
}

// foodRetry is how long a colonist whose food is out of reach waits before
// trying to eat again (it works or sleeps meanwhile instead of retrying
// every tick).
const foodRetry = 500

// seekFood reports whether pawn id should go looking for food now.
func (g *Game) seekFood(id entity.EntityID) bool {
	if uint64(g.clock.Now()) < g.noFood[id] {
		return false
	}
	if g.hasEdible(body.Malnutrition(g.bodies[id]) > 0) || g.haul.store.Paste.Ready(haulHost{g}, haulHost{g}) {
		return true
	}
	if len(senseOf(g).Gear.FoodDonors()) == 0 {
		return false
	}
	donor, entry, x, y, ok := g.peerPackedMeal(id, id)
	if !ok {
		return false
	}
	g.haul.peerMeal = sense.PeerChoice{Eater: id, Donor: donor, Entry: entry, X: x, Y: y, At: uint64(g.clock.Now())}
	return true
}

func (g *Game) assignEat(id entity.EntityID) {
	best, bx, by, paste := mealFor(g, id, id) // food.go: a stack, or paste that scores better (STO-2)
	if paste && g.startJob(id, g.haul.store.Paste.Job(best, bx, by)) {
		return
	}
	if best == 0 || paste {
		if donor, entry, px, py, ok := g.peerMealForAssignment(id); ok && g.startJob(id, job.Record{
			Kind: job.EatFromPeerPack, Target: donor, BillIndex: int(entry), TX: px, TY: py,
		}) {
			return
		}
		// Only the ordinary search may impose the historical general retry.
		if paste || g.hasEdible(body.Malnutrition(g.bodies[id]) > 0) {
			g.noFood[id] = uint64(g.clock.Now()) + foodRetry
		}
		return
	}
	if !g.startJob(id, job.Record{
		Kind: job.Eat, Target: best, TX: bx, TY: by, WorkLeft: needs.EatWorkTicks,
	}) {
		g.noFood[id] = uint64(g.clock.Now()) + foodRetry
	}
}

func (g *Game) assignHaul(id entity.EntityID) bool {
	pos, _ := g.positions.Get(id)
	return g.assignDelivery(id) || g.haulToStockpile(id, pos, g.itemIDs, 0) // nothing to supply (or it fell through)
}

// assignDelivery carries materials to frames: Construct and Haul work both (WRK-003).
func (g *Game) assignDelivery(id entity.EntityID) bool {
	pos, _ := g.positions.Get(id)
	for range workTries {
		rec, shares, ok := g.planDelivery(id, pos)
		if !ok {
			break
		}
		if g.startDelivery(id, rec, shares) {
			return true
		}
		if !g.postponedFor(id, job.Haul, rec.Target, 0, 0) {
			break // not out of reach: planning again picks the same load
		}
	}
	return false
}

// haulToStockpile carries the nearest loose stack to a stockpile, trying
// the next nearest when one can't be started (postponed or out of reach:
// SIM-027), at most workTries stacks; kinds with no stockpile room are
// skipped once found full. It looks among ids (every item, or the urgent
// ones, STO-2) and with dest set only stores in zones of that kind (a
// hauler filling hoppers).
func (g *Game) haulToStockpile(id entity.EntityID, pos Position, ids []entity.EntityID, dest zone.Kind) bool {
	var tried []entity.EntityID
	var full []item.Kind
	var takes [256]int8 // filterMatches per kind (0 unknown, 1 yes, -1 no): zones don't change here
	var postBuf [8]entity.EntityID
	var prio haulPrio // haul_priority.go: storage priorities (PLAY-023)
	g.pruneStored()
	for range workTries {
		var best item.Stack
		var bestID entity.EntityID
		bestD := 1 << 30
		found := false
		// For a stack not put off, postponedFor is false and prunes
		// nothing: its pure filters then run cheapest-first (most loose
		// stacks already lie on a stockpile that takes them). A put-off
		// one keeps the original order, so pruning is unchanged.
		post := g.postponedTargets(id, job.Haul, postBuf[:0])
		g.haul.cands = g.haul.cands[:0] // HAUL-002: the piles a load may gather
		for _, iid := range ids {
			st := g.stacks.Ref(iid) // read only: nothing below changes the store
			if st == nil || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden || leftFound(st) || dest != 0 && !zone.UniverseHas(dest, st.Kind) {
				continue // leftFound (haul_claim.go): found on the map, unmarked
			}
			off := len(post) > 0 && slices.Contains(post, iid)
			if !off && g.staysStored(iid, st, &prio) {
				continue
			}
			free := g.reserve.FreeFor(id, iid, st.Qty) // RES-1: the part other pawns haven't claimed
			if free <= 0 {
				continue
			}
			if slices.Contains(tried, iid) || slices.Contains(full, st.Kind) || off && g.postponedFor(id, job.Haul, iid, 0, 0) {
				continue
			}
			if off && g.staysStored(iid, st, &prio) {
				continue
			}
			if takes[st.Kind] == 0 {
				takes[st.Kind] = -1
				if g.filterMatches(st.Kind) {
					takes[st.Kind] = 1
				}
			}
			if takes[st.Kind] < 0 {
				continue
			}
			g.haul.cands = append(g.haul.cands, haul.Cand{ID: iid, X: st.X, Y: st.Y, Qty: free})
			d := pathing.Dist(pos.X, pos.Y, st.X, st.Y)
			if !found || d < bestD || (d == bestD && iid < bestID) {
				found, bestD, bestID, best = true, d, iid, *st
				best.Qty = free
			}
		}
		if !found {
			return false
		}
		dx, dy, ok := g.haulDest(id, best, dest) // haul_priority.go: up a priority for a stored stack
		if !ok {
			if g.inMatchingStockpileAt(best.Kind, best.X, best.Y) {
				tried = append(tried, bestID) // a re-haul with no room above (its area): this stack only
			} else {
				full = append(full, best.Kind)
			}
			continue
		}
		rec := job.Record{Kind: job.HaulKind(dest == zone.KindHopper), Target: bestID, TX: best.X, TY: best.Y, DestX: dx, DestY: dy} // FOOD-4: FillHopper
		if g.startJob(id, planGather(g, id, rec, best)) {
			return true
		}
		tried = append(tried, bestID)
	}
	return false
}

// planGather is stockpile haul rec of stack first with its load planned
// (HAUL-002, game/haul): Count caps the load by what the storage cell
// still takes (any room, STK-ST), and Pickups are the nearby piles of
// the same load among the candidates the caller's search put in g.haul.cands; a pile in
// storage joins only a load bound for a higher priority.
func planGather(g *Game, id entity.EntityID, rec job.Record, first item.Stack) job.Record {
	rec.Count = haul.Capacity(g.sk.content.Items.StackLimit(first.Kind), haulRoom(g, first.Kind, rec.DestX, rec.DestY))
	dz, _ := g.storageAt(rec.DestX, rec.DestY)
	r, keep := g.restrictedRef(id), g.haul.cands[:0]
	for _, c := range g.haul.cands {
		st := g.stacks.Ref(c.ID)
		if first.Qty >= rec.Count || st == nil || !item.SameMeal(first, *st, item.RuleOf(senseOf(g).Rules)) || !dz.AllowsStack(*st) || r != 0 && !g.refContains(r, c.X, c.Y) {
			continue
		}
		if z, ok := g.storageAt(c.X, c.Y); !ok || !z.AllowsStack(*st) || z.Priority < dz.Priority {
			keep = append(keep, c)
		}
	}
	g.haul.picks = haul.Plan(g.haul.picks[:0], haul.Cand{ID: rec.Target, X: first.X, Y: first.Y, Qty: first.Qty}, keep, rec.Count, haul.Radius)
	rec.Pickups = haul.Pickups(g.haul.picks)
	return rec
}

// haulCands fills g.haul.cands with the free piles of kind k a forced haul
// by pawn id may gather (orders.go; haulToStockpile fills it as it looks).
func haulCands(g *Game, id entity.EntityID, k item.Kind) {
	var prio haulPrio
	g.haul.cands = g.haul.cands[:0]
	for _, iid := range g.itemIDs {
		st := g.stacks.Ref(iid)
		if st == nil || st.Kind != k || st.Qty <= 0 || st.Carrier != 0 || st.Forbidden || leftFound(st) || g.staysStored(iid, st, &prio) {
			continue
		}
		if free := g.reserve.FreeFor(id, iid, st.Qty); free > 0 && !g.postponedFor(id, job.Haul, iid, 0, 0) { // RES-1
			g.haul.cands = append(g.haul.cands, haul.Cand{ID: iid, X: st.X, Y: st.Y, Qty: free})
		}
	}
}

// haulRoom is how much of kind k storage cell (x, y) still takes (cellCap).
func haulRoom(g *Game, k item.Kind, x, y int) int {
	z, _ := g.storageAt(x, y)
	return g.idx.ground.Room(haulHost{g}, k, x, y, z.Slots(), cellCap(g, k, x, y))
}

// haulHost is game/haul's Host (HAUL-002).
type haulHost struct{ g *Game }

func haulGather(g *Game) haul.Gather                           { return haul.NewGather(haulHost{g}) }
func (h haulHost) Stack(id entity.EntityID) (item.Stack, bool) { return h.g.stacks.Get(id) }
func (h haulHost) SetStack(id entity.EntityID, st item.Stack)  { h.g.putStack(id, st) }
func (h haulHost) ItemIDs() []entity.EntityID                  { return h.g.itemIDs }
func (h haulHost) StackRef(id entity.EntityID) *item.Stack     { return h.g.stacks.Ref(id) }
func (h haulHost) Store() any                                  { return h.g.stacks }
func (h haulHost) MapSize() (int, int)                         { return h.g.grid.Width(), h.g.grid.Height() }
func (h haulHost) SelfCheck() bool                             { return checkIndex(h.g) }
func (h haulHost) DeleteItem(id entity.EntityID)               { h.g.deleteItem(id) }
func (h haulHost) Release(owner, target entity.EntityID)       { h.g.reserve.ReleaseEntity(owner, target) }
func (h haulHost) Visible(x, y int) bool                       { return h.g.grid.InBounds(x, y) && !h.g.fogged(x, y) }
func (h haulHost) Walkable(x, y int) bool                      { return h.g.grid.Walkable(x, y) && cellStandable(h.g, x, y) }
func (h haulHost) MealRule() item.MealRule                     { return item.RuleOf(senseOf(h.g).Rules) }
func (h haulHost) PathTo(id entity.EntityID, x, y int) ([]pathing.Point, bool) {
	return h.g.pathTo(id, x, y)
}

// assignConstruct builds the nearest ready frame or takes down the nearest
// marked building, trying the next nearest when one can't be started
// (postponed or out of reach: SIM-027), at most workTries.
func (g *Game) assignConstruct(id entity.EntityID) bool {
	var tried []entity.EntityID
	for range workTries {
		t, ok := g.constructTry(id, tried)
		if ok || t == 0 {
			return ok
		}
		tried = append(tried, t)
	}
	return false
}

// constructTry starts the nearest construct or deconstruct job whose
// target is not in tried; it returns the target tried (0: none left).
func (g *Game) constructTry(id entity.EntityID, tried []entity.EntityID) (entity.EntityID, bool) {
	pos, _ := g.positions.Get(id)
	var best entity.EntityID
	bestD := 1 << 30
	var bx, by int
	for _, fid := range g.frameIDs {
		fr := g.frames.Ref(fid) // read only: nothing below changes the store
		if fr == nil || !fr.Ready() || g.replacedStanding(*fr) != 0 || crateFrame(g, *fr) {
			continue // a door waits for the wall it replaces to come down
		}
		if _, taken := g.reserve.EntityOwner(fid); taken {
			continue
		}
		if slices.Contains(tried, fid) || g.postponedFor(id, job.Construct, fid, 0, 0) {
			continue
		}
		d := pathing.Dist(pos.X, pos.Y, fr.X, fr.Y)
		if fr.Rebuild {
			d -= rebuildFirst
		}
		if d < bestD || (d == bestD && fid < best) {
			best, bestD, bx, by = fid, d, fr.X, fr.Y
		}
	}
	for _, bid := range g.bldgIDs {
		b := g.bldgs.Ref(bid)
		if b == nil || !b.Deconstruct || b.Kind == construction.SleeperCasket && b.Occupant != 0 {
			continue
		}
		if _, taken := g.reserve.EntityOwner(bid); taken {
			continue
		}
		if slices.Contains(tried, bid) || g.postponedFor(id, job.Deconstruct, bid, 0, 0) {
			continue
		}
		d := pathing.Dist(pos.X, pos.Y, b.X, b.Y)
		if d < bestD || (d == bestD && bid < best) {
			best, bestD, bx, by = bid, d, b.X, b.Y
		}
	}
	if best == 0 {
		return 0, false
	}
	if b, ok := g.bldgs.Get(best); ok {
		tx, ty := g.workSpot(id, bx, by)
		return best, g.startJob(id, job.Record{
			Kind: job.Deconstruct, Target: best, TX: tx, TY: ty, WorkLeft: b.WorkLeft,
		})
	}
	fr, _ := g.frames.Get(best)
	return best, g.startJob(id, job.Record{
		Kind: job.Construct, Target: best, TX: bx, TY: by, WorkLeft: fr.WorkLeft,
	})
}

// NearestRipe, StartHarvest and HarvestWork make haulHost game/haul's SweepHost.
func (h haulHost) HarvestWork(id entity.EntityID) haul.Ripe {
	return haul.RipeFor(h.g.prioOf(id)[work.Grow] > 0, h.g.prioOf(id)[work.PlantCut] > 0)
}
func (h haulHost) NearestRipe(id entity.EntityID, takes haul.Ripe) (entity.EntityID, int, int, bool) {
	t := h.g.nearestPlant(id, job.Harvest, func(p plant.Plant) bool { // HRV-002: startJob would refuse the area's outside
		return haul.WantsHarvest(p) && takes.Takes(wildPlant(h.g, p)) && h.g.areaAllows(id, p.X, p.Y)
	})
	p, ok := h.g.plants.Get(t)
	return t, p.X, p.Y, ok && t != 0
}
func (h haulHost) StartHarvest(id, t entity.EntityID) bool {
	p, _ := h.g.plants.Get(t)
	return h.g.startJob(id, job.Record{Kind: job.Harvest, Target: t, TX: p.X, TY: p.Y, WorkLeft: plant.DefOf(p.Species).HarvestWork})
}

func (g *Game) phaseJobs() {
	now := uint64(g.clock.Now())
	// The sleep job has a single physical executor, even on the raid roster.
	for _, id := range g.raiderIDs {
		if v, ok := g.vital.Get(id); ok && v.Status != health.Dead && !g.care.BeingCaptured(id) {
			if j, ok := g.jobs.Get(id); ok && j.Kind == job.Sleep && j.State == job.Do {
				if g.prison.Is(id) && j.Target != 0 {
					if b, ok := g.bldgs.Get(j.Target); ok && b.ForPrisoners && construction.BedSlot(b, uint64(id)) >= 0 {
						g.sleptAt[id] = j.Target
					}
				}
				g.rest.Do(id, j, now)
			}
		}
	}
	for _, id := range g.pawnIDs {
		v, _ := g.vital.Get(id)
		if v.Status == health.Dead {
			continue
		}
		j, _ := g.jobs.Get(id)
		if j.Kind == job.Hunt || j.Kind == job.Attack {
			if v.Status == health.Alive && (j.State == job.Goto || j.State == job.Do) {
				g.combat.Strikes.Do(id, j, now)
			}
			continue
		}
		if j.State != job.Do {
			continue
		}
		if v.Status == health.Downed && j.Kind != job.Sleep {
			continue
		}
		g.dirtWork(id, j, now) // filth.go: field work soils the boots
		switch j.Kind {
		case job.EatFromPeerPack:
			doEatFromPeerPack(g, id, j)
		case job.Eat:
			g.doEat(id, j)
		case job.Sleep:
			g.rest.Do(id, j, now) // rest/sleep.go
		case job.Haul, job.FillHopper: // FOOD-4: a hopper fill is a haul
			g.doHaul(id, j)
		case job.Bury:
			g.doBury(id, j)
		case job.Roof, job.Unroof:
			g.doRoof(id, j)
		case job.Construct:
			g.doConstruct(id, j)
		case job.Harvest:
			g.doHarvest(id, j)
		case job.Deconstruct:
			g.doDeconstruct(id, j)
		case job.Uninstall, job.Install, job.OpenContainer:
			ordersOf(g).Do(id, j) // game/orders (AX-1)
		case job.Cut:
			g.doCut(id, j)
		case job.Mine:
			g.doMine(id, j)
		case job.Smooth:
			g.doSmooth(id, j) // smooth.go
		case job.Sow:
			g.doSow(id, j)
		case job.Bill, job.HaulIngredients, job.PackIngredients:
			g.craft.Shop.Do(id, j) // craft/shop.go, craft/haul.go (PRD-1), craft/packgather.go (CSE-029)
		case job.Equip:
			g.doEquip(id, j)
		case job.Rescue:
			g.care.Doctor.DoRescue(id, j)
		case job.Tend:
			g.care.Doctor.DoTend(id, j)
		case job.Refuel:
			g.doRefuel(id, j)
		case job.Warm:
			g.doWarm(id, j)
		case job.Repair:
			g.doRepair(id, j)
		case job.Research:
			g.doResearch(id, j)
		case job.OperateDrill, job.ScanGround:
			industryHost{g}.doOperate(id, j) // power_gen.go: game/industry (AX-4)
		case job.EnterCasket, job.CarryToCasket, job.LoadPods, job.ScanMinerals:
			travelOf(g).Do(id, j) // world_stash.go: game/travel (AX-9)
		case job.BoardShip:
			shipOf(g).Do(shipHost{g}, id, j) // story.go: game/ship (AX-8)
		case job.Tame, job.Milk, job.Shear, job.Slaughter:
			g.herdOf().Do(id, j) // game/herd (FOOD-3): taming, milking, shearing, slaughter
		case job.StockTank, job.NetTank:
			tanksOf(g).Do(id, j) // fuel.go: game/aqua (FISH-*)
		case job.ClearSnow:
			g.doClearSnow(id, j) // game/snow
		case job.Clean:
			cleaningOf(g).Do(id, j) // game/sense
		case job.CleanRoom, job.UnloadPack, job.TakeSpare, job.GiveItem:
			senseOf(g).Do(id, j) // game/sense (CSE)
		case job.FightFire:
			g.doFightFire(id, j) // firefight.go
		case job.Flick:
			g.doFlick(id, j) // power_flick.go (PLAY-021)
		case job.Read:
			booksOf(g).Do(id, j) // game/books (AX-7)
		case job.Wander, job.Chat, job.Relax, job.FireSide, job.Hide, job.SitDown:
			g.doIdle(id, j) // SitDown (BED-3): rest/seats.go ends it at the seat's comfort
		case job.Horseshoes, job.Recreate, job.WatchTelevision, job.Stargaze:
			recOf(g).Do(id, j) // game/recreate (AX-6): games, screens, the telescope
		// ENG-003: social and host-system jobs, each in its owner's file.
		case job.Surgery:
			g.doSurgery(id, j) // surgery.go
		case job.Ingest:
			doseOf(g).Do(id, j) // game/dose
		case job.Lovin:
			g.rest.Lovin.Do(id, j) // rest/lovin.go
		case job.Gather:
			g.doGather(id, j) // gathering.go
		case job.Brawl:
			g.mind.Brawl(id, j) // mind/fight.go
		case job.Capture:
			g.care.DoCapture(id, j) // care/capture.go
		case job.FeedPatient, job.Strip, job.VisitSick, job.CarryToPrisonBed:
			if !g.herdOf().Do(id, j) { // FOOD-3: a handler feeding a downed animal
				g.care.Do(id, j) // care (SIM-063…065): feed, strip, visit, carry to a prison bed
			}
		case job.Warden:
			g.prison.Do(id, j) // prison/warden.go
		case job.DeliverFood:
			g.care.Feed.Do(id, j) // care/feed.go (SIM-064)
		case job.SocialRelax:
			g.doSocialRelax(id, j) // social.go
		case job.Train:
			g.doTrain(id, j) // bonds.go
		case job.Arrest:
			g.care.DoArrest(id, j) // care/capture.go
		case job.Kidnap:
			doKidnap(g, id, j) // world_state.go
		case job.ExitMap:
			doExitMap(g, id, j) // world_state.go
		case job.TendAnimal:
			g.doTendAnimal(id, j) // bonds.go
		case job.Visit:
			g.doVisit(id, j) // world_state.go
		case job.Rope:
			g.doRope(id, j) // rope.go
		case job.EmergencyTend:
			g.care.Doctor.DoEmergencyTend(id, j) // care package (MED-03)
		case job.Trade:
			g.doTrade(id, j) // trade_session.go (PLAY-024)
		case job.DismissVisitorGroup:
			dismissVisitorJob(g, id, j)
		case job.UseComms:
			g.doUseComms(id, j) // comms.go (PLAY-024)
		case job.DispensePaste:
			g.haul.store.Paste.Do(haulHost{g}, haulHost{g}, haulHost{g}, id, j) // store/paste.go (STO-2)
		case job.ManMortar, job.RearmTurret:
			g.combat.Orders.Do(id, j) // combat/orders.go (DEF-3): crew a mortar, rearm a turret or mortar
		default:
			j.State = job.Complete
			g.jobs.Set(id, j)
		}
	}
}

func (g *Game) doEat(id entity.EntityID, j job.Record) {
	if j.Count == 0 {
		if g.carryToTable(id, j) {
			return // walking to a table with the food
		}
		j.Count = 2 // no table in reach: eat right here
	}
	if s, now := uint64(body.EatingSpeed(g.bodies[id])), uint64(g.clock.Now()); s > 0 {
		j.WorkLeft -= int((now+1)*s/1000 - now*s/1000)
	}
	if j.WorkLeft > 0 {
		g.jobs.Set(id, j)
		return
	}
	st, ok := g.stacks.Get(j.Target)
	if !ok || st.Qty <= 0 {
		j.State = job.Fail
		j.Fail = job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	// eat the portions that fill it best (several lettuces make a meal;
	// one meal does); the excess is wasted (wiki: Saturation)
	n, _ := g.need.Get(id)
	most := portionsFor(n.Hunger, st) // dining.go
	if j.Count == bingeEat {
		most = portionsFor(0, st) // binge: a whole stomach whatever its fullness, the food's most per sitting (FOOD-6)
	}
	eat := min(most, st.Qty, g.reserve.FreeFor(id, j.Target, st.Qty)) // RES-1: not others' portions
	st.Qty -= eat
	n.Hunger += eat * animal.StackNutrition(st) // eggs by species, carcasses (FOOD-1)
	if st.Qty <= 0 {
		g.deleteItem(j.Target)
		j.Carry = 0
	} else {
		g.putStack(j.Target, st) // leftovers: dropped where it ate
	}
	g.lastMeal[id] = st.Kind
	g.afterEat(id, st, false) // rooms.go: thoughts, and the meal's food poisoning roll
	n.Hunger = min(n.Hunger, needs.Full)
	g.need.Set(id, n)
	g.ateAt[id] = true
	g.logEvent(id, logEntry{Kind: logAte, Name: st.Kind.String()})
	j.State = job.Complete
	g.jobs.Set(id, j)
}

func (g *Game) doHaul(id entity.EntityID, j job.Record) {
	pos, _ := g.positions.Get(id)
	if j.Carry == 0 {
		st, ok := g.stacks.Get(j.Target)
		if !ok || st.Qty <= 0 || !j.Forced && j.Dest == 0 && len(j.Route) == 0 && leftFound(&st) {
			// gone, or a find whose haul mark was taken off on the way
			j.State = job.Fail
			j.Fail = job.TargetGone
			g.jobs.Set(id, j)
			return
		}
		take := min(st.Qty, item.CarryLimit, g.sk.content.Items.StackLimit(st.Kind)) // PRD-4: no more than a tile holds
		if len(j.Route) > 0 || j.Dest == 0 && j.Count > 0 {
			take = min(st.Qty, max(1, j.Count), g.reserve.FreeFor(id, j.Target, st.Qty)) // the planned load (haul_route.go, planGather), never another hauler's part (RES-1)
		} else if fr, ok := g.frames.Get(j.Dest); ok && j.Dest != 0 {
			if need := fr.Need - fr.Wood; need > 0 && take > need {
				take = need
			}
		}
		if j.Forced && g.postponed.orders[id].cmd.Order == command.OrderHaulMulti {
			take = min(take, haul.ExplicitFirstShare(j))
		}
		carry := j.Target
		if take < st.Qty { // split off one load, leave the rest
			g.reserve.ReleaseEntity(id, j.Target) // RES-1: picked up, the rest is free for other haulers
			st.Qty -= take
			g.putStack(j.Target, st)
			carry = g.entities.Next()
			g.itemIDs = append(g.itemIDs, carry)
			st = haul.SplitLoad(st, take)
		}
		st.Carrier = id
		claim(&st) // haul_claim.go: picked up, the colony's
		g.putStack(carry, st)
		j.Carry = carry
		if len(j.Route) > 0 {
			g.trimDelivery(id, take)
			if !g.routeWalk(id, &j, st.Kind) {
				g.routeArrive(id, j)
			}
			return
		}
		if haulGather(g).Next(id, &j) { // HAUL-002: on to the next pile
			g.jobs.Set(id, j)
			return
		}
	} else if len(j.Route) > 0 {
		g.routeArrive(id, j)
		return
	} else if j.PickupI >= len(j.Pickups) {
		g.finishHaulDrop(id, j)
		return
	} else if haulGather(g).Arrive(id, &j) { // at a pile on the way
		g.jobs.Set(id, j)
		return
	}
	path, ok := g.pathTo(id, j.DestX, j.DestY)
	if !ok {
		st, _ := g.stacks.Get(j.Carry)
		st.Carrier, st.X, st.Y = 0, pos.X, pos.Y
		g.mergeOrSet(j.Carry, st)
		j.Carry, j.State, j.Fail = 0, job.Fail, job.Unreachable
		g.jobs.Set(id, j)
		return
	}
	j.Path, j.PathI = path, 0
	if len(path) == 0 {
		g.jobs.Set(id, j)
		g.finishHaulDrop(id, j)
		return
	}
	j.State = job.Goto
	g.jobs.Set(id, j)
}

func (g *Game) finishHaulDrop(id entity.EntityID, j job.Record) {
	st, ok := g.stacks.Get(j.Carry)
	if !ok {
		j.State = job.Fail
		j.Fail = job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	st.Carrier = 0
	st.X, st.Y = j.DestX, j.DestY
	claim(&st) // haul_claim.go: stored, the colony's
	fid := j.Dest
	fr, isFrame := g.frames.Get(fid)
	if fid != 0 && isFrame && st.Kind == fr.Stuff {
		need := fr.Need - fr.Wood
		give := st.Qty
		if give > need {
			give = need
		}
		fr.Wood += give
		st.Qty -= give
		g.frames.Set(fid, fr)
		if st.Qty <= 0 {
			g.deleteItem(j.Carry)
		} else {
			pos, _ := g.positions.Get(id)
			st.X, st.Y = pos.X, pos.Y
			g.putStack(j.Carry, st)
		}
	} else {
		g.mergeOrSet(j.Carry, st)
		g.noteStored(st.X, st.Y) // haul_priority.go: a stay below the best zone starts
	}
	j.Carry = 0
	j.State = job.Complete
	g.jobs.Set(id, j)
}

func (g *Game) doConstruct(id entity.EntityID, j job.Record) {
	fr, ok := g.frames.Get(j.Target)
	if !ok {
		j.State = job.Fail
		j.Fail = job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	if !fr.Ready() || g.replacedStanding(fr) != 0 {
		j.State, j.Fail = job.Fail, job.Blocked
		g.jobs.Set(id, j)
		return
	}
	u := g.workProgress(id, skConstruction, true) // skills.go
	if u == 0 {
		g.jobs.Set(id, j)
		return
	}
	fr.WorkLeft -= u
	j.WorkLeft = fr.WorkLeft
	if fr.WorkLeft > 0 {
		g.frames.Set(j.Target, fr)
		g.jobs.Set(id, j)
		return
	}
	g.completeFrame(j.Target, fr)
	if b, ok := g.bldgs.Get(j.Target); ok { // a new building (not a move or a swap): PRD-2 quality
		b.Quality = g.craft.Quality.Built(id, b.Kind, b.X, b.Y)
		g.bldgs.Set(j.Target, b)
	}
	j.State = job.Complete
	g.jobs.Set(id, j)
}

func (g *Game) completeFrame(id entity.EntityID, fr construction.Frame) {
	if g.replacedStanding(fr) != 0 {
		return // never built while the piece it replaces stands
	}
	if fr.Reinstall != 0 {
		g.completeMove(id, fr) // move.go: the same building moves here
		cells, _, _ := construction.Footprint(fr.Kind, fr.Facing, fr.X, fr.Y)
		g.zoneBuilt(fr.Kind, cells) // zones.go (PLAY-023)
		return
	}
	if b, ok := g.bldgs.Get(fr.Swaps); ok && fr.Swaps != 0 && construction.Replaces(b.Kind, fr.Kind) && b.X == fr.X && b.Y == fr.Y {
		g.completeSwap(id, fr, b) // placement.go: the same building, new material
		return
	}
	g.frames.Delete(id)
	kept := g.frameIDs[:0]
	for _, fid := range g.frameIDs {
		if fid != id {
			kept = append(kept, fid)
		}
	}
	g.frameIDs = kept
	g.bldgIDs = append(g.bldgIDs, id)
	g.bldgs.Set(id, construction.Building{Kind: fr.Kind, Stuff: fr.Stuff, Facing: fr.Facing, X: fr.X, Y: fr.Y, Tint: fr.Tint,
		Medical: fr.Kind == construction.HospitalBed}) // PLAY-020: hospital beds start medical
	g.noteBuilding(id) // indexes.go
	g.markRoomsDirty()
	g.structVer++                                       // SIM-029: link/autotile caches
	g.reorientFootprint(fr.Kind, fr.Facing, fr.X, fr.Y) // doors and gates beside it line up
	g.autoHome(fr.Kind, fr.Facing, fr.X, fr.Y)          // home.go
	g.craft.Bills.Defaults(id, fr.Kind)                 // craft/bills.go
	// bushes and crops under the footprint are cleared below
	cells, _, _ := construction.Footprint(fr.Kind, fr.Facing, fr.X, fr.Y)
	g.clearPlanFootprint(fr.Kind, cells) // plan.go
	defer g.zoneBuilt(fr.Kind, cells)    // zones.go: zone cells it spoils go (PLAY-023)
	for _, c := range cells {
		if pid := g.plantAt(c[0], c[1]); pid != 0 {
			g.removePlant(pid)
		}
		g.clearGrass(c[0], c[1]) // grass.go
	}
	if construction.DefOf(fr.Kind).Foundation {
		for _, c := range cells {
			g.grid.SetWalkable(c[0], c[1], g.cellWalkable(c[0], c[1])) // bridge.go: the deck is footing
		}
	}
	if construction.DefOf(fr.Kind).BlocksMove {
		for _, c := range cells {
			g.grid.SetWalkable(c[0], c[1], false)
		}
		for _, c := range cells {
			g.ejectPawns(c[0], c[1])
		}
	}
}

func (g *Game) doDeconstruct(id entity.EntityID, j job.Record) {
	b, ok := g.bldgs.Get(j.Target)
	if !ok || !b.Deconstruct {
		j.State = job.Fail
		j.Fail = job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	if g.bridgeInUse(b) { // bridge_remove.go: something went up on the deck since the mark
		b.Deconstruct = false
		g.bldgs.Set(j.Target, b)
		g.refuseBridge(b)
		j.State, j.Fail = job.Fail, job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	u := g.workProgress(id, skConstruction, true) // skills.go
	if u == 0 {
		g.jobs.Set(id, j)
		return
	}
	b.WorkLeft -= u
	j.WorkLeft = b.WorkLeft
	if b.WorkLeft > 0 {
		g.bldgs.Set(j.Target, b)
		g.jobs.Set(id, j)
		return
	}
	g.reserve.ReleaseOwner(id)
	if !g.openedCasket(j.Target, b) { // casket.go: a sealed casket is opened, not taken down
		g.removeBuilding(j.Target)
	}
	j.State = job.Complete
	g.jobs.Set(id, j)
}

func (g *Game) doHarvest(id entity.EntityID, j job.Record) {
	p, ok := g.plants.Get(j.Target)
	if !ok {
		j.State = job.Fail
		j.Fail = job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	u := g.workProgress(id, skPlants, true) // skills.go
	if u == 0 {
		g.jobs.Set(id, j)
		return
	}
	j.WorkLeft -= u
	if j.WorkLeft > 0 {
		g.jobs.Set(id, j)
		return
	}
	d, y := plant.DefOf(p.Species), g.plantYield(id)
	if w := plant.WasteChancePermil(y); w > 0 && g.rng.IntN(1000) < w { // HRV-006, HRV-010: all of it wasted, the by-product too
		pos, _ := g.positions.Get(id)
		g.message(pos.X, pos.Y, "%s fumbled the harvest.", g.name(id))
	} else {
		// a frost- or heat-damaged plant yields less (PLAY-016, HRV-004), from 65 % growth (FOOD-2)
		g.dropStack(d.Yields, p.HarvestYield(plant.YieldAmount(g.diffYield(DiffCrop, d.Yield), y)), p.X, p.Y)
		if n := p.HarvestYield(d.ExtraQty); n > 0 { // FOOD-2: half at 65 % growth, none blighted
			g.dropStack(d.Extra, n, p.X, p.Y) // a by-product: straw with wheat
		}
	}
	if d.Regrows {
		p.Growth = d.GrowTicks * d.RegrowTo / 100
		p.Designated = false
		g.setPlant(j.Target, p)
	} else {
		g.removePlant(j.Target)
	}
	g.haul.sweep.Arm(id) // game/haul (HAUL-003): the field before the piles, fumbled or not
	j.State = job.Complete
	g.jobs.Set(id, j)
}

// phaseMovement steps every due creature (colonists, raiders, animals)
// in ascending ID, applying each move at once so the occupancy index
// sees earlier moves of the same tick (SIM-014).
func (g *Game) phaseMovement() {
	now := uint64(g.clock.Now())
	movers := g.movers()
	g.pruneMotion(movers)
	g.buildOccupancy()
	preplanPawnPaths(g, movers, now)
	g.regs.paths.Open() // animal repaths queue, then run after the loop (paths.go runRepaths)
	var raiders []entity.EntityID
	for _, mv := range movers {
		m := g.motionOf(mv.id)
		if now < m.NextMoveAt {
			continue // mid-step
		}
		if mv.animal {
			g.moveAnimal(mv.id, m, now)
		} else if g.alive(mv.id) {
			if g.movePawn(mv.id, m, now) && g.isRaider(mv.id) {
				raiders = append(raiders, mv.id)
			}
		} else {
			crawlDowned(g, mv.id, m, now)
		}
	}
	runRepaths(g)
	g.care.FollowCarriers()
	g.combat.Traps.Underfoot(raiders)
}

// movePawn takes a colonist's or raider's next path step if it is due
// (m, its record, says it is due) and the way is clear; it reports
// whether the pawn changed cell.
func (g *Game) movePawn(id entity.EntityID, m motionRec, now uint64) bool {
	j, _ := g.jobs.Get(id)
	if j.State != job.Goto || j.PathI >= len(j.Path) {
		if m.BlockedTicks != 0 || m.BlockedBy != 0 {
			m.BlockedTicks, m.BlockedBy = 0, 0
			g.motion.Set(id, m)
		}
		return false
	}
	next := j.Path[j.PathI]
	tx, ty := walkTarget(j)
	if !g.grid.Walkable(next.X, next.Y) || g.isRaider(id) && g.doorAt(next.X, next.Y) || j.PathI == len(j.Path)-1 && !cellStandable(g, next.X, next.Y) {
		path, ok, ready := preplannedPawnPath(g, id, j, tx, ty)
		if !ready {
			path, ok = g.pathTo(id, tx, ty)
		}
		if !ok {
			j.State = job.Fail
			j.Fail = job.Unreachable
			g.jobs.Set(id, j)
			return false
		}
		j.Path, j.PathI = path, 0
		g.jobs.Set(id, j)
		if len(path) == 0 {
			g.arrive(id, j)
		}
		return false
	}
	if g.combat.Doors.Wait(next.X, next.Y, now) > 0 {
		return false // combat/door.go (DEF-3): the door ahead is still opening
	}
	from, _ := g.positions.Get(id)
	to := Position{X: next.X, Y: next.Y}
	v, alt := g.decide(id, from, to)
	switch v {
	case stepGo:
		j.PathI++
		if j.PathI >= len(j.Path) {
			if j.Kind == job.Move {
				j.State = job.Complete
			} else {
				j.State = job.Do
			}
		}
		g.jobs.Set(id, j)
		g.stepPawn(id, &m, j.Carry, from, to, now)
		return true
	case stepSidestep:
		g.stepPawn(id, &m, j.Carry, from, alt, now)
		path, ok := g.pathTo(id, tx, ty)
		if !ok {
			j.State, j.Fail = job.Fail, job.Unreachable
			g.jobs.Set(id, j)
			return true
		}
		j.Path, j.PathI = path, 0
		g.jobs.Set(id, j)
		if len(path) == 0 {
			g.arrive(id, j)
		}
		return true
	case stepArriveNear:
		moved := alt != from
		if moved {
			g.stepPawn(id, &m, j.Carry, from, alt, now)
		}
		g.arrive(id, j)
		return moved
	}
	// stepWait or stepRepath: stay put and try again next tick
	m.BlockedTicks++
	m.BlockedBy, _ = g.occupantAt(to.X, to.Y)
	if v == stepRepath {
		if path, ok := g.pathAround(id, tx, ty); ok {
			j.Path, j.PathI = path, 0
			g.jobs.Set(id, j)
			if len(path) == 0 {
				g.arrive(id, j)
			}
		}
	}
	if m.BlockedTicks > g.blockedLimit(id, m.BlockedBy, v) {
		if j, _ := g.jobs.Get(id); j.State == job.Goto {
			j.State, j.Fail = job.Fail, job.Blocked
			g.jobs.Set(id, j)
		}
		m.BlockedTicks, m.BlockedBy = 0, 0
	}
	g.motion.Set(id, m)
	return false
}

// stepPawn moves a pawn (and what it carries) from -> to at tick now.
func (g *Game) stepPawn(id entity.EntityID, m *motionRec, carry entity.EntityID, from, to Position, now uint64) {
	g.positions.Set(id, to)
	g.stainStep(id, from) // stains.go: a bleeding pawn drips
	g.dirtStep(id, to)    // filth.go: boots pick dirt up or leave it
	// skills.go: step time ÷ MoveSpeed
	m.stepped(now, g.paceStep(id, g.weatherSlow(to.X, to.Y, pawnStepCost(from, to))))
	g.motion.Set(id, *m)
	if carry != 0 {
		if st, ok := g.stacks.Get(carry); ok {
			st.X, st.Y = to.X, to.Y
			g.putStack(carry, st)
		}
	}
}

func (g *Game) arrive(id entity.EntityID, j job.Record) {
	if j.Kind == job.Move {
		j.State = job.Complete
	} else {
		j.State = job.Do
	}
	g.jobs.Set(id, j)
}

// itemAt is the first stack lying loose on (x, y), in item-list order
// (the ground index, game/haul).
func (g *Game) itemAt(x, y int) entity.EntityID { return g.idx.ground.First(haulHost{g}, x, y) }

// putStack stores stack id, telling the ground index when it spawns, is
// set down, picked up or moved (every write to the item store).
func (g *Game) putStack(id entity.EntityID, st item.Stack) {
	o := g.stacks.Ref(id)
	if o == nil || (o.Carrier == 0) != (st.Carrier == 0) || o.Kind != st.Kind || st.Carrier == 0 && (o.X != st.X || o.Y != st.Y) {
		g.idx.ground.Moved()
	}
	activityOf(g).StackMoved(actStack(o), actStack(&st), uint64(g.clock.Now())) // 40.1: before Set overwrites o
	g.stacks.Set(id, st)
}

func (g *Game) deleteItem(id entity.EntityID) {
	g.stackGone(id)             // forbid.go (AL-3): whoever walks to it stops now
	g.reserve.ReleaseTarget(id) // RES-1: its claimants' jobs find it gone
	g.idx.ground.Moved()
	activityOf(g).StackMoved(actStack(g.stacks.Ref(id)), activity.StackAt{}, uint64(g.clock.Now())) // 40.1
	g.stacks.Delete(id)
	g.itemIDs = slices.DeleteFunc(g.itemIDs, func(iid entity.EntityID) bool { return iid == id })
}

// mergeOrSet puts stack id down at st's tile, merging into a same-kind
// stack there up to cellCap; any overflow spills to a nearby tile.
func (g *Game) mergeOrSet(id entity.EntityID, st item.Stack) { g.mergeOrSetFrom(id, st, nil) }

// spillStep is one tile a spilling stack was tried on, with its quantity.
type spillStep struct{ x, y, qty int }

// mergeOrSetFrom is mergeOrSet along a spill chain. Arriving again on a
// tile with the same quantity means nothing merged since the last visit,
// so the chain would repeat forever (spillTile accepts a same-kind stack
// that CanMerge refuses, e.g. two corpses of different species side by
// side): the stack is set down where it is, as when no spill tile is
// found. Chains that end on their own never revisit a tile that way, so
// they are unchanged.
func (g *Game) mergeOrSetFrom(id entity.EntityID, st item.Stack, seen []spillStep) {
	// A spill may reach a smaller cap than its original cell (e.g. a hopper).
	// Place the existing entity's part first, then the remainder.
	if cap := cellCap(g, st.Kind, st.X, st.Y); st.Qty > cap {
		rest := st
		rest.Qty, st.Qty = st.Qty-cap, cap
		g.mergeOrSetFrom(id, st, seen)
		g.dropStackOf(rest, rest.X, rest.Y)
		return
	}

	here := spillStep{st.X, st.Y, st.Qty}
	if slices.Contains(seen, here) {
		g.putStack(id, st)
		return
	}
	seen = append(seen, here)
	if (st.Unclaimed || st.HaulMarked) && st.Carrier == 0 && g.inMatchingStockpileAt(st.Kind, st.X, st.Y) {
		claim(&st) // haul_claim.go: set down in a stockpile that takes it, stored
	}
	if g.isWaterAt(st.X, st.Y) && st.Carrier == 0 && !g.inMatchingStockpileAt(st.Kind, st.X, st.Y) {
		// a load set down in water floats to the nearest dry ground; a
		// stockpile on shallow water keeps what it takes (PLAY-023)
		if x, y, ok := g.spillTile(st.Kind, st.X, st.Y); ok {
			st.X, st.Y = x, y
			g.mergeOrSetFrom(id, st, seen)
			return
		}
	}
	for _, oid := range g.idx.ground.Loose(haulHost{g}, st.X, st.Y) { // CanMerge: a loose stack on the tile
		if oid == id {
			continue
		}
		op := g.stacks.Ref(oid)
		if !item.CanMergeMeal(st, *op, item.RuleOf(senseOf(g).Rules)) {
			continue
		}
		other := *op // copied before the store changes below
		room := cellCap(g, other.Kind, st.X, st.Y) - other.Qty
		if room <= 0 {
			break
		}
		if st.Qty <= room {
			other = item.MergeFood(other, st, st.Qty) // rot, poison (food_poison.go), FOOD-4 ingredients
			other.Qty += st.Qty
			g.putStack(oid, other)
			g.deleteItem(id)
			return
		}
		other = item.MergeFood(other, st, room)
		other.Qty += room
		g.putStack(oid, other)
		st.Qty -= room
		break
	}
	if g.cellFull(id, st.X, st.Y) { // zones.go: a shelf tile holds several (PRD-4)
		if x, y, ok := g.spillTile(st.Kind, st.X, st.Y); ok {
			st.X, st.Y = x, y
			g.mergeOrSetFrom(id, st, seen)
			return
		}
	}
	g.putStack(id, st)
}

// spillTile is the nearest walkable tile around (x, y) with no stack or
// a same-kind stack that still has room.
func (g *Game) spillTile(k item.Kind, x, y int) (int, int, bool) {
	return haul.NearbySpill(x, y, 4, func(nx, ny int) bool {
		if !g.dryWalkable(nx, ny) {
			return false
		}
		oid := g.itemAt(nx, ny)
		if oid == 0 {
			return true
		}
		o, _ := g.stacks.Get(oid)
		return o.Kind == k && o.Qty < cellCap(g, k, nx, ny)
	})
}

// Ate reports whether the pawn completed an Eat job (fixture helper).
func (g *Game) Ate(id entity.EntityID) bool { return g.ateAt[id] }

// SleptInBed reports a completed or in-progress sleep on a claimed bed.
func (g *Game) SleptInBed(id entity.EntityID) bool { return g.sleptAt[id] != 0 }

// VitalOf returns life status for fixtures.
func (g *Game) VitalOf(id entity.EntityID) health.Record {
	v, _ := g.vital.Get(id)
	return v
}
