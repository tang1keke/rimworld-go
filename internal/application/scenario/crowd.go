// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scenario

import (
	"fmt"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/terrain"
)

// Crowd is the idle load BuildCrowded adds outside the colony site: forbidden
// stacks nobody hauls and wild plants nobody tends (AC-4: a tick must cost
// the same however many idle entities the map holds).
type Crowd struct{ Stacks, Plants int }

// crowdKinds are the plain resource kinds the crowd cycles through: never a
// book or apparel (they keep side indexes) and nothing that spoils.
var crowdKinds = [...]item.Kind{item.Wood, item.GraniteBlocks, item.Steel, item.Leather, item.Cloth}

// crowdQty is the fixed quantity of every crowd stack.
const crowdQty = 10

// BuildCrowded is Build plus the crowd, deterministic for its arguments:
//
//   - crowd.Stacks single stacks, one per walkable dry cell outside the
//     colony site, in row-major (y, x) order from (0, 0), kinds cycling
//     through a fixed list. One DesignateForbid per contiguous run of them
//     is queued (applied on the first tick), so haulers ignore them;
//   - crowd.Plants wild berry bushes on the cells of the same scan that hold
//     no plant yet.
//
// The stacks count toward Counts.Stacks. A negative count, or a map with too
// few free cells, is an error naming the shortfall. Crowd{} equals Build.
func BuildCrowded(seed uint64, w, h, colonists int, crowd Crowd) (*game.Game, Counts, error) {
	if crowd.Stacks < 0 || crowd.Plants < 0 {
		return nil, Counts{}, fmt.Errorf("crowd: negative count %+v", crowd)
	}
	b, err := build(seed, w, h, colonists)
	if err != nil {
		return nil, Counts{}, err
	}
	if crowd.Stacks == 0 && crowd.Plants == 0 {
		return b.g, b.n, nil
	}
	free := b.freeCells()
	if err := b.crowdStacks(free, crowd.Stacks); err != nil {
		return nil, Counts{}, err
	}
	if err := b.crowdPlants(free, crowd.Plants); err != nil {
		return nil, Counts{}, err
	}
	return b.g, b.n, nil
}

// freeCells lists, row-major from (0, 0), the walkable dry cells outside the
// colony site.
func (b *builder) freeCells() []cell {
	wv := b.g.World()
	var out []cell
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			if b.site.contains(x, y) {
				continue
			}
			t := terrain.Type(wv.Terrain[y*wv.TerrainW+x])
			if t.Walkable() && !terrain.IsWater(t) {
				out = append(out, cell{x, y})
			}
		}
	}
	return out
}

func (b *builder) crowdStacks(free []cell, n int) error {
	if n > len(free) {
		return fmt.Errorf("crowd: %d stacks requested, the %dx%d map has room for %d", n, b.w, b.h, len(free))
	}
	var run cell // the last cell of the open forbid run
	start := -1
	flush := func(end cell) {
		if start >= 0 {
			b.g.Enqueue(command.Command{Kind: command.DesignateForbid, X: free[start].x, Y: end.y, X2: end.x, Y2: end.y, Enabled: true})
		}
	}
	for i := 0; i < n; i++ {
		c := free[i]
		if _, err := b.g.SpawnStack(crowdKinds[i%len(crowdKinds)], crowdQty, c.x, c.y); err != nil {
			return fmt.Errorf("crowd: stack %d at (%d,%d): %w", i, c.x, c.y, err)
		}
		b.n.Stacks++
		if start < 0 || c.y != run.y || c.x != run.x+1 {
			flush(run)
			start = i
		}
		run = c
	}
	flush(run)
	return nil
}

func (b *builder) crowdPlants(free []cell, n int) error {
	placed := 0
	for _, c := range free {
		if placed == n {
			break
		}
		if _, err := b.g.SpawnPlant(c.x, c.y); err == nil {
			placed++
		}
	}
	if placed < n {
		return fmt.Errorf("crowd: %d plants requested, only %d fit on the %dx%d map", n, placed, b.w, b.h)
	}
	return nil
}
