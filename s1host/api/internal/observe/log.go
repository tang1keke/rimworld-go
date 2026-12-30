// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package observe

import (
	"math/bits"
	"slices"

	"rimworld-go/pkg/event"
	"rimworld-go/pkg/modapi"
)

// history is how many writes the log of a facet keeps.
const history = 4096

type write struct {
	revision, id uint64
	families     modapi.FamilyMask
	gone         bool
}

// Log is which rows of a facet changed, in order. It holds no values.
type Log struct {
	t     *tracker
	facet modapi.FacetID
	// tell are the families whose changes are announced to the providers.
	tell modapi.FamilyMask
	rows []write // a ring from head on once it is full
	head int
	// Per family, the last revision written and the last one that no longer
	// has all its rows in the ring.
	latest, lost [64]uint64
}

// Selection is another log of the same facet, for a selection. Only its own
// readers hear of what is written to it.
func (l *Log) Selection() *Log { return &Log{t: l.t, facet: l.facet} }

// Mark records that families of row id changed.
func (l *Log) Mark(id uint64, families modapi.FamilyMask) {
	l.add(id, families, false)
	l.notify(id, families)
}

// MarkAnnounced is Mark for a change that Announce already told.
func (l *Log) MarkAnnounced(id uint64, families modapi.FamilyMask) { l.add(id, families, false) }

// Remove records that row id is gone, with the families it had.
func (l *Log) Remove(id uint64, families modapi.FamilyMask) {
	l.add(id, families, true)
	l.notify(id, families)
}

// Lose gives up the history of families whose changed rows cannot be named.
func (l *Log) Lose(families modapi.FamilyMask) {
	if families == 0 {
		return
	}
	l.t.revision++
	for m := uint64(families); m != 0; m &= m - 1 {
		i := bits.TrailingZeros64(m)
		l.latest[i], l.lost[i] = l.t.revision, l.t.revision
	}
	l.notify(0, families)
}

// Announce tells the providers that some rows of families changed; the next
// Refresh finds out which.
func (l *Log) Announce(families modapi.FamilyMask) { l.notify(0, families) }

func (l *Log) notify(id uint64, families modapi.FamilyMask) {
	if families &= l.tell; families != 0 && l.t.engine.queue != nil {
		l.t.engine.queue.ObservationWrite(l.t.site.ID, event.ObservationChange{Facet: l.facet, ID: id, Families: uint64(families)})
	}
}

func (l *Log) add(id uint64, families modapi.FamilyMask, gone bool) {
	if families == 0 {
		return
	}
	l.t.revision++
	w := write{l.t.revision, id, families, gone}
	for m := uint64(families); m != 0; m &= m - 1 {
		l.latest[bits.TrailingZeros64(m)] = w.revision
	}
	if len(l.rows) < history {
		l.rows = append(l.rows, w)
		return
	}
	old := l.rows[l.head]
	for m := uint64(old.families); m != 0; m &= m - 1 {
		i := bits.TrailingZeros64(m)
		l.lost[i] = max(l.lost[i], old.revision)
	}
	l.rows[l.head] = w
	l.head = (l.head + 1) % len(l.rows)
}

func newest(of *[64]uint64, families modapi.FamilyMask) (rev uint64) {
	for m := uint64(families); m != 0; m &= m - 1 {
		rev = max(rev, of[bits.TrailingZeros64(m)])
	}
	return rev
}

func (l *Log) at(i int) write { return l.rows[(l.head+i)%len(l.rows)] }

// after is the place of the first write later than rev.
func (l *Log) after(rev uint64) int {
	lo, hi := 0, len(l.rows)
	for lo < hi {
		if mid := (lo + hi) / 2; l.at(mid).revision <= rev {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// changed is one entry per changed row, base < revision <= target, at its last
// write in that window. A row that went and came back has one entry for each
// life. Entries up to done were delivered by earlier pages and are left out;
// what happens after target never moves an entry.
func (l *Log) changed(base, done, target uint64, families modapi.FamilyMask, has func(uint64) bool) []write {
	if families == 0 || done >= target {
		return nil
	}
	var out []write
	last := make(map[uint64]int)
	for i := l.after(target) - 1; i >= 0; i-- {
		w := l.at(i)
		if w.revision <= base {
			break
		}
		if w.families &= families; w.families == 0 || has != nil && !has(w.id) {
			continue
		}
		if j, ok := last[w.id]; ok {
			if !w.gone || out[j].gone {
				out[j].families |= w.families
				continue
			}
			// An earlier life. If its end was delivered, it takes no more writes.
			delete(last, w.id)
		}
		if w.revision <= done {
			continue
		}
		last[w.id] = len(out)
		out = append(out, w)
	}
	slices.Reverse(out)
	return out
}

// pending reports a write later than rev that the scope would show.
func (l *Log) pending(rev uint64, families modapi.FamilyMask, has func(uint64) bool) bool {
	if newest(&l.latest, families) <= rev {
		return false
	}
	if has == nil {
		return true
	}
	for i := l.after(rev); i < len(l.rows); i++ {
		if w := l.at(i); w.families&families != 0 && has(w.id) {
			return true
		}
	}
	return false
}
