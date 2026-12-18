// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package spatial

import (
	"rimworld-go/internal/domain/sim/entity"
	"slices"
)

// PartnerExtras stores only the second and subsequent occupants of a cell.
// Both promotion and removal visit one cell, never all stacked creatures.
type PartnerExtras struct {
	cells    map[int][]entity.EntityID
	location map[entity.EntityID]int
	active   []int
}

func (p *PartnerExtras) Reset() {
	for _, cell := range p.active {
		p.cells[cell] = p.cells[cell][:0]
	}
	p.active = p.active[:0]
	clear(p.location)
}

func (p *PartnerExtras) Add(cell int, id entity.EntityID) {
	if p.cells == nil {
		p.cells = make(map[int][]entity.EntityID)
		p.location = make(map[entity.EntityID]int)
	}
	if len(p.cells[cell]) == 0 {
		p.active = append(p.active, cell)
	}
	p.cells[cell] = append(p.cells[cell], id)
	p.location[id] = cell
}

// On returns a read-only view, valid until the next update of this cell.
func (p *PartnerExtras) On(cell int) []entity.EntityID { return p.cells[cell] }

func (p *PartnerExtras) Drop(id entity.EntityID) (int, bool) {
	cell, ok := p.location[id]
	if !ok {
		return 0, false
	}
	ids := p.cells[cell]
	i := slices.Index(ids, id)
	p.cells[cell] = slices.Delete(ids, i, i+1)
	delete(p.location, id)
	return cell, true
}

func (p *PartnerExtras) Promote(cell int) entity.EntityID {
	ids := p.cells[cell]
	if len(ids) == 0 {
		return 0
	}
	id := slices.Min(ids)
	p.Drop(id)
	return id
}
