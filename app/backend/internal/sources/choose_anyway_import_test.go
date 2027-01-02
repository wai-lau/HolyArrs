package sources

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// twelve is a show whose season 1 has 12 episodes, one Source that offers one
// pack, and a Library on disk.
type twelve struct {
	showFix
	sr  *Searcher
	lib string
	// double puts the first two episodes in one file.
	double bool
}

func twelveEpisodes(t *testing.T, pack string, attrs string) twelve {
	t.Helper()
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") == "caps" {
			_, _ = w.Write([]byte(tvCaps))
			return
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(tvRSS(pack+"|9000"), "</item>", attrs+"</item>")))
	})
	w := twelve{showFix: seedShow(t, srv.URL+"/api", nil)}
	w.sr = &Searcher{Store: w.s}
	setSetting(t, w.fixture, "import_size_floors", "false")
	err := w.s.Write(context.Background(), func(tx *sql.Tx) error {
		for n := 4; n <= 12; n++ {
			part, air := w.parts[1], time.Now().UTC().AddDate(0, -2, n)
			day := air.Format("2006-01-02")
			it := &mediafiles.Item{TitleID: w.titleID, PartID: &part, Kind: "episode", Numbers: mediafiles.Numbers{Season: ptr(1), Episode: ptr(n)},
				Name: ptr(fmt.Sprintf("Episode %d", n)), AirDate: &air, AirDay: &day, Runtime: ptr(24), KeepUpToDate: true, SourceIDs: map[string]string{}}
			if _, err := database.Insert(tx, "items", it, domain.System); err != nil {
				return err
			}
			sl := &mediafiles.Slot{ItemID: it.ID, VersionID: w.verID, State: mediafiles.SlotWanted}
			if _, err := database.Insert(tx, "slots", sl, domain.System); err != nil {
				return err
			}
			w.slots[fmt.Sprintf("S01E%02d", n)] = sl.ID
		}
		return tx.QueryRow("SELECT f.path FROM versions v JOIN library_folders f ON f.id = v.library_folder_id WHERE v.id = ?", w.verID).Scan(&w.lib)
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// have puts a copy of an episode in the Library, on disk too.
func (w twelve) have(t *testing.T, n int, copyOf string) {
	t.Helper()
	label := fmt.Sprintf("S01E%02d", n)
	haveCopy(t, w.showFix, label, copyOf)
	p := filepath.Join(w.lib, "Copper Valley", "Season 01", "Copper.Valley."+label+"."+copyOf+".mkv")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("old "+label), 0o644); err != nil {
		t.Fatal(err)
	}
	exec(t, w.fixture, "UPDATE files SET relative_path = ?, size = 10 WHERE id = (SELECT file_id FROM slots WHERE id = ?)",
		"Copper Valley/Season 01/"+filepath.Base(p), w.slots[label])
}

// off switches the show and its episodes off.
func (w twelve) off(t *testing.T) {
	t.Helper()
	for _, table := range []string{"titles", "parts", "items", "versions"} {
		exec(t, w.fixture, "UPDATE "+table+" SET keep_up_to_date = 0")
	}
}

// switchedOn counts what is kept up to date.
func (w twelve) switchedOn(t *testing.T) (n int) {
	t.Helper()
	if err := w.s.Read().QueryRow(`SELECT (SELECT COUNT(*) FROM titles WHERE keep_up_to_date = 1) + (SELECT COUNT(*) FROM parts WHERE keep_up_to_date = 1)
		+ (SELECT COUNT(*) FROM items WHERE keep_up_to_date = 1) + (SELECT COUNT(*) FROM versions WHERE keep_up_to_date = 1)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// list searches the season for a person's list and returns the pack.
func (w twelve) list(t *testing.T, pack string) domain.Release {
	t.Helper()
	runKind(t, w.fixture, w.sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: w.parts[1]}, map[string]any{"version_id": w.verID, "choose": false, "by_hand": true})
	return relByName(t, w.fixture, pack)
}

// fetch downloads what was chosen, every file named as stem with its number,
// and imports it.
func (w twelve) fetch(t *testing.T, rel domain.Release, ch Choice, stem string) *mediafiles.Import {
	t.Helper()
	dl := t.TempDir()
	var seen []domain.SeenFile
	if err := os.MkdirAll(filepath.Join(dl, rel.Name), 0o755); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 12; n++ {
		name := rel.Name + "/" + fmt.Sprintf(stem, n)
		if w.double && n == 1 {
			name = strings.Replace(name, "E01", "E01-E02", 1)
		} else if w.double && n == 2 {
			continue
		}
		if err := os.WriteFile(filepath.Join(dl, filepath.FromSlash(name)), []byte(fmt.Sprintf("new %04d", n)), 0o644); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, domain.SeenFile{Name: name, Size: 8})
	}
	return w.importFrom(t, rel, ch, dl, seen)
}

// importFrom imports the files seen in dl as a finished download of the
// Release for the chosen Slots.
func (w twelve) importFrom(t *testing.T, rel domain.Release, ch Choice, dl string, seen []domain.SeenFile) *mediafiles.Import {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := w.s.Write(ctx, func(tx *sql.Tx) error {
		d := &domain.Downloader{Name: "r", Adapter: "rtorrent", Protocol: "torrent", URL: "http://r", Category: "holyarrs", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
		if _, err := database.Insert(tx, "downloaders", d, domain.System); err != nil {
			return err
		}
		x := &domain.Download{DownloaderID: d.ID, ReleaseID: &rel.ID, SlotIDs: ch.SlotIDs, ExternalID: "abc", Progress: 1, State: "finished", FilesSeen: seen, SavePath: dl, StartedBy: domain.System}
		var err error
		if id, err = database.Insert(tx, "downloads", x, domain.System); err != nil {
			return err
		}
		for _, sl := range ch.SlotIDs {
			if _, err := tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", id, sl); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	imp, err := (&importer.Importer{Store: w.s}).Import(ctx, id, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// onDisk says what the Library holds for an episode now: "old", "new" or "".
func (w twelve) onDisk(t *testing.T, n int) string {
	t.Helper()
	var rel string
	err := w.s.Read().QueryRow("SELECT f.relative_path FROM slots s JOIN files f ON f.id = s.file_id WHERE s.id = ?", w.slots[fmt.Sprintf("S01E%02d", n)]).Scan(&rel)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(w.lib, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	return string(b[:3])
}

// put counts the replaced copies kept in the Library's holding folder.
func (w twelve) put(t *testing.T) (n int) {
	t.Helper()
	_ = filepath.WalkDir(filepath.Join(w.lib, ".holyarrs-replaced"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.HasPrefix(string(b), "old ") {
				n++
			}
		}
		return nil
	})
	return n
}

// From the pick to the Library: a whole season picked by hand brings all 12
// episodes, over copies as good and better ones, and for episodes that are
// switched off. Nothing is switched on by it.
func TestChooseAnyway_TwelveEpisodesReachTheLibrary(t *testing.T) {
	const files = "Copper.Valley.S01E%02d.MULTi.1080p.WEBRiP.x265-T3KASHi.mkv"
	allBetter := func(t *testing.T, w twelve) {
		for n := 1; n <= 12; n++ {
			w.have(t, n, betterCopy)
		}
	}
	only4K := func(t *testing.T, w twelve) {
		for n := 1; n <= 12; n++ {
			w.have(t, n, asGoodCopy)
		}
		exec(t, w.fixture, `UPDATE pick_rules SET body = json_set(body, '$.steps', (SELECT json_group_array(json_set(value, '$.allowed', json(CASE WHEN json_extract(value, '$.quality') LIKE '2160p%' THEN 'true' ELSE 'false' END))) FROM json_each(body, '$.steps')))
			WHERE id = (SELECT pick_rules_id FROM versions WHERE id = ?)`, w.verID)
	}
	for _, c := range []struct {
		name     string
		prep     func(*testing.T, twelve)
		force    bool
		better   []int                                    // episodes that get a better copy after the list was made
		keeps    int                                      // an episode whose old copy stays
		replaced int                                      // old copies in the holding folder
		files    string                                   // what the pack really holds, files when empty
		stay     bool                                     // every old copy stays
		then     func(*testing.T, twelve, domain.Release) // after the pick
	}{
		{name: "copies as good and better ones", force: true, better: []int{12}, replaced: 12, prep: func(t *testing.T, w twelve) {
			for n := 1; n <= 12; n++ {
				w.have(t, n, map[bool]string{true: betterCopy, false: asGoodCopy}[n < 3])
			}
			w.have(t, 12, lowerCopy)
		}},
		// Files worse than the name the person confirmed never replace a better copy.
		{name: "cinema recordings inside", force: true, stay: true, files: "Copper.Valley.S01E%02d.1080p.HDCAM.x264-T3KASHi.mkv", prep: allBetter},
		{name: "TV recordings inside", force: true, stay: true, files: "Copper.Valley.S01E%02d.1080p.HDTV.x264-T3KASHi.mkv", prep: allBetter},
		{name: "DVD copies inside", force: true, stay: true, files: "Copper.Valley.S01E%02d.DVDRip.x264-T3KASHi.mkv", prep: allBetter},
		{name: "lower copies, named, became better after the list", force: true, better: []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, replaced: 12, prep: func(t *testing.T, w twelve) {
			for n := 1; n <= 12; n++ {
				w.have(t, n, map[bool]string{true: asGoodCopy, false: lowerCopy}[n == 1])
			}
		}},
		{name: "a better copy came after the list", force: true, better: []int{5}, keeps: 5, replaced: 11, prep: func(t *testing.T, w twelve) {
			for n := 1; n <= 12; n++ {
				if n != 5 {
					w.have(t, n, asGoodCopy)
				}
			}
		}},
		{name: "a better copy came after the pick", force: true, keeps: 5, replaced: 11, prep: func(t *testing.T, w twelve) {
			for n := 1; n <= 12; n++ {
				if n != 5 {
					w.have(t, n, asGoodCopy)
				}
			}
		}, then: func(t *testing.T, w twelve, _ domain.Release) { w.have(t, 5, betterCopy) }},
		{name: "the quality of the name left the rules after the pick", force: true, stay: true, files: "Copper.Valley.S01E%02d.1080p.HDCAM.x264-T3KASHi.mkv", prep: allBetter, then: func(t *testing.T, w twelve, _ domain.Release) {
			exec(t, w.fixture, `UPDATE pick_rules SET body = json_set(body, '$.steps', (SELECT json_group_array(json(value)) FROM json_each(body, '$.steps') WHERE json_extract(value, '$.quality') != '1080p_web'))`)
		}},
		{name: "better files than the name says", force: true, replaced: 12, files: "Copper.Valley.S01E%02d.1080p.BluRay.x265-T3KASHi.mkv", prep: allBetter},
		{name: "a Version that only allows 2160p", force: true, replaced: 12, prep: only4K},
		{name: "files that say no quality, same Version", force: true, replaced: 12, files: "Copper.Valley.S01E%02d.mkv", prep: only4K},
		// The latest pick of an episode counts: E03 picked again from its own list, while it wants a
		// better copy, is not that confirmation. With a good enough copy in place it would be one.
		{name: "one episode picked again on its own", force: true, keeps: 3, replaced: 11, prep: allBetter, then: func(t *testing.T, w twelve, rel domain.Release) {
			id := w.slots["S01E03"]
			exec(t, w.fixture, "UPDATE slots SET state = 'better_wanted' WHERE id = ?", id)
			if _, err := w.sr.Choose(context.Background(), rel.ID, id, true, domain.System); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "one gains, one protected", force: true, keeps: 5, replaced: 11, prep: func(t *testing.T, w twelve) {
			for n := 1; n <= 12; n++ {
				w.have(t, n, map[bool]string{true: lowerCopy, false: asGoodCopy}[n == 12])
			}
			protect(t, w.showFix, "S01E05")
		}},
		{name: "all off and missing", prep: func(t *testing.T, w twelve) { w.off(t) }},
		{name: "off, six have a copy as good", force: true, replaced: 6, prep: func(t *testing.T, w twelve) {
			for _, n := range []int{1, 2, 3, 4, 11, 12} {
				w.have(t, n, asGoodCopy)
			}
			w.off(t)
		}},
		{name: "six off and missing", prep: func(t *testing.T, w twelve) {
			for n := 5; n <= 10; n++ {
				exec(t, w.fixture, "UPDATE items SET keep_up_to_date = 0 WHERE id = (SELECT item_id FROM slots WHERE id = ?)", w.slots[fmt.Sprintf("S01E%02d", n)])
			}
		}},
		// Files removed by hand, and the Library has not noticed six of them yet.
		{name: "off, six gone from disk but still listed", force: true, prep: func(t *testing.T, w twelve) {
			for n := 5; n <= 10; n++ {
				w.have(t, n, asGoodCopy)
				if err := os.Remove(filepath.Join(w.lib, "Copper Valley", "Season 01", fmt.Sprintf("Copper.Valley.S01E%02d.%s.mkv", n, asGoodCopy))); err != nil {
					t.Fatal(err)
				}
			}
			w.off(t)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := twelveEpisodes(t, smallerPack, "")
			c.prep(t, w)
			before := w.switchedOn(t)
			rel := w.list(t, smallerPack)
			for _, n := range c.better {
				w.have(t, n, betterCopy)
			}
			ctx := context.Background()
			ch, err := w.sr.Choose(ctx, rel.ID, 0, false, domain.System)
			var nf *NeedsForceError
			if errors.As(err, &nf) != c.force {
				t.Fatalf("a plain pick: %v, want it asked %v (%v)", err, c.force, rel.Verdict["reasons"])
			}
			if c.force {
				ch, err = w.sr.Choose(ctx, rel.ID, 0, true, domain.System)
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.then != nil {
				c.then(t, w, rel)
			}
			imp := w.fetch(t, rel, ch, cmp.Or(c.files, files))
			for n := 1; n <= 12; n++ {
				want := "new"
				if n == c.keeps || c.stay {
					want = "old"
				}
				if got := w.onDisk(t, n); got != want {
					t.Errorf("E%02d in the Library is %q, want %q (%+v)", n, got, want, imp.Result)
				}
			}
			if got := w.put(t); got != c.replaced {
				t.Errorf("%d old copies kept in the holding folder, want %d", got, c.replaced)
			}
			if on := w.switchedOn(t); on != before {
				t.Errorf("%d switched on after the import, %d before", on, before)
			}
		})
	}
}

// What a person confirmed counts for the release they picked: a download that
// carries another release of the same name replaces no better copy.
func TestChooseAnyway_AnotherReleaseWasNotConfirmed(t *testing.T) {
	w := twelveEpisodes(t, smallerPack, "")
	for n := 1; n <= 12; n++ {
		w.have(t, n, betterCopy)
	}
	rel := w.list(t, smallerPack)
	ch, err := w.sr.Choose(context.Background(), rel.ID, 0, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	picked := rel.ID
	if rel = w.list(t, smallerPack); rel.ID == picked {
		t.Fatal("the second search stored no release of its own")
	}
	imp := w.fetch(t, rel, ch, "Copper.Valley.S01E%02d.MULTi.1080p.WEBRiP.x265-T3KASHi.mkv")
	for n := 1; n <= 12; n++ {
		if got := w.onDisk(t, n); got != "old" {
			t.Errorf("E%02d in the Library is %q (%+v)", n, got, imp.Result)
		}
	}
}

// One file with a named episode and one that has no copy replaces the named one's.
func TestChooseAnyway_NoCopyBesideANamedOneInOneFile(t *testing.T) {
	w := twelveEpisodes(t, smallerPack, "")
	w.double = true
	w.have(t, 1, betterCopy)
	rel := w.list(t, smallerPack)
	ch, err := w.sr.Choose(context.Background(), rel.ID, 0, true, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	imp := w.fetch(t, rel, ch, "Copper.Valley.S01E%02d.MULTi.1080p.WEBRiP.x265-T3KASHi.mkv")
	for n := 1; n <= 2; n++ {
		if got := w.onDisk(t, n); got != "new" {
			t.Errorf("E%02d in the Library is %q (%+v)", n, got, imp.Result)
		}
	}
}

// A pack named by the show and its season's own name ("... Beyond the Snow
// Saga S01"): all 12 episodes come in when the season carries that name here,
// or the Indexer gives the show's id. With neither it matches no episode, and
// choosing it anyway sends nothing.
func TestChooseAnyway_SeasonNamedInThePack(t *testing.T) {
	const pack = "Copper.Valley.Beyond.the.Snow.Saga.S01.MULTi.1080p.WEBRiP.x265-T3KASHi"
	const files = "Copper.Valley.Beyond.the.Snow.Saga.S01E%02d.MULTi.1080p.WEBRiP.x265-T3KASHi.mkv"
	for _, c := range []struct {
		name, season, attrs string
		match               bool
	}{
		{name: "season name known", season: "Beyond the Snow Saga", match: true},
		{name: "id given", season: "Season 1", attrs: `<torznab:attr name="tvdbid" value="4242"/>`, match: true},
		{name: "neither", season: "Season 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := twelveEpisodes(t, pack, c.attrs)
			for n := 1; n <= 12; n++ {
				w.have(t, n, asGoodCopy)
			}
			exec(t, w.fixture, "UPDATE parts SET name = ? WHERE id = ?", c.season, w.parts[1])
			rel := w.list(t, pack)
			ch, err := w.sr.Choose(context.Background(), rel.ID, 0, true, domain.System)
			if !c.match {
				if !errors.Is(err, ErrNoSlot) {
					t.Fatalf("chosen for %v: %v", ch.SlotIDs, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			imp := w.fetch(t, rel, ch, files)
			for n := 1; n <= 12; n++ {
				if got := w.onDisk(t, n); got != "new" {
					t.Errorf("E%02d in the Library is %q (%+v)", n, got, imp.Result)
				}
			}
		})
	}
}
