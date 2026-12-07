package downloads

import (
	"context"
	"slices"
	"testing"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// earlyWorld is the lab pack as a plain torrent of four episodes that
// qBittorrent runs by itself: every Slot waits for it, no files are chosen.
func earlyWorld(t *testing.T) (*world, *Manager, int64, *[]int64) {
	t.Helper()
	w, m, slots := packWindowWorld(t, true)
	ctx := context.Background()
	id, err := m.Grab(ctx, w.slotID, w.relID, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, "UPDATE downloads SET state = 'downloading', pack_files = NULL, slot_ids = ?, files_seen = '[{\"name\":\"x\",\"size\":1}]' WHERE id = ?", jsonIDs(slots), id)
	for _, s := range slots {
		w.exec(t, "UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", id, s)
	}
	w.fake.set(hash, map[string]any{"name": "Lab.Show.S01.1080p", "category": "holyarrs", "state": "downloading", "progress": 0.3, "save_path": "/data/downloads/complete", "size": 4000})
	w.fake.steps = nil
	var queued []int64
	m.QueueImport = func(_ context.Context, id int64) error { queued = append(queued, id); return nil }
	return w, m, id, &queued
}

// look runs one pass over the download as the poll does, a minute on.
func look(t *testing.T, w *world, m *Manager, id int64) {
	t.Helper()
	ctx := context.Background()
	w.mu.Lock()
	w.clock = w.clock.Add(time.Minute)
	w.mu.Unlock()
	d := w.download(t, id)
	dr := w.downloader(t, d.DownloaderID)
	e, err := m.engine(ctx, dr)
	if err != nil {
		t.Fatal(err)
	}
	m.packEarly(ctx, dr, &d, e, m.settings(ctx))
}

func setFile(w *world, i int, progress float64, priority int) {
	w.fake.files[hash][i]["progress"] = progress
	w.fake.files[hash][i]["priority"] = priority
}

func TestPackEarlyFetchesTheNextEpisodesFirstAndAsksForEachFinishedOne(t *testing.T) {
	w, m, id, queued := earlyWorld(t)
	setFile(w, 0, 1, 1)
	setFile(w, 1, 0.2, 1)
	look(t, w, m, id)
	if want := []string{"prio 1|2=7"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	if !slices.Equal(*queued, []int64{id}) {
		t.Fatalf("import asked for %v", *queued)
	}
	d := w.download(t, id)
	if len(d.FilesSeen) != 5 || d.FilesSeen[0].Progress != 1 || d.FilesSeen[1].Progress != 0.2 {
		t.Fatalf("files seen %+v", d.FilesSeen)
	}
	// A pass inside the quiet time does nothing.
	w.fake.steps = nil
	d = w.download(t, id)
	dr := w.downloader(t, d.DownloaderID)
	e, _ := m.engine(context.Background(), dr)
	m.packEarly(context.Background(), dr, &d, e, m.settings(context.Background()))
	if len(w.fake.steps) != 0 || len(*queued) != 1 {
		t.Fatalf("steps %v, asked %v", w.fake.steps, *queued)
	}
	// E02 finishes, qBittorrent kept the two priorities: E04 moves up and E02, finished, drops out.
	setFile(w, 1, 1, 7)
	setFile(w, 2, 0.1, 7)
	look(t, w, m, id)
	if want := []string{"prio 3=7"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
	if len(*queued) != 2 {
		t.Fatalf("import asked for %v", *queued)
	}
	// Nothing new: one more ask a minute later in case the last met a running import, then none.
	look(t, w, m, id)
	if len(*queued) != 3 {
		t.Fatalf("settle ask: %v", *queued)
	}
	look(t, w, m, id)
	if len(*queued) != 3 {
		t.Fatalf("asked again with nothing new: %v", *queued)
	}
}

func TestPackEarlyDropsThePriorityOfAnEpisodeNoLongerNext(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 0.5, 1) // E01 is next, E02 too
	setFile(w, 3, 0.1, 7) // E04 was raised by an earlier pass
	look(t, w, m, id)
	if want := []string{"prio 0|1=7", "prio 3=1"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestPackEarlySkipsFilesTheClientSkips(t *testing.T) {
	w, m, id, _ := earlyWorld(t)
	setFile(w, 0, 0, 0) // unticked in the client
	look(t, w, m, id)
	if want := []string{"prio 1|2=7"}; !slices.Equal(w.fake.steps, want) {
		t.Fatalf("steps %v, want %v", w.fake.steps, want)
	}
}

func TestPackEarlyLeavesOtherDownloadsAlone(t *testing.T) {
	cases := map[string]func(t *testing.T, w *world, m *Manager, id int64){
		"one episode": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloads SET slot_ids = json_array(slot_ids ->> 0) WHERE id = ?", id)
		},
		"season pack by window": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloads SET pack_files = '[]' WHERE id = ?", id)
		},
		"another client": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "UPDATE downloaders SET adapter = 'deluge'")
		},
		"setting off": func(t *testing.T, w *world, _ *Manager, id int64) {
			w.exec(t, "INSERT INTO settings (grp, key, value, created_at, created_by, updated_at, updated_by) VALUES ('links', ?, 'false', '2026-01-01T00:00:00Z', '{}', '2026-01-01T00:00:00Z', '{}')", SettingEarlyEpisodes)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w, m, id, queued := earlyWorld(t)
			setFile(w, 0, 1, 1)
			change(t, w, m, id)
			look(t, w, m, id)
			if len(w.fake.steps) != 0 || len(*queued) != 0 {
				t.Fatalf("steps %v, asked %v", w.fake.steps, *queued)
			}
			var n int
			_ = w.s.Read().QueryRow("SELECT COUNT(*) FROM downloads WHERE id = ? AND files_seen LIKE '%progress%'", id).Scan(&n)
			if n != 0 {
				t.Fatal("recorded file progress")
			}
		})
	}
}
