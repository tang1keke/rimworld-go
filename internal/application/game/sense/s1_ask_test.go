// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package sense

import "testing"

// TestS1CanStrollFindsTheOnlyCell: Pick may miss the one cell that is left,
// the question does not; and it draws nothing from the world's stream.
func TestS1CanStrollFindsTheOnlyCell(t *testing.T) {
	w := &wanderWorld{px: 10, py: 10, roofX: 100, rude: map[[2]int]bool{}}
	for x := range 40 {
		for y := range 40 {
			w.rude[[2]int{x, y}] = true
		}
	}
	if S1CanStroll(w.wander(wanderOn), 1) {
		t.Fatal("a stroll with nowhere to go")
	}
	delete(w.rude, [2]int{12, 9})
	if !S1CanStroll(w.wander(wanderOn), 1) {
		t.Fatal("the free cell was not found")
	}
	if w.draws != 0 || len(w.started) != 0 {
		t.Fatalf("the question drew %d numbers and started %v", w.draws, w.started)
	}
	for range 5000 {
		if w.wander(wanderOn).Pick(1, 50) {
			if j := w.started[0]; j.TX != 12 || j.TY != 9 {
				t.Fatalf("it strolls to %d, %d", j.TX, j.TY)
			}
			return
		}
	}
	t.Fatal("the core never goes there")
}
