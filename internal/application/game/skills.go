// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"maps"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/application/game/saveutil"
	"slices"

	"rimworld-go/internal/application/game/craft"
	"rimworld-go/internal/application/game/diet"
	"rimworld-go/internal/application/game/gearfacts"
	"rimworld-go/internal/application/game/mind"
	"rimworld-go/internal/application/game/recreate"
	"rimworld-go/internal/application/game/roster"
	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/attack"
	"rimworld-go/internal/domain/pawn/backstory"
	"rimworld-go/internal/domain/pawn/body"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/look"
	"rimworld-go/internal/domain/pawn/mood"
	"rimworld-go/internal/domain/pawn/needs"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/pawn/recreation"
	"rimworld-go/internal/domain/pawn/skill"
	"rimworld-go/internal/domain/pawn/stat"
	"rimworld-go/internal/domain/pawn/stat/statmod"
	"rimworld-go/internal/domain/pawn/trait"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	miningrules "rimworld-go/internal/domain/world/mining"
)

// Skills, stats and traits in play (NG-1 §5.4). Every colonist (and any
// raider SETUP gives a bio) has a generated identity (pawngen.Pawn), a
// live skill set, and a derived stat sheet. A neutral pawn — what
// SpawnNamedPawn and old saves make: all skills 7, no traits, no
// incapabilities — progresses work exactly one unit per tick, hits as
// often, eats, sleeps and walks as before, so legacy timings are
// unchanged. Owned by PAWN-G.

// Learning and work constants (NG-1 §5.4).
const (
	// chatXP is the Social experience of one finished chat.
	chatXP = 40
	// workingTicks: a pawn counts as doing skilled work (passion joy)
	// this long after its last unit of progress.
	workingTicks = 2
)

// skillState is the per-pawn identity, skill and stat data.
type skillState struct {
	bios      map[entity.EntityID]pawngen.Pawn // generated identity (saved)
	skills    map[entity.EntityID]*skill.Set   // live skills (saved)
	stats     map[entity.EntityID]*pawnFx      // derived, rebuilt on change
	workCarry map[entity.EntityID]int32        // fractional work, permille (saved)
	learned   map[entity.EntityID]*learnLog    // saturation and weekly learning
	working   map[entity.EntityID]workingRec   // last skilled work (transient)
	carry     map[entity.EntityID]*needCarry   // fractional need drains
	diet      diet.Book                        // food policies and who holds which (game/diet, FOOD-4), saved
	stun      map[entity.EntityID]uint64       // the tick a stun ends (the card; transient, never hashed)
	petNames  map[entity.EntityID]string       // a renamed animal's rolled name (saved, nil until a rename)
	bar       roster.BarOrder                  // the colonist bar's order (saved, CTL-011): only views read it
	groups    pawngroup.Book                   // pawn groups and work presets (saved, #22)
	content   Content                          // the run's books (Config.Content, PLG-024; never saved)
}

// backstoriesOf is the run's backstory book (core's when no plugin adds any).
func backstoriesOf(g *Game) backstory.Book { return g.sk.content.Backstories }

// traitsOf is the run's trait book (core's when no plugin adds any).
func traitsOf(g *Game) trait.Book { return g.sk.content.Traits }

// thoughtsOf is the run's thought book (core's when no plugin patches any).
func thoughtsOf(g *Game) mood.Book { return g.sk.content.Thoughts }

// barColonists is who stands on the colonist bar: every open map's colonists,
// maps in id order (Colonists' order, the bar's default).
func barColonists(g *Game) []entity.EntityID {
	var on []entity.EntityID
	for _, m := range g.maps {
		on = append(on, m.pawnIDs...)
	}
	return on
}

// stunSweep is how many stun records may gather before the spent ones go.
const stunSweep = 64

// noteStun records id stunned until that tick. It only feeds the card: a
// stun's effect is the hold on the pawn's motion and job.
func (s *skillState) noteStun(id entity.EntityID, until, now uint64) {
	if s.stun == nil {
		s.stun = make(map[entity.EntityID]uint64)
	}
	if len(s.stun) >= stunSweep {
		maps.DeleteFunc(s.stun, func(_ entity.EntityID, u uint64) bool { return u <= now })
	}
	s.stun[id] = max(s.stun[id], until)
}

// renamePet is the name an animal called cur takes when asked for name, ""
// for no change: name, keeping cur aside on the first rename; or for "", the
// kept name.
func (s *skillState) renamePet(id entity.EntityID, cur, name string) string {
	kept, renamed := s.petNames[id]
	switch {
	case name == "":
		delete(s.petNames, id)
		return kept
	case !renamed:
		if s.petNames == nil {
			s.petNames = make(map[entity.EntityID]string)
		}
		s.petNames[id] = cur
	}
	return name
}

// exportPetNames is the PetNames save field in id order (nil: none).
func (s *skillState) exportPetNames() []entry[string] {
	var out []entry[string]
	for _, id := range slices.Sorted(maps.Keys(s.petNames)) {
		out = append(out, entry[string]{id, s.petNames[id]})
	}
	return out
}

// importPetNames restores exportPetNames' state.
func (s *skillState) importPetNames(es []entry[string]) {
	for _, e := range es {
		if s.petNames == nil {
			s.petNames = make(map[entity.EntityID]string, len(es))
		}
		s.petNames[e.ID] = e.V
	}
}

// pawnFx is everything derived from a bio: the stat sheet and the per
// skill trait/condition factors.
type pawnFx struct {
	sheet     stat.Sheet
	workPct   [skill.NumSkills]int16 // pawngen.SkillWorkPct
	learnPct  [skill.NumSkills]int16 // pawngen.LearnPct
	incapable backstory.Bits
	traits    []trait.ID
	neutral   bool        // base sheet, all factors 100%: the fast path
	bodyAim   int32       // derived capacity score, updated independently of the sheet
	body      bodyStatKey // the Moving/Manipulation stat-layer key (body.go)
	gear      int32       // the worn armour's MoveSpeed offset it was built with (game/gearfacts, GEAR-009)
}

func (fx *pawnFx) hasTrait(t trait.ID) bool {
	return fx != nil && slices.Contains(fx.traits, t)
}

// learnLog is the skill domain's deterministic seven-day history.
type learnLog = skill.LearnLog

type workingRec struct {
	sk   skill.ID
	tick uint64
}

// needCarry holds the permille left over by non-neutral need rates.
type needCarry struct{ hunger, rest, joy int32 }

func (s *skillState) ensure() {
	if s.bios != nil {
		return
	}
	s.bios = make(map[entity.EntityID]pawngen.Pawn)
	s.skills = make(map[entity.EntityID]*skill.Set)
	s.stats = make(map[entity.EntityID]*pawnFx)
	s.workCarry = make(map[entity.EntityID]int32)
	s.learned = make(map[entity.EntityID]*learnLog)
	s.working = make(map[entity.EntityID]workingRec)
	s.carry = make(map[entity.EntityID]*needCarry)
}

// legacyBio is the neutral identity of pawn id called name (old saves,
// SpawnNamedPawn): its look is exactly the renderer's historic look.
func legacyBio(id entity.EntityID, name string) pawngen.Pawn {
	return pawngen.Legacy(uint64(id), name, look.SkinCount, look.HairCount, look.ClothCount)
}

// giveBio installs p as id's identity: skills from p, stats rebuilt.
// SETUP calls it for raiders it wants generated; spawnGenerated and
// SpawnNamedPawn call it for colonists.
func (g *Game) giveBio(id entity.EntityID, p pawngen.Pawn) {
	g.sk.ensure()
	g.sk.bios[id] = p
	set := p.Skills
	g.sk.skills[id] = &set
	g.rebuildStats(id)
}

// spawnGenerated creates colonist p at (x, y): the same stores as
// SpawnNamedPawn plus its bio, skills and stats; incapable work types
// start at priority 0. It fails when the tile is not walkable. SETUP
// spawns through it (spawnGeneratedFn = (*Game).spawnGenerated).
func (g *Game) spawnGenerated(p pawngen.Pawn, x, y int) (entity.EntityID, error) {
	name := p.Nick
	if name == "" {
		name = p.First
	}
	id, err := g.SpawnNamedPawn(x, y, name)
	if err != nil {
		return 0, err
	}
	g.giveBio(id, p)
	pr := g.prio[id]
	inc := p.Incapable(backstoriesOf(g), traitsOf(g)).WorkMask()
	for t := work.Type(0); t < work.NumTypes; t++ {
		if inc.Enabled(t) {
			pr[t] = 0
		}
	}
	g.prio[id] = pr
	g.labor.Set(id, pr.Mask())
	for _, c := range p.Conditions {
		if c == pawngen.Exhausted {
			n, _ := g.need.Get(id)
			n.Rest = needs.Full * pawngen.ExhaustedRest / 100
			g.need.Set(id, n)
		}
	}
	switch { // TEMP-4: SpawnNamedPawn dressed it in a T-shirt and pants
	case p.Look.Bare: // NoClothes: it arrives naked
		delete(g.apparel, id)
	case backstoriesOf(g).DefOf(p.Childhood).Tags == backstory.TagNeolithic: // a tribal childhood: tribalwear
		g.apparel[id] = craft.Tribal()
	}
	return id, nil
}

// bioFor returns id's identity (ok false for pawns without a bio).
func (g *Game) bioFor(id entity.EntityID) (pawngen.Pawn, bool) {
	p, ok := g.sk.bios[id]
	return p, ok
}

// rebuildStats derives id's stat sheet and factors from its bio: body,
// age, conditions, traits, then the difficulty layer, then the wounded
// body's capacities (body.go; a pawn without a bio gets that layer alone).
func (g *Game) rebuildStats(id entity.EntityID) {
	bk := keyOf(g.bodies[id])
	key, gm := statKeyOf(bk), gearfacts.MovePermille(g.apparel[id]) // body.go: stats exclude Sight; worn armour
	p, ok := g.sk.bios[id]
	if !ok {
		if key == healthyStatKey && gm == 0 && bodyAimOf(bk) == 0 {
			delete(g.sk.stats, id)
			return
		}
		fx := &pawnFx{sheet: stat.Build(stat.Base(), gearfacts.Mods(gm), bodyMods(key)), body: key, bodyAim: bodyAimOf(bk), gear: gm}
		for sk := skill.ID(0); sk < skill.NumSkills; sk++ {
			fx.workPct[sk], fx.learnPct[sk] = 100, 100
		}
		g.sk.stats[id] = fx
		return
	}
	layers := append(pawngen.StatLayers(p, traitsOf(g)), g.difficultyMods(), gearfacts.Mods(gm), bodyMods(key))
	if sm := g.sk.content.StatMods; len(sm.Defs) > 0 { // the plugins' stat_mods, last
		layers = append(layers, sm.Layer(statFacts(g, p, key)))
	}
	fx := &pawnFx{sheet: stat.Build(stat.Base(), layers...), incapable: p.Incapable(backstoriesOf(g), traitsOf(g)), traits: p.Traits, body: key, bodyAim: bodyAimOf(bk), gear: gm}
	fx.neutral = fx.sheet == stat.Base()
	for sk := skill.ID(0); sk < skill.NumSkills; sk++ {
		fx.workPct[sk] = int16(pawngen.SkillWorkPct(p, traitsOf(g), sk))
		fx.learnPct[sk] = int16(pawngen.LearnPct(p, traitsOf(g), sk))
		if fx.workPct[sk] != 100 || fx.learnPct[sk] != 100 {
			fx.neutral = false
		}
	}
	g.sk.stats[id] = fx
}

// statFacts is what a stat_mod's condition reads of p: its trait and
// bio condition keys, and injured when its body moves a stat (key is not
// healthy). Each changes only where the sheet is rebuilt: a new bio
// (giveBio), a stat-moving body change (bodyChanged) and every load
// (importBios, body import).
func statFacts(g *Game, p pawngen.Pawn, key bodyStatKey) statmod.Facts {
	f := statmod.Facts{Injured: key != healthyStatKey}
	for _, t := range p.Traits {
		f.Traits = append(f.Traits, traitsOf(g).Key(t))
	}
	for _, c := range p.Conditions {
		f.Conditions = append(f.Conditions, c.Key())
	}
	return f
}

// rebuildAllStats rebuilds every sheet (difficulty change; SETUP calls it
// after command.SetDifficulty).
func (g *Game) rebuildAllStats() {
	for id := range g.sk.bios {
		g.rebuildStats(id)
	}
}

// difficultyMods is the difficulty step of the stat sheet: pain
// tolerance (mood is a thought line, see thoughts).
func (g *Game) difficultyMods() []stat.Mod {
	if pt := g.diffPainTolerance(); pt != 0 {
		return []stat.Mod{{Stat: stat.PainTolerance, Add: int32(pt)}}
	}
	return nil
}

// statOf is one stat of id (the neutral value for pawns without a bio).
func (g *Game) statOf(id entity.EntityID, s stat.ID) int32 {
	var v int32
	if fx := g.sk.stats[id]; fx != nil {
		v = fx.sheet[s]
		if s == stat.ShootAcc {
			v += fx.bodyAim
		}
	} else {
		v = stat.Base()[s]
	}
	if g.mind != nil && (s == stat.ShootAcc || s == stat.MoveSpeed || s == stat.WorkSpeed) {
		if in, ok := g.mind.Inspire.Of(id); ok {
			v = mind.AdjustStat(s, v, in.Kind)
		}
	}
	return v
}

// skillOf is id's skill sk (neutral for pawns without a bio).
func (g *Game) skillOf(id entity.EntityID, sk skill.ID) skill.Skill {
	if s := g.sk.skills[id]; s != nil && sk < skill.NumSkills {
		return s[sk]
	}
	return skill.Skill{Level: skill.Neutral}
}

// incapableOf is everything id can't do.
func (g *Game) incapableOf(id entity.EntityID) backstory.Bits {
	if fx := g.sk.stats[id]; fx != nil {
		return fx.incapable
	}
	return 0
}

// incapableWork is the work types id can never do.
func (g *Game) incapableWork(id entity.EntityID) work.Mask { return g.incapableOf(id).WorkMask() }

// groupHost is the pawn groups' view of g (#22), colony-wide so no map's
// pass sees it differently. A member is a living colonist of the colony at
// home, on another map or with a caravan (adaptationMember: not a prisoner,
// guest, raider, kidnapped or escaped); gone is never the colony's again:
// forgotten (a closed map), dead, escaped for good, no colonist at all (an
// animal) or another faction's (a raider, guest or their prisoner). A
// kidnapped or imprisoned colonist is neither: kept, but not applied to.
func groupHost(g *Game) pawngroup.Host {
	gone := func(id entity.EntityID) bool {
		v, ok := g.vital.Get(id)
		p := g.personOf(id)
		return !ok || v.Status == health.Dead || !g.isPawn(id) || p != nil && (p.Where == whereEscaped || p.Faction != 0)
	}
	member := func(id entity.EntityID) bool { return adaptationMember(g, id) }
	incapable := func(id entity.EntityID, t work.Type) bool { return g.incapableWork(id).Enabled(t) }
	here := func(id entity.EntityID) bool { return g.onMap(id) && g.alive(id) } // what cmdAssignArea takes (areas.go): not downed
	return pawngroup.Host{Member: member, Gone: gone, Here: here, Priorities: g.prioOf, Schedule: g.scheduleOf, Incapable: incapable}
}

// canViolence reports whether id may attack at all.
func (g *Game) canViolence(id entity.EntityID) bool {
	return g.incapableOf(id)&backstory.Violence == 0
}

// incapableWhy names why id can't do work type t: "Violence (backstory:
// Convoy mechanic)"; "" when it can.
func (g *Game) incapableWhy(id entity.EntityID, t work.Type) string {
	if !g.incapableWork(id).Enabled(t) {
		return ""
	}
	p, book := g.sk.bios[id], backstoriesOf(g)
	reasons, inc := p.IncapableReasons(book, traitsOf(g)), p.Incapable(book, traitsOf(g)) // one reason per bit, in bit order
	i := 0
	for b := backstory.Bits(1); b&backstory.AllBits != 0; b <<= 1 {
		if inc&b == 0 {
			continue
		}
		if b.WorkMask().Enabled(t) && i < len(reasons) {
			return reasons[i]
		}
		i++
	}
	return "incapable"
}

// IncapableReason is the Work tab tooltip of colonist id's cell for work
// type t ("Incapable: Violence (backstory: Convoy mechanic)"), "" when it
// can do that work.
func (g *Game) IncapableReason(id entity.EntityID, t work.Type) string {
	if why := g.incapableWhy(id, t); why != "" {
		return "Incapable: " + why
	}
	return ""
}

// --- work progress and learning ------------------------------------

// workProgress is how much work pawn id does this tick on work trained
// by skill sk (hasSkill false: work speed only). Rate combines WorkSpeed,
// skill speed and trait/condition factors, carried in permille. Mood
// changes mental break risk rather than reducing direct work progress.
func (g *Game) workProgress(id entity.EntityID, sk skill.ID, hasSkill bool) int {
	return g.workProgressPct(id, sk, hasSkill, 100)
}

// workProgressPct is workProgress with an extra speed factor in percent
// (a bench's tool cabinets).
func (g *Game) workProgressPct(id entity.EntityID, sk skill.ID, hasSkill bool, pct int) int {
	if hasSkill {
		g.sk.ensure()
		g.sk.working[id] = workingRec{sk: sk, tick: uint64(g.clock.Now())}
	}
	rate := int64(1000)
	if fx := g.sk.stats[id]; fx != nil && !fx.neutral || hasSkill && roster.LevelSpeed(sk, g.skillOf(id, sk).Level) != 1000 || pct != 100 || g.mind.Inspire.Has(id, mind.WorkFrenzy) {
		rate = int64(g.statOf(id, stat.WorkSpeed)) * int64(pct) / 100
		if hasSkill {
			rate = rate * int64(roster.LevelSpeed(sk, g.skillOf(id, sk).Level)) / 1000
			if fx := g.sk.stats[id]; fx != nil {
				rate = rate * int64(fx.workPct[sk]) / 100
			}
		}
	}
	if hasSkill && sk == skill.Mining {
		rate = rate * int64(miningrules.SightSpeed(g.capacity(id, body.Sight))) / 1000
	}
	units := 1
	if c := g.sk.workCarry[id]; rate != 1000 || c != 0 {
		g.sk.ensure()
		total := int64(c) + max(rate, 1)
		units = int(total / 1000)
		if rest := int32(total % 1000); rest != 0 {
			g.sk.workCarry[id] = rest
		} else {
			delete(g.sk.workCarry, id)
		}
	}
	if hasSkill && units > 0 {
		g.learn(id, sk, units)
	}
	return units
}

// learn trains id's skill sk by xp points of raw experience (× LearnRate
// × trait learning factor; the passion multiplier is skill.Learn's),
// past skill.SoftCapDay a day it counts at skill.SoftCapRate %. Incapable skills never learn;
// pawns without a skill set (animals, plain raiders) learn nothing.
func (g *Game) learn(id entity.EntityID, sk skill.ID, xp int) {
	set := g.sk.skills[id]
	if set == nil || sk >= skill.NumSkills || xp <= 0 || g.incapableOf(id).DisablesSkill(sk) {
		return
	}
	lg := g.learnLogOf(id)
	if fx := g.sk.stats[id]; fx != nil && !fx.neutral {
		// LearnRate × trait learning, hundredths carried per skill
		f := int64(fx.sheet[stat.LearnRate]) * int64(fx.learnPct[sk]) / 1000
		raw := int64(xp)*f + int64(lg.Carry[sk])
		xp, lg.Carry[sk] = int(raw/100), int16(raw%100)
		if xp <= 0 {
			return
		}
	}
	s := &set[sk]
	before, lv := roster.TotalXP(*s), s.Level
	skill.LearnCapped(s, xp, int(lg.Today[sk]))
	gain := int32(roster.TotalXP(*s) - before) // what was banked: a maxed skill clamps
	lg.Today[sk] += gain
	lg.Week[lg.Day%7][sk] += gain
	if s.Level != lv {
		g.rebuildStats(id)
	}
}

// learnLogOf returns id's XP history advanced to the current game day.
func (g *Game) learnLogOf(id entity.EntityID) *learnLog {
	g.sk.ensure()
	day := int32(uint64(g.clock.Now()) / clock.TicksPerDay)
	lg := g.sk.learned[id]
	if lg == nil {
		lg = &learnLog{Day: day}
		g.sk.learned[id] = lg
	}
	lg.Roll(day)
	return lg
}

// combatLearn trains the attack skill of a colonist that just struck by
// xp (CBT-2: attack.CombatXP, a hit teaching more than a miss).
func (g *Game) combatLearn(id entity.EntityID, ranged bool, xp int) {
	sk := skill.Melee
	if ranged {
		sk = skill.Shooting
	}
	g.learn(id, sk, xp)
}

// skillsDaily runs once a day at id's hour bucket (id % 24, as mental
// breaks spread theirs): skill decay. Age has its own owner (aging.Day).
func (g *Game) skillsDaily(id entity.EntityID, now uint64) {
	if (now+uint64(clock.TicksPerDay)-uint64(id%24)*clock.TicksPerHour)%clock.TicksPerDay != 0 {
		return
	}
	g.dayPasses(id)
}

// dayPasses is one day for id's skills.
func (g *Game) dayPasses(id entity.EntityID) {
	set := g.sk.skills[id]
	if _, ok := g.sk.bios[id]; !ok || set == nil {
		return
	}
	changed := false
	for sk := range set {
		l, before := set[sk].Level, roster.TotalXP(set[sk])
		skill.DecayDay(&set[sk])
		if loss := before - roster.TotalXP(set[sk]); loss > 0 {
			lg := g.learnLogOf(id)
			lg.Today[sk] -= int32(loss)
		}
		changed = changed || set[sk].Level != l
	}
	if changed {
		g.rebuildStats(id)
	}
}

// --- yields, accuracy, traits ---------------------------------------

// miningYieldPermil reads the actual worker's live capacities and skill.
func (g *Game) miningYieldPermil(id entity.EntityID) int {
	return miningrules.Yield(int(g.skillOf(id, skill.Mining).Level), g.capacity(id, body.Manipulation), g.capacity(id, body.Sight))
}

// butcherYield scales a butchering yield (meat, leather) by the butcher's
// efficiency (FOOD-3, wiki: Butchery efficiency, by Cooking) and the
// difficulty's butcher yield, rounded to nearest.
func (g *Game) butcherYield(id entity.EntityID, qty int) int {
	return (g.diffYield(DiffButcher, qty)*animal.ButcheryEfficiency(int(g.skillOf(id, skill.Cooking).Level)) + 500) / 1000
}

// ReasonSkill refuses work the colonist is not skilled enough for.
const ReasonSkill = "not skilled enough"

// meleeOf is id's melee numbers for the wiki's hit and dodge curves
// (CBT-2): its Melee level (a creature has none), Sight, Manipulation and
// Moving, the MeleeAcc stat as a points offset after the curve (original
// tuning), downed, Brawler from Scrapper, Nimble from LightFooted.
func (g *Game) meleeOf(id entity.EntityID) attack.Melee {
	k := keyOf(g.bodies[id]) // body.go: Moving, Manipulation, Sight (healthy without a body)
	m := attack.Melee{Moving: int(k[0]), Manip: int(k[1]), Sight: int(k[2]), Brawler: g.sk.stats[id].hasTrait(trait.Scrapper)}
	if v, ok := g.vital.Get(id); ok {
		m.Skill, m.Skilled, m.Offset, m.Down = int(g.skillOf(id, skill.Melee).Level), true, 10*int(g.statOf(id, stat.MeleeAcc)), v.Status != health.Alive
		bio, _ := g.personBio(id)
		m.Brawler = slices.Contains(bio.Traits, trait.Scrapper)
		m.Nimble = slices.Contains(bio.Traits, trait.LightFooted)
	}
	return m
}

// aimTicksFor scales a ranged aim (warmup) time by AimCooldown; melee is never scaled (SHT-103).
func (g *Game) aimTicksFor(id entity.EntityID, ticks int) int {
	if r := g.statOf(id, stat.AimCooldown); r != 1000 {
		return max(1, ticks*int(r)/1000)
	}
	return ticks
}

// paceStep scales a step time by MoveSpeed (time ÷ speed), the sheet rebuilt first if id's armour changed (GEAR-009).
func (g *Game) paceStep(id entity.EntityID, ticks int) int {
	if fx, gm := g.sk.stats[id], gearfacts.MovePermille(g.apparel[id]); fx == nil && gm != 0 || fx != nil && fx.gear != gm {
		g.sk.ensure()
		g.rebuildStats(id)
	}
	if r := g.statOf(id, stat.MoveSpeed); r != 1000 && r > 0 {
		return max(1, (ticks*1000+int(r)-1)/int(r))
	}
	return ticks
}

// lovesWork is the passion of the skill id is working with right now
// (NoPassion when idle or not on skilled work).
func (g *Game) lovesWork(id entity.EntityID) skill.Passion {
	sk, ok := activeSkill(g, id)
	if !ok {
		return skill.NoPassion
	}
	return g.skillOf(id, sk).Passion
}

// activeSkill is the skill id is working with right now: it made progress
// within workingTicks and is still on that job.
func activeSkill(g *Game, id entity.EntityID) (skill.ID, bool) {
	w, ok := g.sk.working[id]
	if !ok || uint64(g.clock.Now())-w.tick > workingTicks {
		return 0, false
	}
	if j, _ := g.jobs.Get(id); !j.Active() || j.Kind == job.Sleep || j.Kind == job.Eat {
		return 0, false
	}
	return w.sk, true
}

// traitThoughts uses the frozen trait book and current work passion.
func (g *Game) traitThoughts(id entity.EntityID, ts []mood.Thought) []mood.Thought {
	var ids []trait.ID
	if fx := g.sk.stats[id]; fx != nil {
		ids = fx.traits
	}
	return trait.ApplyThoughts(traitsOf(g), ids, ts, g.lovesWork(id), g.moodOffset())
}

// comfortShift is id's ColdComfort and HeatComfort (tenths of a degree
// added to the comfort floor and ceiling).
func (g *Game) comfortShift(id entity.EntityID) (cold, heat int) {
	return int(g.statOf(id, stat.ColdComfort)), int(g.statOf(id, stat.HeatComfort))
}

// breakOffset is the trait shift of id's break threshold (Steady −6:
// breaks later; Brittle +6).
func (g *Game) breakOffset(id entity.EntityID) int { return int(g.statOf(id, stat.BreakThreshold)) }

// decayNeeds is one awake tick of hunger and rest loss at id's rates
// (needs.Decay itself for neutral rates).
func (g *Game) decayNeeds(id entity.EntityID, n needs.Pair, now uint64) needs.Pair {
	hr, rr := g.statOf(id, stat.HungerRate), g.statOf(id, stat.RestRate)
	hr, rr = g.diseaseNeedRates(id, hr, rr) // disease.go (MED-04): gut worms, muscle parasites, malnutrition
	if hr == 1000 && rr == 1000 {
		return needs.Decay(n, now)
	}
	c := g.needCarryOf(id)
	return needs.DecayRated(n, now, hr, rr, &c.hunger, &c.rest)
}

// recreationEligible is a physical need of ordinary colony residents,
// not prisoners, visitors or hostile pawns.
func recreationEligible(g *Game, id entity.EntityID) bool {
	if !g.colonist(id) || g.prison.Is(id) {
		return false
	}
	if p := g.personOf(id); p != nil {
		return p.Faction == 0 && (p.Where == whereColony || p.Where == whereCaravan)
	}
	return true
}

// joyForScheduling is neutral for pawns without a recreation need.
func joyForScheduling(g *Game, id entity.EntityID) int {
	if !recreationEligible(g, id) {
		return recreation.Full
	}
	return g.joy[id]
}

func addRecreation(g *Game, id entity.EntityID, amount int) {
	if recreationEligible(g, id) {
		g.joy[id] = recreation.Clamp(g.joy[id] + amount)
	}
}

// drainJoy is one awake tick of recreation drain: RecreationRate, less
// 20%/40% while doing minor/major passion work.
func (g *Game) drainJoy(id entity.EntityID, now uint64) {
	if !recreationEligible(g, id) || now%recreation.DrainPeriod != 0 || g.joy[id] <= 0 {
		return
	}
	r := recreate.PassionDrain(g.statOf(id, stat.RecreationRate), g.lovesWork(id))
	if r == 1000 {
		g.joy[id]--
		return
	}
	c := g.needCarryOf(id)
	for c.joy += r; c.joy >= 1000 && g.joy[id] > 0; c.joy -= 1000 {
		g.joy[id]--
	}
}

func (g *Game) needCarryOf(id entity.EntityID) *needCarry {
	g.sk.ensure()
	c := g.sk.carry[id]
	if c == nil {
		c = &needCarry{}
		g.sk.carry[id] = c
	}
	return c
}

// --- incapability ----------------------------------------------------

// incapableToast tells the player a work type can't be enabled.
func (g *Game) incapableToast(id entity.EntityID, t work.Type) {
	pos, _ := g.positions.Get(id)
	g.message(pos.X, pos.Y, "Incapable: %s", g.incapableWhy(id, t))
}

// ReasonIncapableOf prefixes a forced order refused by an incapability.
const ReasonIncapableOf = "Incapable: "

// orderWork is the work type each forced order needs.
var orderWork = map[command.Order]work.Type{
	command.OrderBuild:       work.Construct,
	command.OrderDeconstruct: work.Construct,
	command.OrderSmooth:      work.Construct,
	command.OrderFlick:       work.Construct, // PLAY-021: flicking is construction work
	command.OrderSupply:      work.Haul,
	command.OrderHaul:        work.Haul,
	command.OrderRefuel:      work.Haul,
	command.OrderHarvest:     work.Grow,
	command.OrderSow:         work.Grow,
	command.OrderCut:         work.PlantCut, // FOOD-2
	command.OrderMine:        work.Mine,
	command.OrderHunt:        work.Hunt,
}

// incapableOrder is the refusal of a forced order id can never do, ""
// when it may. Attack needs violence like Hunt.
func (g *Game) incapableOrder(id entity.EntityID, o command.Order) string {
	if g.incapableOf(id) == 0 {
		return ""
	}
	t, ok := orderWork[o]
	if o == command.OrderAttack {
		t, ok = work.Hunt, true
	}
	if ok && g.incapableWork(id).Enabled(t) {
		return ReasonIncapableOf + g.incapableWhy(id, t)
	}
	return ""
}

// --- read models -----------------------------------------------------

// fillPawnBio fills a pawn view's identity: sex, build, age, look,
// incapable work, skill levels and passions, title. Pawns without a bio
// (raiders SETUP did not generate) read as legacy pawns.
func (g *Game) fillPawnBio(pv *PawnView) {
	pv.CanTalk = g.alive(pv.ID) && g.capacity(pv.ID, body.Talking) > 0
	p, ok := g.sk.bios[pv.ID]
	if !ok {
		stored, _ := g.personBio(pv.ID) // a raider's or visitor's: only its ages show
		p = legacyBio(pv.ID, pv.Name).WithAges(stored)
	}
	pv.Sex, pv.Build, pv.AgeYears = p.Look.Sex.Label(), p.Look.Build.Label(), p.AgeYears()
	pv.ChronoYears, pv.Look, pv.Title = p.ChronoYears(), p.Look, p.Title(backstoriesOf(g))
	pv.Incapable = p.Incapable(backstoriesOf(g), traitsOf(g)).WorkMask()
	for sk := skill.ID(0); sk < skill.NumSkills; sk++ {
		s := g.skillOf(pv.ID, sk)
		if !ok {
			s = skill.Skill{Level: skill.Neutral}
		}
		pv.SkillLv[sk], pv.Passion[sk] = s.Level, uint8(s.Passion)
	}
}

// bioView is the Bio tab model of id: its identity with the live skills.
func (g *Game) bioView(id entity.EntityID) (BioView, bool) {
	p, ok := g.sk.bios[id]
	if !ok {
		return BioView{}, false
	}
	if set := g.sk.skills[id]; set != nil {
		p.Skills = *set
	}
	return roster.BioOf(p, backstoriesOf(g), traitsOf(g)), true
}

// --- saves ------------------------------------------------------------
// save.go (lead) carries these as saveState.Bios, .Skills and .WorkCarry.

// exportBios is the pawn identity state a save carries: every bio, the
// live skills and the fractional work.
func (g *Game) exportBios(owned ...bool) (bios map[entity.EntityID]pawngen.Pawn, skills map[entity.EntityID]skill.Set, carry map[entity.EntityID]int32) {
	if len(g.sk.bios) == 0 {
		return nil, nil, nil
	}
	bios = make(map[entity.EntityID]pawngen.Pawn, len(g.sk.bios))
	skills = make(map[entity.EntityID]skill.Set, len(g.sk.skills))
	for id, p := range g.sk.bios {
		bios[id] = saveutil.OwnPawn(len(owned) > 0 && owned[0], p)
	}
	for id, set := range g.sk.skills {
		skills[id] = *set
	}
	if len(g.sk.workCarry) > 0 {
		carry = make(map[entity.EntityID]int32, len(g.sk.workCarry))
		for id, c := range g.sk.workCarry {
			carry[id] = c
		}
	}
	return bios, skills, carry
}

// importBios restores exportBios' state and migrates older saves: every
// colonist without a bio (a v1 save) gets its legacy identity, so its
// look and temperament are unchanged. Call it once the colonists' names
// and the Setup (difficulty) are restored.
func (g *Game) importBios(bios map[entity.EntityID]pawngen.Pawn, skills map[entity.EntityID]skill.Set, carry map[entity.EntityID]int32) {
	g.sk.ensure()
	for id, p := range bios {
		g.giveBio(id, p)
	}
	for id, set := range skills {
		if cur := g.sk.skills[id]; cur != nil {
			*cur = set
		}
	}
	for id, c := range carry {
		g.sk.workCarry[id] = c
	}
	for _, id := range g.pawnIDs {
		if _, ok := g.sk.bios[id]; !ok {
			n, _ := g.names.Get(id)
			g.giveBio(id, legacyBio(id, n))
		}
	}
}

// --- difficulty and scenario hooks ----------------------------------
// SETUP's difficulty and scenario state (setup.go): a legacy colony gets
// every factor at 100%.

// diffYield scales a yield by difficulty field f (DiffCrop, DiffMine,
// DiffButcher); positive yields stay at least 1.
func (g *Game) diffYield(f, qty int) int {
	v := g.diffScale(f, qty)
	if qty > 0 {
		v = max(v, 1)
	}
	return v
}

// diffPainTolerance is the difficulty's pain tolerance offset, percent
// (0 for a legacy colony).
func (g *Game) diffPainTolerance() int {
	if !g.hasSetup() {
		return 0
	}
	return g.diff().PainTolerance
}

// Skill aliases for the work sites in other files (no extra imports
// there).
const (
	skShooting     = skill.Shooting
	skMelee        = skill.Melee
	skConstruction = skill.Construction
	skMining       = skill.Mining
	skCooking      = skill.Cooking
	skPlants       = skill.Plants
	skAnimals      = skill.Animals
	skMedicine     = skill.Medicine
	skSocial       = skill.Social
	skIntellectual = skill.Intellectual
	skNone         = skill.NumSkills // work speed only (hasSkill false)
)
