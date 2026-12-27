// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package event

import "testing"

func TestSemanticEventsShareTheSingleSequencedQueue(t *testing.T) {
	q := Queue{Clock: func() uint64 { return 123 }}
	q.JobCompleted(JobCompleted{PawnID: 1, Job: "mine", TargetID: 7})
	q.JobFailed(JobFailed{PawnID: 2, Job: "haul", FailReason: "unreachable"})
	q.PawnDied(PawnDied{PawnID: 3, Cause: "injury", KillerID: 9})
	q.IncidentStarted(IncidentStarted{ID: "eclipse"})
	q.NewDay(NewDay{CalendarDate: CalendarDate{Day: 1}})
	q.NewQuadrum(NewQuadrum{CalendarDate: CalendarDate{Quadrum: 1}})
	q.NewYear(NewYear{CalendarDate: CalendarDate{Year: 1}})
	q.IncidentResolved(IncidentResolved{ID: "eclipse"})
	want := []Kind{KindJobCompleted, KindJobFailed, KindPawnDied, KindIncidentStarted,
		KindNewDay, KindNewQuadrum, KindNewYear, KindIncidentResolved}
	var got []Kind
	q.Each(func(e Event) {
		got = append(got, e.Kind())
		if m := e.Meta(); m.Sequence != uint64(len(got)) || m.Tick != 123 {
			t.Fatalf("event %s had meta %+v at position %d", e.Kind(), m, len(got))
		}
	})
	if len(got) != len(want) {
		t.Fatalf("received %v, want %v", got, want)
	}
	for i, kind := range got {
		if kind != want[i] {
			t.Fatalf("position %d: %s, want %s", i, kind, want[i])
		}
	}
	q.Reset()
	q.Want = func(k Kind) bool { return k == KindJobFailed }
	q.JobCompleted(JobCompleted{PawnID: 1})
	q.JobFailed(JobFailed{PawnID: 2})
	q.Each(func(e Event) {
		if e.Kind() != KindJobFailed || e.Meta().Sequence != 1 {
			t.Fatalf("unwanted kind allocated a sequence: %v", e)
		}
	})
	if q.Len() != 1 {
		t.Fatalf("unwanted event was kept: length %d", q.Len())
	}
}
