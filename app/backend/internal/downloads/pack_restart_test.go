package downloads

import (
	"context"
	"slices"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The next episodes of a pack start when qBittorrent stopped the torrent at a
// share limit after the earlier ones, and a torrent stopped short of them
// stays stopped: a person stopped it.
func TestWidenStartsATorrentStoppedAtItsSeedingLimit(t *testing.T) {
	off := map[string]any{"max_ratio_enabled": false, "max_ratio": -1, "max_seeding_time_enabled": false, "max_seeding_time": -1,
		"max_inactive_seeding_time_enabled": false, "max_inactive_seeding_time": -1}
	seedHour := map[string]any{"max_ratio_enabled": false, "max_ratio": -1, "max_seeding_time_enabled": true, "max_seeding_time": 60,
		"max_inactive_seeding_time_enabled": false, "max_inactive_seeding_time": -1}
	for _, c := range []struct {
		name       string
		state      string
		ratio      float64
		ratioLimit float64
		seeded     int64
		prefs      map[string]any
		wantStart  bool
	}{
		{"its own ratio", "stoppedUP", 2, 1, 0, off, true},
		{"qBittorrent's seeding time", "stoppedUP", 0.2, -2, 2 * 3600, seedHour, true},
		{"qBittorrent 4 pauses", "pausedUP", 2, 1, 0, off, true},
		{"stopped by a person", "stoppedUP", 0.2, 1, 600, seedHour, false},
		{"limits not known", "stoppedUP", 2, -2, 2 * 3600, nil, false},
		{"still seeding", "stalledUP", 2, 1, 0, off, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m, slots := packWindowWorld(t, true)
			ctx := context.Background()
			id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			finishWindow(t, w, id, slots[:2])
			w.fake.set(hash, map[string]any{"name": "Lab.Show.S01.1080p", "category": "holyarrs", "state": c.state, "progress": 1,
				"save_path": "/data/downloads/complete", "size": 2000, "ratio": c.ratio, "ratio_limit": c.ratioLimit,
				"seeding_time_limit": -2, "inactive_seeding_time_limit": -2, "seeding_time": c.seeded, "last_activity": 1})
			w.fake.prefs = c.prefs
			w.fake.steps = nil
			if n, err := m.Widen(ctx, id, 1, domain.System); err != nil || n != 1 {
				t.Fatalf("widen %d %v", n, err)
			}
			want := []string{"prio 2=1"}
			if c.wantStart {
				want = append(want, "start "+hash)
			}
			if !slices.Equal(w.fake.steps, want) {
				t.Fatalf("steps %v, want %v", w.fake.steps, want)
			}
		})
	}
}
