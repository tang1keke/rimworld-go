//go:build rgodiag

package diag

import (
	"log/slog"
	"os"
	"strings"
	"sync"
)

var (
	topicsOnce sync.Once
	topicsAll  bool
	topicsSet  map[string]bool
)

// topicOn reads RGO_DIAG_TOPICS once: a comma list of decision topics, or
// "all". Unset means no decision log even in a diagnostic build.
func topicOn(topic string) bool {
	topicsOnce.Do(func() {
		topicsSet = map[string]bool{}
		for _, t := range strings.Split(os.Getenv("RGO_DIAG_TOPICS"), ",") {
			if t = strings.TrimSpace(t); t == "all" {
				topicsAll = true
			} else if t != "" {
				topicsSet[t] = true
			}
		}
	})
	return topicsAll || topicsSet[topic]
}

// Decide writes one structured decision record (why an owner chose, skipped
// or blocked something) to the process slog handler under its topic.
func Decide(topic, msg string, attrs ...any) {
	if !topicOn(topic) {
		return
	}
	slog.Default().Info(msg, append([]any{"diag", topic}, attrs...)...)
}
