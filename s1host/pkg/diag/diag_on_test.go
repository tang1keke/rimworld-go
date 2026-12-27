//go:build rgodiag && !tinygo

package diag_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"rimworld-go/pkg/diag"
)

func TestCounters(t *testing.T) {
	if !diag.Enabled {
		t.Fatal("rgodiag did not enable diagnostics")
	}
	before := diag.SnapshotCounters()
	keys := []string{"rows", "bytes", "reads", "discarded_reads", "skipped_windows", "recur_fires", "guest_wall_ns", "guest_fuel"}
	if len(before) != len(keys) {
		t.Fatalf("counter catalog: %v", before)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range keys {
				diag.Add(diag.Counter(c), uint64(c+1))
			}
		}()
	}
	wg.Wait()
	after := diag.SnapshotCounters()
	for i, key := range keys {
		got, ok := after[key]
		if !ok || got-before[key] != uint64(4*(i+1)) {
			t.Fatalf("counter %s: before %d, after %d", key, before[key], got)
		}
	}
	after["reads"] = 0
	if got := diag.SnapshotCounters()["reads"]; got != before["reads"]+12 {
		t.Fatalf("snapshot was not detached: %d", got)
	}
}

type captureWriter struct {
	bytes.Buffer
	closed bool
}

func (w *captureWriter) Close() error {
	w.closed = true
	return nil
}

func TestRecorderBudget(t *testing.T) {
	if _, err := diag.StartRecorder(diag.RecorderConfig{}); err == nil {
		t.Fatal("accepted an unbounded recorder configuration")
	}
	cfg := diag.RecorderConfig{
		MinAge:     time.Second,
		MaxBytes:   2 << 20,
		TickBudget: 10 * time.Millisecond,
	}
	r, err := diag.StartRecorder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	if _, err := diag.StartRecorder(cfg); err == nil {
		t.Fatal("started a second recorder")
	}
	end := diag.Region(context.Background(), diag.RegionNativeSample)
	diag.Event("sample", "rows", 3)
	end()

	open := func() (io.WriteCloser, error) {
		t.Fatal("unexpected writer open")
		return nil, nil
	}
	for _, elapsed := range []time.Duration{0, cfg.TickBudget} {
		if written, err := r.SnapshotIfOverBudget(elapsed, open); written || err != nil {
			t.Fatalf("under-budget snapshot: %v, %v", written, err)
		}
	}
	var w captureWriter
	opens := 0
	written, err := r.SnapshotIfOverBudget(cfg.TickBudget+1, func() (io.WriteCloser, error) {
		opens++
		return &w, nil
	})
	if err != nil || !written || opens != 1 || !w.closed || w.Len() == 0 {
		t.Fatalf("snapshot: written=%v err=%v opens=%d closed=%v bytes=%d", written, err, opens, w.closed, w.Len())
	}
	want := errors.New("writer unavailable")
	if written, err := r.SnapshotIfOverBudget(cfg.TickBudget+1, func() (io.WriteCloser, error) {
		return nil, want
	}); written || !errors.Is(err, want) {
		t.Fatalf("writer error: %v, %v", written, err)
	}
	r.Stop()
	r.Stop()
	if written, err := r.SnapshotIfOverBudget(time.Hour, open); written || err != nil {
		t.Fatalf("stopped recorder: %v, %v", written, err)
	}
}
