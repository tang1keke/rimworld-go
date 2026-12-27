// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/application/game/combat"
	"rimworld-go/internal/application/game/evlog"
	"rimworld-go/internal/application/game/hit"
	"rimworld-go/internal/application/game/quest"
	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/attack"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/sim/entity"
)

// Combat's game side: weapons, wounds and death, hunting work, and the
// attack traces' read model. Attack resolution, defending, traps,
// breaching and turrets are the combat package (combat_host.go).

// Order-menu reasons for combat.
const (
	ReasonNoHunt   = "hunting disabled"
	ReasonNoRanged = "needs a ranged weapon"
)

// TraceView is one recent attack for presentation (combat/trace.go).
type TraceView = combat.TraceView

func weaponOf(g *Game, id entity.EntityID) weapon.Kind {
	if k, ok := g.equip[id]; ok {
		return weapon.ForItem(k)
	}
	return weapon.Fists
}

func weaponDefOf(g *Game, id entity.EntityID) weapon.Def { return weapon.DefOf(weaponOf(g, id)) }

func hasRanged(g *Game, id entity.EntityID) bool { return weaponDefOf(g, id).Ranged }

// isPawn reports whether id is a colonist.
func (g *Game) isPawn(id entity.EntityID) bool {
	_, ok := g.names.Get(id)
	return ok
}

// standingPawn is a colonist who is alive and not downed.
func (g *Game) standingPawn(id entity.EntityID) bool {
	v, ok := g.vital.Get(id)
	return ok && v.Status == health.Alive && g.isPawn(id)
}

// hurt applies damage to an animal or a colonist (a bruise; hits come
// through hurtHit, body.go).
func (g *Game) hurt(target entity.EntityID, dmg int, by entity.EntityID) {
	g.hurtAs(target, dmg, by, body.Bruise, health.CauseInjury)
}

// hurtAs is hurt with a wound kind for humanlikes (fire.go: burns) and the
// cause of death should it kill.
func (g *Game) hurtAs(target entity.EntityID, dmg int, by entity.EntityID, kind body.WoundKind, cause health.Cause) {
	g.harm(target, hit.Blow{Dmg: dmg, Kind: kind}, by, cause)
}

// harm deals blow bl (body.go, game/hit) to target.
func (g *Game) harm(target entity.EntityID, bl hit.Blow, by entity.EntityID, cause health.Cause) {
	defer s1Harm(g, target, bl.Dmg, by, cause)() // s1
	now, dmg, kind := uint64(g.clock.Now()), bl.Dmg, bl.Kind
	if a, ok := g.animals.Get(target); ok {
		a.Injury += dmg
		g.woundAnimal(target, &a, dmg, kind, bl.Split, by, now) // animal_health.go (MED-09): a wound on its body
		a.Attacker = by
		was := rageOf(g).ChaseTarget(a)
		raid.Wake(&a, now) // raid/mech.go: a hurt sleeper wakes
		rageOf(g).Provoked(target, &a, by)
		g.animalHurt(target, &a, by, now) // animal_needs.go: wakes it, then it fights back or runs
		g.animals.Set(target, a)
		if animal.DefOf(a.Species).Hive {
			g.raid.Hives.Struck(target, now) // raid/nest.go: its whole brood hunts
		}
		if t := rageOf(g).ChaseTarget(a); t != 0 && t != was && !a.Dead() {
			rageOf(g).NoteChase(target, t) // rage/chase.go: it turned on a colonist
		}
		if a.Dead() {
			g.killAnimal(target, by)
		}
		return
	}
	v, ok := g.vital.Get(target)
	if !ok || v.Status == health.Dead {
		return
	}
	b := g.ensureBody(target, &v) // body.go: a humanlike takes a wound on a part
	if b != nil && dmg > 0 {
		g.woundBody(b, bl, now)
		g.bodyChanged(target, b, &v) // Injury = the body's damage
	} else {
		v.Injury += dmg
		g.vital.Set(target, v)
	}
	g.woundOpened(target)
	if by != 0 {
		g.onHarmed(target, by) // social.go: the victim's opinion of the attacker
	}
	switch {
	case v.Injury >= health.MaxHP || b != nil && b.VitalLost():
		g.dieBy(target, cause, by)
	case v.Status == health.Alive && g.downsNow(target, v, b): // bleed.go: consciousness, moving or pain shock
		if by != 0 && by != target && cause == health.CauseInjury && g.hasSetup() && g.isRaider(target) && !g.prison.Is(target) && health.EnemyDiesOnDowned(g.stream(streamBody).IntN) {
			g.dieBy(target, cause, by)
		} else {
			g.down(target, health.CauseInjury)
		}
	}
	g.mind.Downed(target) // mind: a downed brawler ends the fight
}

// die kills pawn id with no known killer.
func (g *Game) die(id entity.EntityID, cause health.Cause) { g.dieBy(id, cause, 0) }

// dieBy kills pawn id; killer is who dealt the last blow (0: none).
func (g *Game) dieBy(id entity.EntityID, cause health.Cause, killer entity.EntityID) {
	if s1Fatal(g, id, cause, killer) { // s1
		return // s1
	} // s1
	adaptationLoss(g, id, cause, true)
	g.stainDeath(id) // stains.go
	g.interrupt(id, job.Cancelled)
	g.reserve.ReleaseTarget(id)                                     // RES-1: claims on the dead pawn end
	g.care.Doctor.PatientDied(id)                                   // care/rescue.go (SIM-063): a carrier drops a patient that died
	questSignal(g, quest.Signal{Kind: quest.SigPawnDied, Pawn: id}) // quest_host.go (QST-1)
	g.releaseBed(id)
	delete(g.draft, id)
	g.logEvent(id, logEntry{Kind: evlog.Died})
	v, _ := g.vital.Get(id)
	v.Status, v.Cause = health.Dead, cause
	g.vital.Set(id, v)
	g.mind.Downed(id) // mind: the dead keep no break
	g.spawnCorpse(id)
	if b := g.bodies[id]; b != nil && body.HasImplant(b, body.Torso, item.AcidFailsafe) {
		rng := g.stream(streamBody)
		body.CorrodeOnDeath(b, 3+rng.IntN(4), rng.IntN, uint64(g.clock.Now()))
	}
	dissolveEquippedGear(g, id)
	g.dropRaiderGear(id)           // the weapon falls beside the body
	senseOf(g).Gear.Spill(id)      // game/sense (CSE-036): the pack too; on the road, into the caravan's goods
	g.combat.Gear.Died(id, killer) // combat/gear.go (CBT-3): a death of wounds is the last attacker's kill
	g.socialOnDeath(id, killer)    // social_grief.go: relations, grief, killer opinion
	g.bondsOnDeath(id)             // bonds.go: bonded animals lose their master
	g.mourn(id)
	scriptDied(g, id) // scripts.go (PLG-060): on_colonist_died
	// PRD-2 (craft/garment.go): what the dead wore is tainted and falls
	// beside the body (corpses are not stripped).
	if o, ok := g.apparel[id]; ok {
		g.apparel[id] = o.Taint(id)
		careGear{g}.StripGear(id)
	}
	s1PawnDied(g, id, cause, killer) // s1
}

// dissolveEquippedGear destroys the weapon currently held and worn apparel.
// wiki: Death acidifier. Spare weapons and packed inventory drop normally.
func dissolveEquippedGear(g *Game, id entity.EntityID) {
	b := g.bodies[id]
	if b == nil || !body.HasImplant(b, body.Torso, item.AcidFailsafe) {
		return
	}
	if k, ok := g.equip[id]; ok {
		g.combat.Gear.Release(id, k, 1)
		g.combat.Drafts.Drop(id, k)
		delete(g.equip, id)
	}
	delete(g.apparel, id)
}

// heal: humanlikes heal by the wound, an hour at a time, in the medical
// phase (stepCare, infection.go; MED-02), which also stands them up. On
// its cadence this only catches a hurt pawn the patients index does not
// know: one with no body yet (an older save) or an Injury set from
// outside; ensureBody turns that injury into wounds and it joins the
// patients.
func (g *Game) heal(id entity.EntityID, v *health.Record, now uint64) {
	if v.Injury <= 0 || (now+uint64(id))%health.HealTicks != 0 {
		return
	}
	if b := g.bodies[id]; b != nil && (g.indexedPatient(id) || v.Injury == b.Damage()) {
		return
	}
	if b := g.ensureBody(id, v); b != nil {
		g.bodyChanged(id, b, v) // patients.go: joins the index while it needs care
	}
}

// hostile: an animal attacking the colony (EAI-0, the shared rule): a
// wild one, or a tame one gone manhunter, in Attack mode on a colonist, a
// guest or visitor, or a tame animal.
func (g *Game) hostile(a animal.State) bool {
	if a.Mode != animal.Attack || a.Target == 0 || a.Tame && a.Manhunter <= uint64(g.clock.Now()) {
		return false
	}
	t := a.Target
	return g.isPawn(t) && !g.isRaider(t) || g.visitor(t) || g.animals.Has(t) && g.animals.Ref(t).Tame
}

// doEquip takes one weapon (CBT-3: its make kept, combat.Gear) or garment
// from the stack and drops the old one; a garment ordered ("Wear X") makes its slot theirs.
func (g *Game) doEquip(id entity.EntityID, j job.Record) {
	st, ok := g.stacks.Get(j.Target)
	if !ok || st.Qty <= 0 || st.Carrier != 0 || !st.Kind.IsWeapon() && !st.Kind.IsApparel() {
		j.State, j.Fail = job.Fail, job.TargetGone
		g.jobs.Set(id, j)
		return
	}
	if st.Kind.IsApparel() {
		g.wear(id, j.Target, st, j.Forced) // apparel.go
		j.State = job.Complete
		g.jobs.Set(id, j)
		return
	}
	pos, _ := g.positions.Get(id)
	if old, ok := g.equip[id]; ok { // combat/draft.go (DEF-4): a grenade belt
		g.dropStackOf(g.combat.Gear.Release(id, old, g.combat.Drafts.Drop(id, old)), pos.X, pos.Y)
	}
	g.equip[id] = st.Kind
	g.combat.Gear.Hold(id, st)
	if n := g.combat.Drafts.Carry(id, st.Kind, st.Qty); st.Qty <= n { // grenades: the whole stack
		g.deleteItem(j.Target)
	} else {
		st.Qty -= n
		g.putStack(j.Target, st)
	}
	j.State = job.Complete
	g.jobs.Set(id, j)
}

// HitChance is shooter's hit chance on target from where both stand, with
// its factors (DEF-1: the hit-chance tooltip); ok false without positions.
func (g *Game) HitChance(shooter, target entity.EntityID) (attack.Report, bool) {
	return g.combat.Strikes.Report(shooter, target)
}

// Equipped returns the wielded weapon item kind name, "" when unarmed.
func (g *Game) Equipped(id entity.EntityID) string {
	if k, ok := g.equip[id]; ok {
		return k.String()
	}
	return ""
}

// traceViews is the recent attacks for presentation (combat/trace.go).
func (g *Game) traceViews() []TraceView { return combat.TraceViews(g.traces, uint64(g.clock.Now())) }
