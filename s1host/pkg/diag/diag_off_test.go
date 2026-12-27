//go:build !rgodiag

package diag_test

import (
	"context"
	"io"
	"testing"
	"time"

	"rimworld-go/pkg/diag"
)

func TestDisabled(t *testing.T) {
	if diag.Enabled {
		t.Fatal("diagnostics enabled without build tag")
	}
	diag.Region(context.Background(), diag.RegionNativeSample)()
	diag.Add(diag.CounterReads, 1)
	diag.Event("disabled", "tick", 1)
	if got := diag.SnapshotCounters(); got != nil {
		t.Fatalf("disabled counters: %v", got)
	}
	r, err := diag.StartRecorder(diag.RecorderConfig{})
	if r != nil || err != nil {
		t.Fatalf("disabled recorder: %v, %v", r, err)
	}
	written, err := r.SnapshotIfOverBudget(time.Hour, func() (io.WriteCloser, error) {
		t.Fatal("disabled recorder opened a writer")
		return nil, nil
	})
	if written || err != nil {
		t.Fatalf("disabled capture: %v, %v", written, err)
	}
	r.Stop()
}
