// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package recreate

import (
	"math/rand/v2"
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/pawn/recreation"
	"rimworld-go/internal/domain/sim/entity"
)

// TestS1ChoicesStartWithWhereSeekGoes asks and then lets the pawn go.
func TestS1ChoicesStartWithWhereSeekGoes(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(9, 10))
	kinds := []construction.Kind{construction.HorseshoePin, construction.ChessTable, construction.BilliardsTable, construction.TubeTV, construction.Telescope}
	went := 0
	for range 200 {
		f := newFake()
		for i := range 4 {
			f.add(entity.EntityID(10+i), construction.Building{Kind: kinds[r.IntN(len(kinds))], X: 8 + 8*i, Y: 10, Forbidden: r.IntN(5) == 0})
			f.powered[entity.EntityID(10+i)] = r.IntN(2) == 0
		}
		f.sky = r.IntN(2) * 1000
		f.pawn(1, 5+r.IntN(30), 16, 0)
		s := New(f)
		p := s.s.Pawns[1]
		p.Tol.At = f.now
		for k := range p.Tol.Milli {
			p.Tol.Milli[k] = int32(r.IntN(70)) * recreation.Full * 10 / 10
		}
		s.s.Pawns[1] = p
		jobs := S1Choices(View{h: f, s: s}, 1)
		if f.jobs[1].Kind != job.None || s.s.Pawns[1] != p {
			t.Fatal("the question changed something")
		}
		if s.Seek(1, 1) != (len(jobs) > 0) {
			t.Fatalf("%d choices, the core did otherwise", len(jobs))
		}
		if len(jobs) > 0 {
			went++
			if j := f.jobs[1]; j.Dest != jobs[0].Dest || j.Kind != jobs[0].Kind || j.TX != jobs[0].TX || j.TY != jobs[0].TY {
				t.Fatalf("said %+v, it does %+v", jobs[0], j)
			}
		}
	}
	if went < 50 {
		t.Fatalf("only %d went", went)
	}
}
