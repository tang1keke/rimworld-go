package wasm

import (
	"fmt"
	"testing"

	"rimworld-go/api/internal/scripting"
)

// This isolates the single clone handed from Host to an out-of-thread
// worker/checkpoint. It does NOT include Native 100-pawn query, guest
// JSON/CBOR, Go Brain, Native physics, journal duplication, or WASM VM heap.
// Sizes: actual W7 original 2-pawn=204035B; W7 100pawn max=271333B;
// W0 2026-11-22 real selected two-founder output=380425B.
var w15CloneSink []byte

func BenchmarkW15ExternalHostWorkerPayloadClone(b *testing.B) {
	for _, n := range []int{204035, 271333, 380425, 1 << 20} {
		b.Run(fmt.Sprintf("%dB", n), func(b *testing.B) {
			original := scripting.ExternalRequest{OutboundBytes: w15Payload(n)}
			b.SetBytes(int64(n))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copy := cloneExternalRequest(original)
				w15CloneSink = copy.OutboundBytes
			}
		})
	}
}
