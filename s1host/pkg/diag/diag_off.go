//go:build !rgodiag

package diag

import (
	"context"
	"io"
	"time"
)

const Enabled = false

func Region(_ context.Context, _ string) func() { return func() {} }
func Add(_ Counter, _ uint64)                   {}
func Event(_ string, _ ...any)                  {}
func SnapshotCounters() map[string]uint64       { return nil }

// Recorder has no state in an ordinary build.
type Recorder struct{}

func StartRecorder(_ RecorderConfig) (*Recorder, error) { return nil, nil }
func (*Recorder) Stop()                                 {}
func (*Recorder) SnapshotIfOverBudget(_ time.Duration, _ func() (io.WriteCloser, error)) (bool, error) {
	return false, nil
}

func Decide(_, _ string, _ ...any) {}
