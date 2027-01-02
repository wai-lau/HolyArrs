package sources

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

const oneEpisode = "Copper.Valley.S01E03.MULTi.1080p.WEBRiP.x265-T3KASHi"

// fetchOne downloads what was chosen as one file and imports it.
func (w twelve) fetchOne(t *testing.T, rel domain.Release, ch Choice, file string) *mediafiles.Import {
	t.Helper()
	dl := t.TempDir()
	if err := os.WriteFile(filepath.Join(dl, file), []byte("new 0003"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(ch.SlotIDs) == 0 {
		ch.SlotIDs = []int64{ch.SlotID}
	}
	return w.importFrom(t, rel, ch, dl, []domain.SeenFile{{Name: file, Size: 8}})
}

// Choose anyway on one episode with a better copy: the person was told the
// new copy replaces it, so the import does, and keeps the old one aside.
func TestChooseAnyway_OneEpisodeReplacesItsCopy(t *testing.T) {
	for _, slot := range []string{"picked for the episode", "no Slot named"} {
		t.Run(slot, func(t *testing.T) {
			w := twelveEpisodes(t, oneEpisode, "")
			w.have(t, 3, betterCopy)
			rel := w.list(t, oneEpisode)
			id := w.slots["S01E03"]
			if slot == "no Slot named" {
				id = 0
			}
			if _, err := w.sr.Choose(context.Background(), rel.ID, id, false, domain.System); err == nil {
				t.Fatal("a release that does not gain was sent without Choose anyway")
			}
			ch, err := w.sr.Choose(context.Background(), rel.ID, id, true, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			imp := w.fetchOne(t, rel, ch, oneEpisode+".mkv")
			if got := w.onDisk(t, 3); got != "new" {
				t.Fatalf("E03 in the Library is %q (%+v)", got, imp.Result)
			}
			if n := w.put(t); n != 1 {
				t.Errorf("%d replaced copies kept aside, want 1", n)
			}
		})
	}
}

// What the person confirmed holds only for that pick: a later download of
// another release, or a file worse than the release's name says, replaces no
// better copy.
func TestChooseAnyway_OneEpisodeOnlyAsConfirmed(t *testing.T) {
	for _, c := range []struct{ name, file string }{
		{"another release", oneEpisode + ".mkv"},
		{"worse than its name", "Copper.Valley.S01E03.MULTi.720p.WEBRiP.x265-T3KASHi.mkv"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := twelveEpisodes(t, oneEpisode, "")
			w.have(t, 3, betterCopy)
			rel := w.list(t, oneEpisode)
			ch, err := w.sr.Choose(context.Background(), rel.ID, w.slots["S01E03"], true, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			if c.name == "another release" {
				picked := rel.ID
				if rel = w.list(t, oneEpisode); rel.ID == picked {
					t.Fatal("the second search stored no release of its own")
				}
			}
			imp := w.fetchOne(t, rel, ch, c.file)
			if got := w.onDisk(t, 3); got != "old" {
				t.Errorf("E03 in the Library is %q (%+v)", got, imp.Result)
			}
		})
	}
}

// movieWithCopy is a movie with a 1080p Blu-ray copy in the Library, on disk
// too, and a 720p Release the list turned down as no better.
type movieWithCopy struct {
	fixture
	lib, oldPath string
	relID        int64
}

const smallerMovie = "Dune.Part.Two.2024.720p.WEBRip.x264-GRP"

func haveMovie(t *testing.T) movieWithCopy {
	t.Helper()
	m := movieWithCopy{fixture: seed(t, "http://127.0.0.1:1/api")}
	setSetting(t, m.fixture, "import_size_floors", "false")
	err := m.s.Write(context.Background(), func(tx *sql.Tx) error {
		var v mediafiles.Version
		if err := tx.QueryRow("SELECT v.id, v.folder_name, f.path FROM versions v JOIN slots s ON s.version_id = v.id JOIN library_folders f ON f.id = v.library_folder_id WHERE s.id = ?", m.slotID).
			Scan(&v.ID, &v.FolderName, &m.lib); err != nil {
			return err
		}
		rp := v.FolderName + "/" + v.FolderName + " Bluray-1080p.mkv"
		m.oldPath = filepath.Join(m.lib, filepath.FromSlash(rp))
		if err := os.MkdirAll(filepath.Dir(m.oldPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(m.oldPath, []byte("old movie"), 0o644); err != nil {
			return err
		}
		old := "Dune.Part.Two.2024.1080p.BluRay.x264-HOLYARRS"
		fl := &mediafiles.File{SlotIDs: []int64{m.slotID}, VersionID: v.ID, RelativePath: rp, Size: 9, AddedAt: time.Now().Add(-time.Hour),
			Languages: []string{}, MediaInfo: map[string]any{}, ReleaseName: &old, Origin: "imported", PlacedBy: "hardlink", Role: "main", State: "present"}
		if _, err := database.Insert(tx, "files", fl, domain.System); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", fl.ID, m.slotID); err != nil {
			return err
		}
		r := &domain.Release{SourceID: m.srcID, Name: smallerMovie, LinkRef: "http://x/1.torrent", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
			MatchedSlotIDs: []int64{m.slotID}, FoundBy: "hand_search", State: "refused",
			Verdict: map[string]any{"outcome": "refused", "passed": false, "reasons": []any{map[string]any{"step": "better", "rule": "not_better", "effect": "fail", "detail": "not better than the current file"}}}}
		var err error
		m.relID, err = database.Insert(tx, "releases", r, domain.System)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// fetch downloads the chosen Release as one file and imports it.
func (m movieWithCopy) fetch(t *testing.T, relID int64, ch Choice, file string) *mediafiles.Import {
	t.Helper()
	ctx, dl := context.Background(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dl, file), []byte("new movie"), 0o644); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := m.s.Write(ctx, func(tx *sql.Tx) error {
		d := &domain.Downloader{Name: "q", Adapter: "qbittorrent", Protocol: "torrent", URL: "http://q", Category: "holyarrs", PathMap: []domain.PathMap{}, AfterImport: "leave", State: "ok"}
		if _, err := database.Insert(tx, "downloaders", d, domain.System); err != nil {
			return err
		}
		x := &domain.Download{DownloaderID: d.ID, ReleaseID: &relID, SlotIDs: []int64{ch.SlotID}, ExternalID: "abc", Progress: 1, State: "finished",
			FilesSeen: []domain.SeenFile{{Name: file, Size: 9}}, SavePath: dl, StartedBy: domain.System}
		var err error
		if id, err = database.Insert(tx, "downloads", x, domain.System); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE slots SET state = 'downloading', active_download_id = ? WHERE id = ?", id, ch.SlotID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	imp, err := (&importer.Importer{Store: m.s}).Import(ctx, id, false, domain.System)
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// onDisk says what the movie's Slot holds now: "old", "new" or "".
func (m movieWithCopy) onDisk(t *testing.T) string {
	t.Helper()
	var rel string
	if err := m.s.Read().QueryRow("SELECT f.relative_path FROM slots s JOIN files f ON f.id = s.file_id WHERE s.id = ?", m.slotID).Scan(&rel); err != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(m.lib, filepath.FromSlash(rel)))
	if err != nil || len(b) < 3 {
		return ""
	}
	return string(b[:3])
}

// Choose anyway on a movie with a better copy replaces it, as the question
// said, unless the file is worse than the Release's name says or the download
// is of another release.
func TestChooseAnyway_MovieReplacesItsCopy(t *testing.T) {
	for _, c := range []struct {
		name, file string
		other      bool
		want       string
	}{
		{"as named", smallerMovie + ".mkv", false, "new"},
		{"worse than its name", "Dune.Part.Two.2024.480p.WEBRip.x264-GRP.mkv", false, "old"},
		{"another release", smallerMovie + ".mkv", true, "old"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := haveMovie(t)
			sr := &Searcher{Store: m.s}
			if _, err := sr.Choose(context.Background(), m.relID, 0, false, domain.System); err == nil {
				t.Fatal("a release that does not gain was sent without Choose anyway")
			}
			ch, err := sr.Choose(context.Background(), m.relID, 0, true, domain.System)
			if err != nil {
				t.Fatal(err)
			}
			relID := m.relID
			if c.other {
				r := &domain.Release{SourceID: m.srcID, Name: smallerMovie, LinkRef: "http://x/2.torrent", Protocol: "torrent", Flags: []string{}, Parsed: map[string]any{},
					MatchedSlotIDs: []int64{m.slotID}, FoundBy: "hand_search", State: "refused", Verdict: map[string]any{}}
				if err := m.s.Write(context.Background(), func(tx *sql.Tx) error {
					relID, err = database.Insert(tx, "releases", r, domain.System)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			imp := m.fetch(t, relID, ch, c.file)
			if got := m.onDisk(t); got != c.want {
				t.Errorf("the movie's copy is %q, want %q (%+v)", got, c.want, imp.Result)
			}
		})
	}
}
