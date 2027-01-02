package downloads

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// The next episodes of a pack start a torrent only when qBittorrent can be
// shown to have stopped it at its share limits. Any other stopped torrent
// stays stopped, with a History line that says to start it, and one still
// seeding is left as it is.
func TestWidenStartsATorrentStoppedAtItsSeedingLimit(t *testing.T) {
	off := map[string]any{"max_ratio_enabled": false, "max_ratio": -1, "max_seeding_time_enabled": false, "max_seeding_time": -1,
		"max_inactive_seeding_time_enabled": false, "max_inactive_seeding_time": -1}
	with := func(base map[string]any, kv ...any) map[string]any {
		out := maps.Clone(base)
		for i := 0; i < len(kv); i += 2 {
			out[kv[i].(string)] = kv[i+1]
		}
		return out
	}
	seedHour := with(off, "max_seeding_time_enabled", true, "max_seeding_time", 60)
	const started, waits, failed = "Started the torrent again", "The torrent is stopped", "Could not start the torrent again"
	for _, c := range []struct {
		name       string
		state      string
		ratio      float64
		ratioLimit float64
		seeded     int64
		own        map[string]any // more of the torrent's fields
		prefs      map[string]any
		startFails int
		noStart    bool
		steps      []string // after "prio 2=1"
		event      string   // the History line's start; "" for none
	}{
		{"its own ratio", "stoppedUP", 2, 1, 0, nil, off, 0, false, []string{"start " + hash}, started},
		{"qBittorrent's seeding time", "stoppedUP", 0.2, -2, 2 * 3600, nil, seedHour, 0, false, []string{"start " + hash}, started},
		{"qBittorrent 4", "pausedUP", 2, 1, 0, nil, off, 0, true, []string{"resume " + hash}, started},
		{"stopped by a person", "stoppedUP", 0.2, 1, 600, nil, seedHour, 0, false, nil, waits},
		{"limits not known", "stoppedUP", 2, -2, 2 * 3600, nil, nil, 0, false, nil, waits},
		{"still seeding", "stalledUP", 2, 1, 0, nil, off, 0, false, nil, ""},
		// A person stopped it long after its last activity.
		{"only the inactive limit", "stoppedUP", 0.2, -2, 600, map[string]any{"inactive_seeding_time_limit": 60}, off, 0, false, nil, waits},
		{"its own Match all, time short", "stoppedUP", 2, 1, 600, map[string]any{"seeding_time_limit": 600, "share_limits_mode": "MatchAll"},
			off, 0, false, nil, waits},
		{"qBittorrent's Match all, both reached", "stoppedUP", 2, -2, 2 * 3600, nil,
			with(seedHour, "max_ratio_enabled", true, "max_ratio", 1, "share_limits_mode", "MatchAll"), 0, false, []string{"start " + hash}, started},
		{"qBittorrent's Match all and inactive limit", "stoppedUP", 2, -2, 2 * 3600, nil,
			with(seedHour, "max_ratio_enabled", true, "max_ratio", 1, "share_limits_mode", "MatchAll", "max_inactive_seeding_time_enabled", true,
				"max_inactive_seeding_time", 60), 0, false, nil, waits},
		{"its own super seeding", "stoppedUP", 2, 1, 0, map[string]any{"share_limit_action": "EnableSuperSeeding"}, off, 0, false, nil, waits},
		{"its own Stop", "stoppedUP", 2, 1, 0, map[string]any{"share_limit_action": "Stop"}, off, 0, false, []string{"start " + hash}, started},
		{"qBittorrent's minimum seed count", "stoppedUP", 2, 1, 0, nil, with(off, "min_seed_count_enabled", true, "min_seed_count", 5),
			0, false, nil, waits},
		{"qBittorrent removes at its limit", "stoppedUP", 2, -2, 0, nil, with(off, "max_ratio_enabled", true, "max_ratio", 1, "max_ratio_act", 1),
			0, false, nil, waits},
		{"the start fails once", "stoppedUP", 2, 1, 0, nil, off, 1, false, []string{"start! " + hash, "start " + hash}, started},
		{"the start fails twice", "stoppedUP", 2, 1, 0, nil, off, 2, false, []string{"start! " + hash, "start! " + hash}, failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, m, slots := packWindowWorld(t, true)
			ctx := context.Background()
			id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			finishWindow(t, w, id, slots[:2])
			tor := map[string]any{"name": "Lab.Show.S01.1080p", "category": "holyarrs", "state": c.state, "progress": 1,
				"save_path": "/data/downloads/complete", "size": 2000, "ratio": c.ratio, "ratio_limit": c.ratioLimit,
				"seeding_time_limit": -2, "inactive_seeding_time_limit": -2, "seeding_time": c.seeded, "last_activity": 1}
			maps.Copy(tor, c.own)
			w.fake.set(hash, tor)
			w.fake.prefs, w.fake.startFails, w.fake.noStart = c.prefs, c.startFails, c.noStart
			w.fake.steps = nil
			before := countEvents(t, w, "download_changed", id)
			if n, err := m.Widen(ctx, id, 1, domain.System); err != nil || n != 1 {
				t.Fatalf("widen %d %v", n, err)
			}
			if want := append([]string{"prio 2=1"}, c.steps...); !slices.Equal(w.fake.steps, want) {
				t.Fatalf("steps %v, want %v", w.fake.steps, want)
			}
			got := countEvents(t, w, "download_changed", id) - before
			if c.event == "" {
				if got != 0 {
					t.Fatalf("%d History lines, want none", got)
				}
				return
			}
			if line := lastSummary(t, w, "download_changed", id); got != 1 || !strings.HasPrefix(line, c.event) {
				t.Fatalf("%d History lines, the last %q, want one that starts %q", got, line, c.event)
			}
		})
	}
}
