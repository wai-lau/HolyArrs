package metadata

import (
	"testing"
	"time"
)

// A connection left quiet for long can be dead without either end knowing, so
// the pool to outside sources must let go of it well before a minute.
func TestSourceConnectionsAreNotKeptIdle(t *testing.T) {
	for _, standIn := range []bool{false, true} {
		if got := publicTransport(standIn).IdleConnTimeout; got <= 0 || got > 15*time.Second {
			t.Errorf("standIn %v: idle connections are kept for %v, want at most 15s", standIn, got)
		}
	}
}
