package downloads

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// sourceGoal puts a seed goal on the Source of every Release.
func sourceGoal(t *testing.T, w *world, goal string) {
	t.Helper()
	if err := execSQL(w, `UPDATE sources SET limits = json_set(COALESCE(limits, '{}'), '$.seed_goal', json('`+goal+`'))`); err != nil {
		t.Fatal(err)
	}
}

func TestSeedCleanupUsesSourceGoal(t *testing.T) {
	cases := []struct {
		name, dlGoal, srcGoal string
		job                   Job
		removed               bool
		why                   string
	}{
		{"source ratio met", `{}`, `{"ratio":2}`, Job{Detail: "uploading", Ratio: 2.5}, true, "ratio goal of 2"},
		{"source ratio not met, paused by hand", `{}`, `{"ratio":2}`, Job{Detail: "stoppedUP", Ratio: 1}, false, ""},
		{"source beats a lower Downloader goal", `{"ratio":1}`, `{"ratio":3}`, Job{Detail: "uploading", Ratio: 1.5}, false, ""},
		{"source minutes met", `{"ratio":9}`, `{"minutes":60}`, Job{Detail: "uploading", Ratio: 0.1, SeedingTime: 3600}, true, "60 minute goal"},
		{"no source goal keeps the Downloader goal", `{"ratio":1}`, `{}`, Job{Detail: "uploading", Ratio: 1.2}, true, "ratio goal of 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "qbittorrent", c.dlGoal, c.job)
			sourceGoal(t, w, c.srcGoal)
			m.cleanSeeded(context.Background())
			if (len(eng.removed) == 1) != c.removed {
				t.Fatalf("removed %v, want removed=%v", eng.removed, c.removed)
			}
			if d := w.download(t, id); c.removed && (d.StateReason == nil || !strings.Contains(*d.StateReason, c.why)) {
				t.Fatalf("reason %v, want %q", d.StateReason, c.why)
			}
		})
	}
}

func TestGoalOfPicksPackMinutes(t *testing.T) {
	r, one, two := 1.5, 60, 600
	g := &domain.SourceSeedGoal{Ratio: &r, Minutes: &one, PackMinutes: &two}
	if got := goalOf(g, false); *got.Minutes != 60 || *got.Ratio != 1.5 {
		t.Fatalf("single: %+v", got)
	}
	if got := goalOf(g, true); *got.Minutes != 600 {
		t.Fatalf("pack: %+v", got)
	}
	if got := goalOf(&domain.SourceSeedGoal{Minutes: &one}, true); *got.Minutes != 60 {
		t.Fatalf("pack without pack minutes uses minutes: %+v", got)
	}
	pr := 3.0
	packs := &domain.SourceSeedGoal{Ratio: &r, PackRatio: &pr}
	if *goalOf(packs, false).Ratio != 1.5 || *goalOf(packs, true).Ratio != 3 {
		t.Fatal("a pack must use the pack ratio, and only a pack")
	}
	if goalOf(&domain.SourceSeedGoal{PackRatio: &pr}, false) != nil {
		t.Fatal("a goal for packs alone must leave single files the Downloader's goal")
	}
	if goalOf(nil, true) != nil || goalOf(&domain.SourceSeedGoal{}, false) != nil {
		t.Fatal("empty goal must be nil")
	}
}

func TestReleaseIsPack(t *testing.T) {
	cases := map[string]bool{
		"Show.Name.S01.1080p.WEB-DL-GRP":             true,
		"Show.Name.S01E02.1080p.WEB-DL-GRP":          false,
		"Dune.Part.Two.2024.1080p.WEB.H264-HOLYARRS": false,
	}
	for name, want := range cases {
		if got := releaseIsPack(domain.Release{Name: name}); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	stored := domain.Release{Name: "x", Parsed: map[string]any{"kind": map[string]any{"value": "discography"}}}
	if !releaseIsPack(stored) {
		t.Error("stored discography kind must count as a pack")
	}
	// A run of every episode is a pack, read from the stored parse or from
	// the name; a stored range of some episodes is not.
	run := domain.Release{Name: "x", Parsed: map[string]any{"kind": map[string]any{"value": "absolute"},
		"show": map[string]any{"absolute": []any{1.0, 2.0}, "whole_run": true}}}
	if !releaseIsPack(run) {
		t.Error("a stored whole run must count as a pack")
	}
	some := domain.Release{Name: "Copper.Valley.All.Episodes.1-39.1080p.WEB-DL-GRP",
		Parsed: map[string]any{"kind": map[string]any{"value": "absolute"}, "show": map[string]any{"absolute": []any{1.0, 2.0}}}}
	if releaseIsPack(some) {
		t.Error("the stored parse decides, not the name read again")
	}
	if !releaseIsPack(domain.Release{Name: "Copper.Valley.All.Episodes.1-39.1080p.WEB-DL-GRP"}) {
		t.Error("a whole run with no stored parse must count as a pack")
	}
}

func TestQbitLimitMet(t *testing.T) {
	now := time.Unix(10_000, 0)
	off := &qbitGlobalLimits{-1, -1, -1}
	cases := []struct {
		name       string
		j          Job
		g          *qbitGlobalLimits
		met, known bool
	}{
		{"paused by hand, no limits anywhere", Job{Ratio: 0.4, Limits: &ShareLimits{-2, -2, -2, ""}}, off, false, true},
		{"own ratio met", Job{Ratio: 2, Limits: &ShareLimits{2, -2, -2, ""}}, off, true, true},
		{"own ratio not met", Job{Ratio: 1, Limits: &ShareLimits{2, -2, -2, ""}}, off, false, true},
		{"global ratio met", Job{Ratio: 1, Limits: &ShareLimits{-2, -2, -2, ""}}, &qbitGlobalLimits{1, -1, -1}, true, true},
		{"own no-limit beats global", Job{Ratio: 5, Limits: &ShareLimits{-1, -2, -2, ""}}, &qbitGlobalLimits{1, -1, -1}, false, true},
		{"own seeding time met", Job{SeedingTime: 3600, Limits: &ShareLimits{-2, 60, -2, ""}}, off, true, true},
		{"global idle met", Job{LastActivity: 10_000 - 1800, Limits: &ShareLimits{-2, -2, -2, ""}}, &qbitGlobalLimits{-1, -1, 30}, true, true},
		{"idle limit, activity unknown", Job{Limits: &ShareLimits{-2, -2, -2, ""}}, &qbitGlobalLimits{-1, -1, 30}, false, false},
		{"limits not reported", Job{Ratio: 3}, off, false, false},
		{"preferences not read", Job{Limits: &ShareLimits{-2, -2, -2, ""}}, nil, false, false},
	}
	for _, c := range cases {
		if met, known := qbitLimitMet(c.j, c.g, now); met != c.met || known != c.known {
			t.Errorf("%s: met=%v known=%v, want %v %v", c.name, met, known, c.met, c.known)
		}
	}
}

// limitEngine records share limits it is given.
type limitEngine struct {
	*seedEngine
	set []ShareLimits
}

func (l *limitEngine) SetShareLimits(_ context.Context, _ []string, s ShareLimits) error {
	l.set = append(l.set, s)
	return nil
}

func TestPushSeedGoalToQbittorrent(t *testing.T) {
	w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	le := &limitEngine{seedEngine: eng}
	m.Engine = func(domain.Downloader) (Engine, error) { return le, nil }
	m.Forget(w.download(t, id).DownloaderID)
	d := w.download(t, id)
	var dr domain.Downloader
	dr.ID, dr.Adapter, dr.Protocol, dr.Writable = d.DownloaderID, "qbittorrent", "torrent", true
	m.pushSeedGoal(context.Background(), dr, d) // no Source goal: nothing sent
	if len(le.set) != 0 {
		t.Fatalf("sent without a goal: %v", le.set)
	}
	sourceGoal(t, w, `{"ratio":1.5,"minutes":90}`)
	m.pushSeedGoal(context.Background(), dr, d)
	if len(le.set) != 1 || le.set[0] != (ShareLimits{Ratio: 1.5, SeedingMinutes: 90, InactiveMinutes: -2}) {
		t.Fatalf("sent %v", le.set)
	}
	dr.Adapter = "deluge"
	m.pushSeedGoal(context.Background(), dr, d)
	if len(le.set) != 1 {
		t.Fatal("unsupported adapter must not take the goal")
	}
}

type transmissionGoalCall struct {
	id string
	g  domain.SeedGoal
}

type transmissionGoalEngine struct {
	*seedEngine
	calls []transmissionGoalCall
	err   error
}

func (e *transmissionGoalEngine) SetSeedGoal(_ context.Context, id string, g domain.SeedGoal) error {
	e.calls = append(e.calls, transmissionGoalCall{id: id, g: g})
	return e.err
}

func TestPushSeedGoalToTransmission(t *testing.T) {
	w, m, id, eng := seededDownload(t, "transmission", `{}`, Job{Detail: "6"})
	te := &transmissionGoalEngine{seedEngine: eng}
	m.Engine = func(domain.Downloader) (Engine, error) { return te, nil }
	m.Forget(w.download(t, id).DownloaderID)
	d := w.download(t, id)
	var dr domain.Downloader
	dr.ID, dr.Name, dr.Adapter, dr.Protocol, dr.Writable = d.DownloaderID, "T", "transmission", "torrent", true

	sourceGoal(t, w, `{"minutes":90}`)
	m.pushSeedGoal(context.Background(), dr, d)
	if len(te.calls) != 1 || te.calls[0].g.Ratio != nil || te.calls[0].g.Minutes == nil || *te.calls[0].g.Minutes != 90 {
		t.Fatalf("minutes-only calls %+v", te.calls)
	}

	sourceGoal(t, w, `{"ratio":1.5,"minutes":90}`)
	m.pushSeedGoal(context.Background(), dr, d)
	if len(te.calls) != 2 || te.calls[1].id != d.ExternalID || te.calls[1].g.Ratio == nil || *te.calls[1].g.Ratio != 1.5 {
		t.Fatalf("calls %+v", te.calls)
	}

	te.err = errors.New("rpc down")
	m.pushSeedGoal(context.Background(), dr, d)
	evs, _, err := w.s.Events(context.Background(), database.EventFilter{Kinds: []string{"download_seed_goal"}})
	if err != nil || len(evs) != 1 {
		t.Fatalf("expected 1 download_seed_goal event, got %d (err=%v)", len(evs), err)
	}
}

type captureAddEngine struct {
	*seedEngine
	got AddRequest
}

func (c *captureAddEngine) Add(_ context.Context, r AddRequest) (string, error) {
	c.got = r
	return strings.Repeat("b", 40), nil
}

func TestSendPassesSourceSeedGoal(t *testing.T) {
	w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, Job{Detail: "uploading"})
	d := w.download(t, id)
	sourceGoal(t, w, `{"ratio":1,"minutes":120,"pack_minutes":720,"pack_ratio":2.5}`)
	if err := execSQL(w, fmt.Sprintf(`UPDATE releases SET name = 'Show.Name.S01.1080p.WEB-DL-GRP', link_ref = 'magnet:?xt=urn:btih:%s' WHERE id = %d`, strings.Repeat("b", 40), *d.ReleaseID)); err != nil {
		t.Fatal(err)
	}
	if err := execSQL(w, fmt.Sprintf(`UPDATE slots SET state = 'chosen', chosen_release_id = %d WHERE id = %d`, *d.ReleaseID, d.SlotIDs[0])); err != nil {
		t.Fatal(err)
	}
	var rel domain.Release
	if err := w.s.Read().QueryRow(`SELECT id, source_id, name, link_ref FROM releases WHERE id = ?`, *d.ReleaseID).Scan(&rel.ID, &rel.SourceID, &rel.Name, &rel.LinkRef); err != nil {
		t.Fatal(err)
	}
	ce := &captureAddEngine{seedEngine: eng}
	m.Engine = func(domain.Downloader) (Engine, error) { return ce, nil }
	m.Forget(d.DownloaderID)
	var dr domain.Downloader
	if err := database.Get(context.Background(), w.s.Read(), "downloaders", d.DownloaderID, &dr); err != nil {
		t.Fatal(err)
	}
	if dr.Category == "" {
		dr.Category = "holyarrs"
	}
	if _, _, err := m.send(context.Background(), dr, rel, d.SlotIDs[0], strings.Repeat("b", 40), false); err != nil {
		t.Fatal(err)
	}
	if ce.got.SeedGoal == nil || ce.got.SeedGoal.Ratio == nil || *ce.got.SeedGoal.Ratio != 2.5 || ce.got.SeedGoal.Minutes == nil || *ce.got.SeedGoal.Minutes != 720 {
		t.Fatalf("AddRequest.SeedGoal = %+v", ce.got.SeedGoal)
	}
}

// globalEngine is a qBittorrent stand-in that reports its own share limits.
type globalEngine struct {
	*seedEngine
	g qbitGlobalLimits
}

func (g *globalEngine) globalShareLimits(context.Context) (qbitGlobalLimits, error) { return g.g, nil }

// A torrent paused by hand, with no goal anywhere, stays; one stopped by a
// qBittorrent share limit goes.
func TestSeedCleanupHandPauseStays(t *testing.T) {
	cases := []struct {
		name    string
		j       Job
		g       qbitGlobalLimits
		removed bool
	}{
		{"paused by hand", Job{Detail: "stoppedUP", Ratio: 0.4, Limits: &ShareLimits{-2, -2, -2, ""}}, qbitGlobalLimits{-1, -1, -1}, false},
		{"stopped at qBittorrent's ratio", Job{Detail: "stoppedUP", Ratio: 2, Limits: &ShareLimits{-2, -2, -2, ""}}, qbitGlobalLimits{2, -1, -1}, true},
		{"stopped at its own time limit", Job{Detail: "pausedUP", SeedingTime: 7200, Limits: &ShareLimits{-2, 120, -2, ""}}, qbitGlobalLimits{-1, -1, -1}, true},
		{"limits not reported keeps the old rule", Job{Detail: "stoppedUP"}, qbitGlobalLimits{-1, -1, -1}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "qbittorrent", `{}`, c.j)
			m.Engine = func(domain.Downloader) (Engine, error) { return &globalEngine{eng, c.g}, nil }
			m.Forget(w.download(t, id).DownloaderID)
			m.cleanSeeded(context.Background())
			if (len(eng.removed) == 1) != c.removed {
				t.Fatalf("removed %v, want removed=%v", eng.removed, c.removed)
			}
		})
	}
}

// Transmission and Deluge wait for the Indexer's goal too.
func TestSeedCleanupWaitsForIndexerGoalOnTransmissionAndDeluge(t *testing.T) {
	const ratio, days = `{"ratio":2}`, `{"minutes":4320}`
	const full = 4320 * 60
	cases := []struct {
		name, adapter, goal string
		job                 Job
		removed, said       bool
	}{
		{"transmission ratio short", "transmission", ratio, Job{Detail: "0", Ratio: 1}, false, true},
		// A real Transmission says this of a torrent stopped before it seeded.
		{"transmission, nothing seeded yet", "transmission", ratio, Job{Detail: "0"}, false, true},
		{"plugin reports neither", "plugin", ratio, Job{Detail: "0"}, true, false},
		{"plugin reports a short ratio", "plugin", ratio, Job{Detail: "0", Ratio: 1}, false, true},
		{"transmission ratio unknown, time known", "transmission", ratio, Job{Detail: "0", SeedingTime: 600}, false, true},
		{"transmission paused by hand short", "transmission", ratio, Job{Detail: "0", Ratio: 0.3, SeedingTime: 600}, false, true},
		{"deluge paused by hand short", "deluge", days, Job{Detail: "Paused", Ratio: 0.3, SeedingTime: 600}, false, true},
		{"transmission ratio a hair short", "transmission", ratio, Job{Detail: "0", Ratio: 1.9998}, false, true},
		{"transmission time short", "transmission", days, Job{Detail: "0", SeedingTime: full - 6}, false, true},
		{"transmission, nothing seeded yet, time goal", "transmission", days, Job{Detail: "0"}, false, true},
		{"transmission ratio met", "transmission", ratio, Job{Detail: "0", Ratio: 2}, true, false},
		{"transmission ratio a hair short, still seeding", "transmission", ratio, Job{Detail: "6", Ratio: 1.9999}, false, false},
		{"transmission idle limit ends a moment early", "transmission", days, Job{Detail: "0", SeedingTime: full - 5}, true, false},
		{"transmission time met while seeding", "transmission", days, Job{Detail: "6", SeedingTime: full}, true, false},
		{"transmission seeding short of the goal", "transmission", ratio, Job{Detail: "6", Ratio: 1}, false, false},
		{"deluge ratio short", "deluge", ratio, Job{Detail: "Paused", Ratio: 1.9999}, false, true},
		{"deluge, nothing seeded yet", "deluge", ratio, Job{Detail: "Paused"}, false, true},
		{"deluge time short", "deluge", days, Job{Detail: "Paused", SeedingTime: full - 2}, false, true},
		{"deluge ratio met", "deluge", ratio, Job{Detail: "Paused", Ratio: 2}, true, false},
		{"deluge time met while seeding", "deluge", days, Job{Detail: "Seeding", SeedingTime: full}, true, false},
		{"qbittorrent says why it stays", "qbittorrent", ratio, Job{Detail: "stoppedUP", Ratio: 1}, false, true},
		{"rtorrent says why it stays", "rtorrent", ratio, Job{Detail: "complete", Ratio: 1}, false, true},
		{"transmission, no goal on the Indexer", "transmission", `{}`, Job{Detail: "0"}, true, false},
		{"deluge, no goal on the Indexer", "deluge", `{}`, Job{Detail: "Paused"}, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			adapter, plugin := c.adapter, c.adapter == "plugin"
			if plugin {
				adapter = "transmission"
			}
			w, m, id, eng := seededDownload(t, adapter, `{}`, c.job)
			if plugin { // a plugin serves this Transmission
				w.exec(t, "UPDATE downloaders SET plugin = 'transmission'")
				m.PluginServe = func(string, PluginConn) Engine { return eng }
			}
			sourceGoal(t, w, c.goal)
			m.cleanSeeded(context.Background())
			m.cleanSeeded(context.Background())
			if (len(eng.removed) > 0) != c.removed {
				t.Fatalf("removed %v, want removed=%v", eng.removed, c.removed)
			}
			want := 0
			if c.said {
				want = 1
			}
			if n := countEvents(t, w, "download_seed_goal", id); n != want {
				t.Fatalf("%d History lines, want %d", n, want)
			}
		})
	}
}

// aria2 reports a ratio and no seeding time: a ratio goal is waited for, and a
// goal with a time is left to the stop.
func TestSeedCleanupIndexerGoalOnAria2(t *testing.T) {
	const ratio, days = `{"ratio":2}`, `{"minutes":4320}`
	const both = `{"ratio":2,"minutes":4320}`
	cases := []struct {
		name, goal    string
		job           Job
		removed, said bool
	}{
		{"ratio short", ratio, Job{Detail: "complete", Ratio: 1}, false, true},
		{"nothing uploaded", ratio, Job{Detail: "complete"}, false, true},
		{"ratio met", ratio, Job{Detail: "complete", Ratio: 2}, true, false},
		{"ratio met while seeding", ratio, Job{Detail: "seeding", Ratio: 2}, true, false},
		{"ratio short, still seeding", ratio, Job{Detail: "seeding", Ratio: 1}, false, false},
		{"paused by hand", ratio, Job{State: StatePaused, Detail: "paused", Ratio: 3}, false, false},
		{"time goal, stopped", days, Job{Detail: "complete", Ratio: 1}, true, false},
		{"time goal, still seeding", days, Job{Detail: "seeding", Ratio: 1}, false, false},
		{"ratio or time, stopped", both, Job{Detail: "complete", Ratio: 1}, true, false},
		{"no goal on the Indexer", `{}`, Job{Detail: "complete", Ratio: 1}, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m, id, eng := seededDownload(t, "aria2", `{}`, c.job)
			sourceGoal(t, w, c.goal)
			m.cleanSeeded(context.Background())
			m.cleanSeeded(context.Background())
			if (len(eng.removed) > 0) != c.removed {
				t.Fatalf("removed %v, want removed=%v", eng.removed, c.removed)
			}
			want := 0
			if c.said {
				want = 1
			}
			if n := countEvents(t, w, "download_seed_goal", id); n != want {
				t.Fatalf("%d History lines, want %d", n, want)
			}
		})
	}
}

// A season pack waits for the Indexer's pack goal.
func TestSeedCleanupIndexerPackGoalOnDelugeAndAria2(t *testing.T) {
	for _, c := range []struct {
		adapter, stopped, goal string
		ratio                  float64
		seeded                 int64
		removed                bool
	}{
		{"deluge", "Paused", `{"ratio":1,"pack_ratio":3}`, 1.5, 0, false},
		{"deluge", "Paused", `{"ratio":1,"pack_ratio":3}`, 3, 0, true},
		{"aria2", "complete", `{"ratio":1,"pack_ratio":3}`, 1.5, 0, false},
		{"aria2", "complete", `{"ratio":1,"pack_ratio":3}`, 3, 0, true},
		{"deluge", "Paused", `{"minutes":1,"pack_minutes":4320}`, 1, 3600, false},
		{"deluge", "Paused", `{"minutes":1,"pack_minutes":4320}`, 1, 4320 * 60, true},
		// The pack's time alone leaves aria2's stop to decide.
		{"aria2", "complete", `{"ratio":2,"pack_minutes":4320}`, 1, 0, true},
		// Whichever comes first, as for the other apps.
		{"aria2", "seeding", `{"ratio":2,"pack_minutes":4320}`, 3, 0, true},
	} {
		w, m, _, eng := seededDownload(t, c.adapter, `{}`, Job{Detail: c.stopped, Ratio: c.ratio, SeedingTime: c.seeded})
		if err := execSQL(w, `UPDATE releases SET parsed = '{"kind":{"value":"`+releasename.KindSeasonPack+`"}}'`); err != nil {
			t.Fatal(err)
		}
		sourceGoal(t, w, c.goal)
		m.cleanSeeded(context.Background())
		if (len(eng.removed) == 1) != c.removed {
			t.Fatalf("%s %s ratio %v: removed %v", c.adapter, c.goal, c.ratio, eng.removed)
		}
	}
}

// A refused torrent waits for the Indexer's goal and goes with its files.
func TestRefusedTorrentWaitsForIndexerGoalOnTransmissionAndDeluge(t *testing.T) {
	for _, c := range []struct{ adapter, stopped string }{{"transmission", "0"}, {"deluge", "Paused"}} {
		w, m, id, eng := seededDownload(t, c.adapter, `{}`, Job{Detail: c.stopped, Ratio: 0.5})
		w.exec(t, "DELETE FROM imports")
		addImport(t, w, id, "rejected", "[]")
		w.exec(t, "UPDATE slots SET state = 'rejected', active_download_id = NULL")
		sourceGoal(t, w, `{"ratio":2}`)
		ctx := context.Background()
		if err := m.Discard(ctx, id); err != nil {
			t.Fatal(err)
		}
		m.cleanSeeded(ctx)
		if len(eng.removed) != 0 {
			t.Fatalf("%s: removed before the goal: %v", c.adapter, eng.removed)
		}
		eng.jobs[0].Ratio = 2
		m.cleanSeeded(ctx)
		if len(eng.removed) != 1 || eng.removed[0] != hash+"|files" {
			t.Fatalf("%s: removed %v once seeded", c.adapter, eng.removed)
		}
	}
}

// An Indexer's limits that cannot be read are not "no goal": the torrent stays.
func TestSeedCleanupKeepsWhenTheIndexerGoalCannotBeRead(t *testing.T) {
	for _, c := range []struct{ adapter, stopped string }{{"qbittorrent", "stoppedUP"}, {"rtorrent", "complete"}, {"transmission", "0"}, {"deluge", "Paused"}, {"aria2", "complete"}} {
		w, m, _, eng := seededDownload(t, c.adapter, `{}`, Job{Detail: c.stopped, Ratio: 0.5})
		w.exec(t, "UPDATE sources SET limits = 'not json'")
		m.cleanSeeded(context.Background())
		if len(eng.removed) != 0 {
			t.Fatalf("%s: removed with the goal unread: %v", c.adapter, eng.removed)
		}
	}
}
