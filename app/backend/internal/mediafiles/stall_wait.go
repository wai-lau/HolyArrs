package mediafiles

import (
	"time"
)

// StallReasonPrefix starts the reason of a Download failed for making no
// progress. Such a failure never turns its Release down.
const StallReasonPrefix = "no progress for "

// StallWait is how long a Release waits before it is sent again after n of
// its Downloads in a row failed for no progress: 2 hours after each of the
// first 3 (peers come and go, so a torrent that was briefly empty gets
// another chance the same day), then 7 days, which leaves the title to the
// other Releases and the scheduled search. Zero for none.
func StallWait(n int) time.Duration {
	switch {
	case n <= 0:
		return 0
	case n <= 3:
		return 2 * time.Hour
	}
	return 7 * 24 * time.Hour
}

// Stall is how a Release's Downloads stalled in a row: how many, and when
// the newest of them failed.
type Stall struct {
	Count int
	Last  time.Time
}

// Until is when the Release may be sent again; zero when it need not wait.
func (s Stall) Until() time.Time {
	if s.Count == 0 {
		return time.Time{}
	}
	return s.Last.Add(StallWait(s.Count))
}
