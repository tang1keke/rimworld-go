// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package facet

import (
	"fmt"
	"maps"
	"slices"
	"sort"

	"rimworld-go/api/internal/coreview"
	"rimworld-go/api/internal/haulread"
	"rimworld-go/api/internal/observe"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/geology"
	"rimworld-go/internal/domain/world/roof"
	"rimworld-go/internal/domain/world/terrain"
	"rimworld-go/pkg/behavior"
	"rimworld-go/pkg/modapi"
)

// pathGroups are facets 95, 97, 101, 102, 108 and 109: tactical cells, mining
// sites, opinions, paths and the way out.
func pathGroups() []observe.Group {
	return []observe.Group{
		tacticalCellsGroup(),
		miningSitesGroup(),
		pawnOpinionsGroup(),
		pawnPathsGroup(),
		prospectivePawnPathsGroup(),
		exitAccessGroup(),
	}
}

type (
	pathsSightKey struct{}
	pathsHomeKey  struct{}
)

// --- Facet 95: TacticalCells ---

func tacticalCellsGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetTacticalCells},
		Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
			return []observe.Source{newPathsTacticalCellsSource(at, logs[0])}
		},
	}
}

type pathsTacticalCellsSource struct {
	at observe.Site
	c  compared
}

func newPathsTacticalCellsSource(at observe.Site, log *observe.Log) *pathsTacticalCellsSource {
	m := at.M
	s := &pathsTacticalCellsSource{at: at}
	s.c = compared{
		facet: modapi.ObservationFacetTacticalCells,
		log:   log,
		ids: func() []uint64 {
			gr := game.S1MapGrid(m)
			cols := (gr.Width() + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
			rows := (gr.Height() + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
			n := cols * rows
			out := make([]uint64, n)
			for i := range n {
				out[i] = uint64(i + 1)
			}
			return out
		},
		read: func(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
			return observationTacticalFieldsReadTacticalCells(at.G, m, modapi.ObservationFacetTacticalCells, nil, id, families, nil)
		},
		gates: []gate{
			{
				families: nativeObsTacticalBounds,
				now: func() any {
					gr := game.S1MapGrid(m)
					return [2]int{gr.Width(), gr.Height()}
				},
			},
			{
				families: nativeObsTacticalFire,
				now: func() any {
					return game.S1FireStateVer(game.S1MapFire(m))
				},
			},
			{
				families: nativeObsTacticalRoof,
				now: func() any {
					return [2]uint64{game.S1MapRoofVer(m), game.S1MapStructVer(m)}
				},
				rows: pathsRoofChangedChunks(m),
			},
			{
				families: nativeObsTacticalTerrain,
				now: func() any {
					return [4]uint64{
						game.S1MapGrid(m).Version(),
						game.S1FogStateVer(game.S1MapFog(m)),
						game.S1MapRoofVer(m),
						game.S1MapStructVer(m),
					}
				},
			},
			{
				families: nativeObsTacticalRoom,
				now: func() any {
					return [4]uint64{
						game.S1MapStructVer(m),
						game.S1MapGrid(m).Version(),
						game.S1FogStateVer(game.S1MapFog(m)),
						game.S1MapBldgs(m).Ver(),
					}
				},
			},
		},
	}
	return s
}

// pathsRoofChangedChunks reports tactical chunk IDs whose roof flags changed
// since the last check (roofx.ver only counts Roofed transitions, not plans or
// build areas).
func pathsRoofChangedChunks(m *game.S1MapState) func() []uint64 {
	var last []roof.Cell
	return func() []uint64 {
		cur := game.S1MapRoofs(m)
		if slices.Equal(last, cur) {
			return nil
		}
		gr := game.S1MapGrid(m)
		w, h := gr.Width(), gr.Height()
		cols := (w + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
		rows := (h + nativeObservationTacticalChunk - 1) / nativeObservationTacticalChunk
		if len(last) != len(cur) {
			out := make([]uint64, cols*rows)
			for i := range out {
				out[i] = uint64(i + 1)
			}
			last = slices.Clone(cur)
			return out
		}
		var out []uint64
		for cy := range rows {
			y0, y1 := cy*nativeObservationTacticalChunk, min(h, (cy+1)*nativeObservationTacticalChunk)
			for cx := range cols {
				x0, x1 := cx*nativeObservationTacticalChunk, min(w, (cx+1)*nativeObservationTacticalChunk)
				changed := false
				for y := y0; y < y1; y++ {
					row := y * w
					if !slices.Equal(last[row+x0:row+x1], cur[row+x0:row+x1]) {
						changed = true
						break
					}
				}
				if changed {
					out = append(out, uint64(cy*cols+cx+1))
				}
			}
		}
		copy(last, cur)
		return out
	}
}

func (s *pathsTacticalCellsSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	if len(selector) != 0 {
		return observe.Scope{}
	}
	full := nativeObsTacticalBounds | nativeObsTacticalFire | nativeObsTacticalGeometry
	delta := full &^ nativeObsTacticalCover
	return observe.Scope{
		Full:  full,
		Delta: delta,
		Rows:  &pathsTacticalCellsRows{at: s.at},
	}
}

func (s *pathsTacticalCellsSource) Follow(families modapi.FamilyMask)  { s.c.Follow(families) }
func (s *pathsTacticalCellsSource) Refresh(families modapi.FamilyMask) { s.c.Refresh(families) }

type pathsTacticalCellsRows struct {
	at    observe.Site
	sight *coreview.SightSnapshot
}

func (r *pathsTacticalCellsRows) Next(after uint64) (uint64, bool) {
	if after == ^uint64(0) {
		return 0, false
	}
	if _, _, _, _, ok := nativeObservationTacticalChunkRect(r.at.M, after+1); ok {
		return after + 1, true
	}
	return 0, false
}

func (r *pathsTacticalCellsRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	if _, _, _, _, ok := nativeObservationTacticalChunkRect(r.at.M, id); ok {
		return asked
	}
	return 0
}

func (r *pathsTacticalCellsRows) sightSnapshot() *coreview.SightSnapshot {
	if r.sight == nil {
		r.sight = r.at.Share(pathsSightKey{}, func() any {
			m := r.at.M
			gr := game.S1MapGrid(m)
			return coreview.CombatSightSnapshot(game.S1MapCombat(m).Sight, gr.Width(), gr.Height())
		}).(*coreview.SightSnapshot)
	}
	return r.sight
}

func (r *pathsTacticalCellsRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if families&nativeObsTacticalCover == 0 {
		return observationTacticalFieldsReadTacticalCells(r.at.G, r.at.M, modapi.ObservationFacetTacticalCells, nil, id, families, nil)
	}
	snap := r.sightSnapshot()
	if rest := families &^ nativeObsTacticalCover; rest == 0 {
		return pathsTacticalGeometryFields(r.at.G, r.at.M, id, nativeObsTacticalCover, snap)
	} else {
		fields, ok := observationTacticalFieldsReadTacticalCells(r.at.G, r.at.M, modapi.ObservationFacetTacticalCells, nil, id, rest, nil)
		if !ok {
			return nil, false
		}
		coverFields, ok := pathsTacticalGeometryFields(r.at.G, r.at.M, id, nativeObsTacticalCover, snap)
		if !ok {
			return nil, false
		}
		maps.Copy(fields, coverFields)
		return fields, true
	}
}

// --- Facet 97: MiningSites ---

func miningSitesGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetMiningSites},
		Open: func(at observe.Site, logs []*observe.Log) []observe.Source {
			return []observe.Source{&pathsMiningSource{at: at, log: logs[0]}}
		},
	}
}

type pathsMiningSource struct {
	at       observe.Site
	log      *observe.Log
	followed modapi.FamilyMask
	picks    map[int]*pathsMiningPick

	cells      []pathsMiningCell
	ids        []uint64
	marks      map[[2]int]bool
	lastRoofs  []roof.Cell
	home       homeSpot
	hx, hy     int
	mineDiff   int
	ores       []behavior.MiningOreYield
	structVer  uint64
	fogVer     uint64
	roofVer    uint64
	minesVer   uint64
	gridVer    uint64
	reserveVer uint64
}

type pathsMiningCell struct {
	present  bool
	marked   bool
	visible  bool
	rockWall bool
	smoothed bool
	stone    geology.Stone
	ore      geology.Ore
	roof     uint8
	claim    uint64
	work     int32
	distance int32
}

type pathsMiningPick struct {
	log          *observe.Log
	radius, x, y int
	bound        uint64
}

func (p *pathsMiningPick) inRadius(x, y int) bool {
	dx, dy := x-p.x, y-p.y
	return max(dx, -dx)+max(dy, -dy) <= p.radius
}

func (s *pathsMiningSource) pick(radius int) *pathsMiningPick {
	hx, hy := s.home.at(s.at)
	if s.picks == nil {
		s.picks = make(map[int]*pathsMiningPick)
	}
	p := s.picks[radius]
	if p == nil {
		p = &pathsMiningPick{log: s.log.Selection(), radius: radius, x: hx, y: hy, bound: 1}
		s.picks[radius] = p
		return p
	}
	if p.x != hx || p.y != hy {
		p.x, p.y = hx, hy
		p.bound++
	}
	return p
}

func (s *pathsMiningSource) Scope(selector []byte, asked modapi.FamilyMask) observe.Scope {
	full := nativeResourceMineRows | nativeResourceMineAux
	delta := nativeResourceMineRows | nativeResourceMineOre | nativeResourceMineAnchor
	if len(selector) == 0 {
		return observe.Scope{
			Full:  full,
			Delta: delta,
			Rows:  &pathsMiningRows{s: s, asked: asked},
		}
	}
	sel := nativeMiningSelection(s.at.M, selector)
	if sel == nil {
		return observe.Scope{}
	}
	p := s.pick(sel.radius)
	return observe.Scope{
		Full:  full,
		Delta: delta,
		Log:   p.log,
		Binds: []observe.Bind{{Families: full, Value: fmt.Sprint(p.bound)}},
		Rows:  &pathsMiningRows{s: s, pick: p, asked: asked},
	}
}

func (s *pathsMiningSource) readCell(x, y, i int, bfs *haulread.HomeReachCache) pathsMiningCell {
	g, m := s.at.G, s.at.M
	if !nativeResourceMiningPresent(m, x, y) {
		return pathsMiningCell{}
	}
	t := game.S1MapTerr(m).At(x, y)
	rockWall := terrain.IsRockWall(t)
	c := pathsMiningCell{
		present:  true,
		marked:   game.S1MapMines(m)[[2]int{x, y}],
		visible:  !game.S1Fogged(g, x, y),
		rockWall: rockWall,
		smoothed: t == terrain.RockSmooth,
		stone:    game.S1StoneAt(g, x, y),
		ore:      game.S1MapGeo(m).OreAt(x, y),
		roof:     uint8(game.S1RoofAt(g, x, y)),
	}
	if res := game.S1MapReserve(m); res != nil {
		owner, _ := res.TileOwner(x, y)
		c.claim = uint64(owner)
	}
	if rockWall {
		c.work = int32(game.S1MineWorkAt(g, x, y))
	}
	if bfs != nil {
		w, h := game.S1MapGrid(m).Width(), game.S1MapGrid(m).Height()
		d := bfs.Distances[i]
		if rockWall {
			d = miningHomeAdjacentDistance(bfs, w, h, x, y)
		}
		c.distance = int32(d)
	}
	return c
}

func pathsMiningCellDiff(old, now pathsMiningCell, checkAccess bool) (changed modapi.FamilyMask) {
	if old.stone != now.stone || old.ore != now.ore || old.rockWall != now.rockWall || old.roof != now.roof || old.smoothed != now.smoothed || old.visible != now.visible {
		changed |= nativeResourceMineRock
	}
	if old.marked != now.marked || old.claim != now.claim {
		changed |= nativeResourceMineDesignation
	}
	oldChunk := old.rockWall && old.ore == geology.NoOre
	nowChunk := now.rockWall && now.ore == geology.NoOre
	if old.work != now.work || oldChunk != nowChunk || (nowChunk && old.stone != now.stone) {
		changed |= nativeResourceMineYield
	}
	if checkAccess && old.distance != now.distance {
		changed |= nativeResourceMineAccess
	}
	return changed
}

func (s *pathsMiningSource) Follow(families modapi.FamilyMask) {
	if families == 0 {
		s.followed = 0
		s.cells, s.ids, s.marks, s.lastRoofs, s.picks, s.ores = nil, nil, nil, nil, nil, nil
		return
	}
	g, m := s.at.G, s.at.M
	added := families &^ s.followed
	s.followed = families
	if s.cells == nil {
		gr := game.S1MapGrid(m)
		w, h := gr.Width(), gr.Height()
		s.cells = make([]pathsMiningCell, w*h)
		s.structVer = game.S1MapStructVer(m)
		s.fogVer = game.S1FogStateVer(game.S1MapFog(m))
		s.roofVer = game.S1MapRoofVer(m)
		s.minesVer = game.S1MapMinesVer(m)
		s.gridVer = gr.Version()
		if res := game.S1MapReserve(m); res != nil {
			s.reserveVer = res.Ver()
		}
		s.hx, s.hy = s.home.at(s.at)
		s.mineDiff = game.S1DiffYield(g, game.DiffMine, 10000)
		if s.followed&nativeResourceMineOre != 0 {
			s.ores = behaviorMiningOreYields(g)
		}
		s.marks = maps.Clone(game.S1MapMines(m))
		s.lastRoofs = slices.Clone(game.S1MapRoofs(m))
		var bfs *haulread.HomeReachCache
		if s.followed&nativeResourceMineAccess != 0 {
			bfs = miningHomeBFS(g)
		}
		for i := range w * h {
			x, y := i%w, i/w
			if c := s.readCell(x, y, i, bfs); c.present {
				s.cells[i] = c
				s.ids = append(s.ids, uint64(i+1))
			}
		}
		return
	}
	if added&nativeResourceMineAccess != 0 {
		bfs := miningHomeBFS(g)
		gr := game.S1MapGrid(m)
		w, h := gr.Width(), gr.Height()
		for _, id := range s.ids {
			i := int(id - 1)
			x, y := i%w, i/w
			d := bfs.Distances[i]
			if s.cells[i].rockWall {
				d = miningHomeAdjacentDistance(bfs, w, h, x, y)
			}
			s.cells[i].distance = int32(d)
		}
	}
	if added&nativeResourceMineOre != 0 {
		s.mineDiff = game.S1DiffYield(g, game.DiffMine, 10000)
		s.ores = behaviorMiningOreYields(g)
	}
}

func (s *pathsMiningSource) tellCell(id uint64, x, y int, old, now pathsMiningCell, changed modapi.FamilyMask) {
	tell := func(log *observe.Log, was, is bool, diff modapi.FamilyMask) {
		switch {
		case was && !is:
			log.Remove(id, nativeResourceMineRows&s.followed)
		case is && !was:
			log.Mark(id, nativeResourceMineRows&s.followed)
		case is:
			log.Mark(id, diff&s.followed)
		}
	}
	tell(s.log, old.present, now.present, changed)
	for _, p := range s.picks {
		inR := p.inRadius(x, y)
		wasIn := old.present && (inR || old.marked)
		nowIn := now.present && (inR || now.marked)
		tell(p.log, wasIn, nowIn, changed)
	}
}

func (s *pathsMiningSource) Refresh(modapi.FamilyMask) {
	if s.cells == nil {
		return
	}
	g, m := s.at.G, s.at.M
	gr := game.S1MapGrid(m)
	w, h := gr.Width(), gr.Height()

	structVer := game.S1MapStructVer(m)
	fogVer := game.S1FogStateVer(game.S1MapFog(m))
	roofVer := game.S1MapRoofVer(m)
	minesVer := game.S1MapMinesVer(m)
	gridVer := gr.Version()
	var reserveVer uint64
	res := game.S1MapReserve(m)
	if res != nil {
		reserveVer = res.Ver()
	}
	hx, hy := s.home.at(s.at)

	structMoved := structVer != s.structVer
	fogMoved := fogVer != s.fogVer
	curRoofs := game.S1MapRoofs(m)
	roofMoved := roofVer != s.roofVer || !slices.Equal(s.lastRoofs, curRoofs)
	minesMoved := minesVer != s.minesVer
	gridMoved := gridVer != s.gridVer
	reserveMoved := reserveVer != s.reserveVer
	homeMoved := hx != s.hx || hy != s.hy

	var auxChanged modapi.FamilyMask
	if homeMoved {
		s.hx, s.hy = hx, hy
		for _, p := range s.picks {
			if p.x != hx || p.y != hy {
				p.x, p.y = hx, hy
				p.bound++
			}
		}
		auxChanged |= nativeResourceMineAnchor
	}
	if s.followed&nativeResourceMineOre != 0 {
		if md := game.S1DiffYield(g, game.DiffMine, 10000); md != s.mineDiff {
			s.mineDiff = md
			if ores := behaviorMiningOreYields(g); !slices.Equal(ores, s.ores) {
				s.ores = ores
				auxChanged |= nativeResourceMineOre
			}
		}
	}
	if auxChanged &= s.followed; auxChanged != 0 {
		s.log.Mark(nativeResourceAuxID, auxChanged)
		for _, p := range s.picks {
			p.log.Mark(nativeResourceAuxID, auxChanged)
		}
	}

	checkAccess := s.followed&nativeResourceMineAccess != 0
	var bfs *haulread.HomeReachCache
	getBFS := func() *haulread.HomeReachCache {
		if checkAccess && bfs == nil {
			bfs = miningHomeBFS(g)
		}
		return bfs
	}

	recheckCell := func(x, y int, updateIDs bool) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		i := y*w + x
		old := s.cells[i]
		now := s.readCell(x, y, i, getBFS())
		if !old.present && !now.present {
			return
		}
		if !checkAccess {
			now.distance = old.distance
		}
		s.cells[i] = now
		id := uint64(i + 1)
		if updateIDs && old.present != now.present {
			at, found := slices.BinarySearch(s.ids, id)
			if now.present && !found {
				s.ids = slices.Insert(s.ids, at, id)
			} else if !now.present && found {
				s.ids = slices.Delete(s.ids, at, at+1)
			}
		}
		s.tellCell(id, x, y, old, now, pathsMiningCellDiff(old, now, checkAccess))
	}

	if structMoved || fogMoved {
		s.ids = s.ids[:0]
		for i := range w * h {
			x, y := i%w, i/w
			old := s.cells[i]
			if !old.present && !nativeResourceMiningPresent(m, x, y) {
				continue
			}
			now := s.readCell(x, y, i, getBFS())
			if !checkAccess {
				now.distance = old.distance
			}
			s.cells[i] = now
			id := uint64(i + 1)
			if now.present {
				s.ids = append(s.ids, id)
			}
			s.tellCell(id, x, y, old, now, pathsMiningCellDiff(old, now, checkAccess))
		}
		if minesMoved {
			s.marks = maps.Clone(game.S1MapMines(m))
		}
	} else {
		if minesMoved {
			cur := game.S1MapMines(m)
			var touched [][2]int
			for k := range cur {
				if !s.marks[k] {
					touched = append(touched, k)
				}
			}
			for k := range s.marks {
				if !cur[k] {
					touched = append(touched, k)
				}
			}
			sort.Slice(touched, func(a, b int) bool {
				if touched[a][1] != touched[b][1] {
					return touched[a][1] < touched[b][1]
				}
				return touched[a][0] < touched[b][0]
			})
			for _, k := range touched {
				recheckCell(k[0], k[1], true)
			}
			s.marks = maps.Clone(cur)
		}
		scanPresent := roofMoved || (checkAccess && (gridMoved || homeMoved))
		if !scanPresent && reserveMoved && res != nil {
			var tiles [][2]int
			if res.ChangedSince(s.reserveVer, func(target entity.EntityID, x, y int) bool {
				if target == 0 {
					tiles = append(tiles, [2]int{x, y})
				}
				return false
			}) {
				scanPresent = true
			} else {
				for _, k := range tiles {
					if k[0] >= 0 && k[1] >= 0 && k[0] < w && k[1] < h && s.cells[k[1]*w+k[0]].present {
						recheckCell(k[0], k[1], false)
					}
				}
			}
		}
		if scanPresent {
			for _, id := range s.ids {
				i := int(id - 1)
				recheckCell(i%w, i/w, false)
			}
		}
	}

	s.structVer = structVer
	s.fogVer = fogVer
	s.roofVer = roofVer
	if roofMoved {
		if len(s.lastRoofs) == len(curRoofs) {
			copy(s.lastRoofs, curRoofs)
		} else {
			s.lastRoofs = slices.Clone(curRoofs)
		}
	}
	s.minesVer = minesVer
	s.gridVer = gridVer
	s.reserveVer = reserveVer
}

type pathsMiningRows struct {
	s           *pathsMiningSource
	pick        *pathsMiningPick
	asked       modapi.FamilyMask
	marks       [][2]int
	marksLoaded bool
	home        *haulread.HomeReachCache
}

func (r *pathsMiningRows) allIDs() []uint64 {
	if r.s.cells != nil {
		return r.s.ids
	}
	m := r.s.at.M
	gr := game.S1MapGrid(m)
	w, h := gr.Width(), gr.Height()
	var ids []uint64
	for i := range w * h {
		if nativeResourceMiningPresent(m, i%w, i/w) {
			ids = append(ids, uint64(i+1))
		}
	}
	return ids
}

func (r *pathsMiningRows) Next(after uint64) (uint64, bool) {
	if after == nativeResourceAuxID {
		return 0, false
	}
	if r.asked&nativeResourceMineRows != 0 {
		ids := r.allIDs()
		if r.pick == nil {
			i, found := slices.BinarySearch(ids, after)
			if found {
				i++
			}
			if i < len(ids) {
				return ids[i], true
			}
		} else {
			m := r.s.at.M
			gr := game.S1MapGrid(m)
			w, h := gr.Width(), gr.Height()
			var next uint64
			if after < uint64(w)*uint64(h) {
				y, x := int(after)/w, int(after)%w
				if firstY := max(0, r.pick.y-r.pick.radius); y < firstY {
					y, x = firstY, 0
				}
				for ; y <= min(h-1, r.pick.y+r.pick.radius); y, x = y+1, 0 {
					dy := y - r.pick.y
					span := r.pick.radius - max(dy, -dy)
					left, right := max(0, r.pick.x-span), min(w-1, r.pick.x+span)
					x = max(x, left)
					if x <= right {
						lo, hi := uint64(y*w+x)+1, uint64(y*w+right)+1
						at, _ := slices.BinarySearch(ids, lo)
						if at < len(ids) && ids[at] <= hi {
							next = ids[at]
							break
						}
					}
				}
			}
			if !r.marksLoaded {
				r.marks = game.S1MineList(r.s.at.G)
				r.marksLoaded = true
			}
			at := sort.Search(len(r.marks), func(i int) bool {
				p := r.marks[i]
				return uint64(p[1]*w+p[0])+1 > after
			})
			if at < len(r.marks) {
				p := r.marks[at]
				id := uint64(p[1]*w+p[0]) + 1
				if next == 0 || id < next {
					next = id
				}
			}
			if next != 0 {
				return next, true
			}
		}
	}
	if r.asked&nativeResourceMineAux != 0 {
		return nativeResourceAuxID, true
	}
	return 0, false
}

func (r *pathsMiningRows) Families(id uint64, asked modapi.FamilyMask) modapi.FamilyMask {
	return nativeObservationResourceDomainRowMask(nativeResourceMiningFacet, id, asked)
}

func (r *pathsMiningRows) Read(id uint64, families modapi.FamilyMask) (map[string]any, bool) {
	if id != nativeResourceAuxID && families&nativeResourceMineAccess != 0 && r.home == nil {
		r.home = r.s.at.Share(pathsHomeKey{}, func() any {
			return miningHomeBFS(r.s.at.G)
		}).(*haulread.HomeReachCache)
	}
	return pathsMiningSiteFields(r.s.at.G, r.s.at.M, id, families, r.home)
}

// --- Facet 101: PawnOpinions ---

func pawnOpinionsGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetPawnOpinions},
		Open: func(at observe.Site, _ []*observe.Log) []observe.Source {
			return []observe.Source{current(func(selector []byte, asked modapi.FamilyMask) observe.Scope {
				q, full := nativeObservationDirect(at.M, modapi.ObservationFacetPawnOpinions, selector)
				if q == nil {
					return observe.Scope{}
				}
				return observe.Scope{
					Full: full,
					Rows: picked{
						n: len(q.pairs),
						read: func(i int, families modapi.FamilyMask) (map[string]any, bool) {
							p := q.pairs[i]
							fields, ok := observationPawnOpinionFields(at.G, at.M, behavior.PawnOpinionPair{Pawn: p.Pawn, Other: p.Target}, families)
							if !ok {
								return map[string]any{}, true
							}
							return fields, true
						},
					},
				}
			})}
		},
	}
}

// --- Facets 102 & 108: PawnPaths and ProspectivePawnPaths ---

func pawnPathsGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetPawnPaths},
		Open: func(at observe.Site, _ []*observe.Log) []observe.Source {
			return []observe.Source{current(func(selector []byte, asked modapi.FamilyMask) observe.Scope {
				return pathsDirectScope(at, modapi.ObservationFacetPawnPaths, selector)
			})}
		},
	}
}

func prospectivePawnPathsGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetProspectivePawnPaths},
		Open: func(at observe.Site, _ []*observe.Log) []observe.Source {
			return []observe.Source{current(func(selector []byte, asked modapi.FamilyMask) observe.Scope {
				return pathsDirectScope(at, modapi.ObservationFacetProspectivePawnPaths, selector)
			})}
		},
	}
}

func pathsDirectScope(at observe.Site, facet modapi.FacetID, selector []byte) observe.Scope {
	q, full := nativeObservationDirect(at.M, facet, selector)
	if q == nil {
		return observe.Scope{}
	}
	selMask := nativeObservationFamily(facet, "Pawn")
	routeMask := nativeObservationFamily(facet, "Path")
	roomMask := nativeObservationFamily(facet, "DestinationRoomKnown")
	guardMask := nativeObservationFamily(facet, "GuardClearance")
	prospMask := modapi.FamilyMask(0)
	if facet == modapi.ObservationFacetProspectivePawnPaths {
		prospMask = nativeObservationFamily(facet, "ProspectiveReach")
	}
	return observe.Scope{
		Full: full,
		Rows: picked{
			n: len(q.paths),
			read: func(i int, families modapi.FamilyMask) (map[string]any, bool) {
				req := q.paths[i]
				reach := 0
				if prospMask != 0 && families&prospMask != 0 {
					reach = q.reach
				}
				rows, ok := behaviorPawnPaths(at.G, q.paths[i:i+1], reach, false, families&roomMask != 0, families&guardMask != 0)
				if !ok || len(rows) != 1 {
					return nil, false
				}
				r := rows[0]
				if r.Pawn != req.Pawn || r.Destination != req.Destination {
					return nil, false
				}
				fields := make(map[string]any)
				if families&selMask != 0 {
					fields["Pawn"], fields["From"], fields["Destination"] = r.Pawn, r.From, r.Destination
				}
				if families&routeMask != 0 {
					fields["Known"], fields["Found"], fields["Path"] = r.Known, r.Found, r.Path
				}
				if families&roomMask != 0 {
					fields["DestinationRoomKnown"], fields["DestinationRoom"], fields["DestinationRoomWalkable"] = r.DestinationRoomKnown, r.DestinationRoom, r.DestinationRoomWalkable
				}
				if families&guardMask != 0 {
					fields["GuardClearance"] = r.GuardClearance
				}
				if prospMask != 0 && families&prospMask != 0 {
					fields["ProspectiveReach"], fields["ProspectiveClearance"] = r.ProspectiveReach, r.ProspectiveClearance
				}
				return fields, true
			},
		},
	}
}

// --- Facet 109: ExitAccess ---

func exitAccessGroup() observe.Group {
	return observe.Group{
		Facets: []modapi.FacetID{modapi.ObservationFacetExitAccess},
		Open: func(at observe.Site, _ []*observe.Log) []observe.Source {
			return []observe.Source{current(func(selector []byte, asked modapi.FamilyMask) observe.Scope {
				q := decodeNativeFacilityProbe(at.M, modapi.ObservationFacetExitAccess, selector)
				if q == nil {
					return observe.Scope{}
				}
				full := nativeObsExitSelection | nativeObsExitRoute | nativeObsExitObstruction
				return observe.Scope{
					Full:  full,
					Delta: nativeObsExitSelection,
					Rows: picked{
						n: len(q.exit.Requests),
						read: func(i int, families modapi.FamilyMask) (map[string]any, bool) {
							r := q.exit.Requests[i]
							fields := make(map[string]any)
							if families&nativeObsExitSelection != 0 {
								fields["Pawn"], fields["Destination"], fields["BlockIDs"] = r.Pawn, r.Destination, slices.Clone(q.exit.BlockIDs)
							}
							if families&(nativeObsExitRoute|nativeObsExitObstruction) != 0 {
								rows, ok := BehaviorExitAccess(at.G, behavior.ExitAccessSelection{
									Requests: q.exit.Requests[i : i+1],
									BlockIDs: q.exit.BlockIDs,
								})
								if !ok || len(rows) != 1 {
									return nil, false
								}
								w := rows[0]
								if w.Pawn != r.Pawn || w.Destination != r.Destination || !slices.Equal(w.BlockIDs, q.exit.BlockIDs) {
									return nil, false
								}
								if families&nativeObsExitRoute != 0 {
									fields["Known"], fields["InArea"], fields["Reachable"], fields["PathFound"], fields["Path"] = w.Known, w.InArea, w.Reachable, w.PathFound, w.Path
								}
								if families&nativeObsExitObstruction != 0 {
									fields["ObstructionKnown"], fields["ObstructionFound"], fields["Route"], fields["Obstacles"] = w.ObstructionKnown, w.ObstructionFound, w.Route, w.Obstacles
								}
							}
							return fields, true
						},
					},
				}
			})}
		},
	}
}
