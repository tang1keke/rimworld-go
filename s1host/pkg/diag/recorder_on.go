//go:build rgodiag && !tinygo

package diag

import (
	"errors"
	"io"
	"runtime/trace"
	"sync"
	"time"
)

// Recorder wraps the single standard runtime flight recorder. It retains no
// game state and starts only through an explicit diagnostic harness call.
type Recorder struct {
	mu     sync.Mutex
	fr     *trace.FlightRecorder
	budget time.Duration
}

// StartRecorder starts bounded recent-history capture. It does not create a
// file or stream a trace. Use it instead of a simultaneous trace.Start capture.
func StartRecorder(cfg RecorderConfig) (*Recorder, error) {
	if cfg.MinAge <= 0 || cfg.MaxBytes == 0 || cfg.TickBudget <= 0 {
		return nil, errors.New("diag: recorder requires positive age, byte limit and tick budget")
	}
	if trace.IsEnabled() {
		return nil, errors.New("diag: runtime trace already active")
	}
	fr := trace.NewFlightRecorder(trace.FlightRecorderConfig{
		MinAge:   cfg.MinAge,
		MaxBytes: cfg.MaxBytes,
	})
	if err := fr.Start(); err != nil {
		return nil, err
	}
	return &Recorder{fr: fr, budget: cfg.TickBudget}, nil
}

// Stop ends recording without writing a snapshot. It is safe to call again.
func (r *Recorder) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fr != nil {
		r.fr.Stop()
		r.fr = nil
	}
}

// SnapshotIfOverBudget writes the recent trace only when elapsed strictly
// exceeds the configured tick budget. open is called lazily, so ordinary
// ticks neither open files nor write traces. The recorder closes the writer.
// Capture time is separate from the elapsed tick time supplied by the caller.
func (r *Recorder) SnapshotIfOverBudget(elapsed time.Duration, open func() (io.WriteCloser, error)) (bool, error) {
	if r == nil || elapsed <= r.budget {
		return false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fr == nil {
		return false, nil
	}
	if open == nil {
		return false, errors.New("diag: missing snapshot writer")
	}
	w, err := open()
	if err != nil {
		return false, err
	}
	if w == nil {
		return false, errors.New("diag: nil snapshot writer")
	}
	_, writeErr := r.fr.WriteTo(w)
	err = errors.Join(writeErr, w.Close())
	return err == nil, err
}
