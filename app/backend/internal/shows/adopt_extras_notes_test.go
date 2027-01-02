package shows

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// adoptLabShowWithNotes adopts the lab show with S01E02 on disk and seeds
// found notes on its Version, each written to disk too. It returns the
// title and Version ids.
func adoptLabShowWithNotes(t *testing.T, svc *Service, s *database.Store, lf mediafiles.LibraryFolder, reason string, notes ...string) (int64, int64) {
	t.Helper()
	return adoptShowWithNotes(t, svc, s, lf, "Lab Show (2025)", reason, notes...)
}

// adoptShowWithNotes is adoptLabShowWithNotes with the show in folder.
func adoptShowWithNotes(t *testing.T, svc *Service, s *database.Store, lf mediafiles.LibraryFolder, folder, reason string, notes ...string) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(folder), "Season 1", "Lab.Show.S01E02.mkv"), "two")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: folder, ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var verID int64
	if err := s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ?", res[0].TitleID).Scan(&verID); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, rel := range notes {
			writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "n")
			why := reason
			f := &mediafiles.File{SlotIDs: []int64{}, VersionID: verID, RelativePath: rel, Size: 1, AddedAt: now, Languages: []string{},
				MediaInfo: map[string]any{}, Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &why}
			if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return res[0].TitleID, verID
}

func notePaths(t *testing.T, s *database.Store, verID int64) map[string]bool {
	t.Helper()
	notes, err := mediafiles.FoundNotes(context.Background(), s.Read(), verID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, n := range notes {
		out[n.Path] = true
	}
	return out
}

// A second copy's featurette is noted as an extra on the copy's Version, as
// in the show's own folder.
func TestShowSecondCopyExtraNoted(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.mkv"), "one")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	other := addShowFolder(t, s)
	writeFile(t, filepath.Join(other.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.720p.mkv"), "copy")
	const extra = "Lab Show (2025)/Extras/S01 - Inside Episode 2.mkv"
	writeFile(t, filepath.Join(other.Path, filepath.FromSlash(extra)), "e")
	if err := svc.AdoptVersion(ctx, other, res[0].TitleID, "Lab Show (2025)", false, domain.System); err != nil {
		t.Fatal(err)
	}
	if r := reasonOf(t, s, extra); r != "extra" {
		t.Errorf("the second copy's featurette has the reason %q", r)
	}
	var linked int
	if err := s.Read().QueryRow("SELECT count(*) FROM slots sl JOIN files f ON f.id = sl.file_id WHERE f.relative_path = ?", extra).Scan(&linked); err != nil || linked != 0 {
		t.Errorf("the featurette fills %d episodes: %v", linked, err)
	}
}

// A second folder of a show in the same Library folder is noted on the
// show's Version. Its older notes of extras become extras when that folder is
// scanned again, as adopting it does.
func TestShowSecondFolderNoteBecomesExtra(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	const extra = "Lab Show copy/Extras/S01 - Inside Episode 1.mkv"
	id, _ := adoptLabShowWithNotes(t, svc, s, lf, "no_episode_numbers", extra)
	var copies *library.ExtraCopiesError
	if err := svc.AdoptVersion(ctx, lf, id, "Lab Show copy", false, domain.System); err != nil && !errors.As(err, &copies) {
		t.Fatal(err)
	}
	if r := reasonOf(t, s, extra); r != "extra" {
		t.Errorf("the note has the reason %q", r)
	}
	if heldBack(t, s, id, "S01E01") {
		t.Error("the note holds S01E01 back from search")
	}
}

// While a show waits for its seasons, an extra seen for the first time does
// not end the wait: the waiting files may be gone for a while (a drive that
// is off), and are placed by their numbers once they are back.
func TestShowSeasonsWaitOutlivesANewExtra(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	episode := filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E02.mkv")
	writeFile(t, episode, "two")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100", SeasonsDiffer: true}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	if err := os.Remove(episode); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Extras", "S01 - Inside Episode 1.mkv"), "e")
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	if w := mediafiles.SeasonsDiffer(ctx, s.Read(), res[0].TitleID); w != 1 {
		t.Errorf("the show stopped waiting for its seasons (%d)", w)
	}
}

// A move from another app adopts a show's folder, then places its files by
// the old app's episode list. The list still places an extra the old app
// holds as an episode, like a special kept in Extras, and an extra it does
// not name stays an extra.
func TestShowExtraPlacedByOldEpisodes(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	const special, other = "Lab Show (2025)/Extras/S01 - Inside Episode 1.mkv", "Lab Show (2025)/Extras/Lab Show - Bloopers.mkv"
	for _, rel := range []string{special, other} {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "e")
	}
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E02.mkv"), "two")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 1 {
		t.Fatalf("adopt %+v %v", res, err)
	}
	id := res[0].TitleID
	old := map[string][]library.OldEpisode{"S01 - Inside Episode 1.mkv": {{Season: 0, Number: 1, AirDate: "2025-03-01", Title: "Behind the Lab"}}}
	if placed, _, err := svc.PlaceByOldEpisodes(ctx, id, lf.ID, "Lab Show (2025)", old, true, domain.System); err != nil || placed != 1 {
		t.Fatalf("placed %d: %v", placed, err)
	}
	if st := episodes(t, s, id)["S00E01"].State; st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
		t.Errorf("S00E01 is %q, want the special", st)
	}
	if r := reasonOf(t, s, other); r != "extra" {
		t.Errorf("the other extra has the reason %q", r)
	}
}

// A show whose seasons the old app numbers otherwise waits for the person to
// place its files, but its extras do not wait: no numbers place them, so
// they hold no episode back from search. A short video named as a bonus
// video is such an extra too, wherever it sits.
func TestShowExtraWithSeasonsDiffer(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	const episode = "Lab Show (2025)/Season 1/Lab.Show.S01E02.mkv"
	extras := []string{"Lab Show (2025)/Extras/S01 - Inside Episode 1.mkv", "Lab Show (2025)/Season 1/Lab.Show.S01E01.Trailer.mkv"}
	for _, rel := range append([]string{episode}, extras...) {
		writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "e")
	}
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100", SeasonsDiffer: true}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	for range 2 { // the add, then a rescan
		for _, extra := range extras {
			if r := reasonOf(t, s, extra); r != "extra" {
				t.Errorf("%s has the reason %q", extra, r)
			}
		}
		if r := reasonOf(t, s, episode); r != seasonsDiffer {
			t.Errorf("the episode has the reason %q", r)
		}
		if heldBack(t, s, res[0].TitleID, "S01E01") {
			t.Error("the extra holds S01E01 back from search")
		}
		if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
			t.Fatal(err)
		}
	}
}

// A show waits to place its files while an old app numbers its seasons
// another way. When a rescan turns the last waiting note, an extra's, into
// an extra, the show stops waiting.
func TestShowSeasonsWaitEndsWithTheLastExtraNote(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	const extra = "Lab Show (2025)/Extras/S01 - Inside Episode 1.mkv"
	id, _ := adoptLabShowWithNotes(t, svc, s, lf, seasonsDiffer, extra)
	if err := s.Write(ctx, func(tx *sql.Tx) error { return mediafiles.MarkSeasonsDifferTx(ctx, tx, id) }); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(ctx, id, domain.System); err != nil {
		t.Fatal(err)
	}
	if r := reasonOf(t, s, extra); r != "extra" {
		t.Errorf("the note has the reason %q", r)
	}
	if w := mediafiles.SeasonsDiffer(ctx, s.Read(), id); w == 1 {
		t.Error("the show still waits for its seasons")
	}
}

// An old app may keep its specials in a folder named like an extras folder,
// and an import adopts the shows before it moves the naming settings: a
// video named as a season 0 episode there is still read and linked.
func TestShowSeasonZeroInExtrasRead(t *testing.T) {
	for _, name := range []string{"Lab Show - S00E01 - Behind the Lab.mkv", "Lab Show - 0x01 - Behind the Lab.mkv"} {
		t.Run(name, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Extras", name), "s")
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
			if err != nil || res[0].Error != "" || res[0].Episodes != 1 {
				t.Fatalf("adopt %+v %v", res, err)
			}
			if st := episodes(t, s, res[0].TitleID)["S00E01"].State; st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
				t.Errorf("S00E01 is %s", st)
			}
		})
	}
}

// Which videos a rescan notes as extras depends on the specials folder
// setting: when the settings cannot be read the rescan fails and leaves the
// notes as they were, never guessing the default.
func TestShowRescanStopsWhenSettingsFail(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	ns, err := mediafiles.ReadNaming(ctx, s.Read())
	if err != nil {
		t.Fatal(err)
	}
	ns.SpecialsFolder = "Extras"
	if err := library.SaveNamingAndRepoint(ctx, s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	lf := addShowFolder(t, s)
	const note = "Lab Show (2025)/Extras/Lab Show - Behind the Lab.mkv"
	id, verID := adoptLabShowWithNotes(t, svc, s, lf, "no_episode_numbers", note)
	rename := func(from, to string) {
		t.Helper()
		if err := s.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec("ALTER TABLE " + from + " RENAME TO " + to)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	rename("settings", "settings_away")
	_, err = svc.RescanTitle(ctx, id, domain.System)
	rename("settings_away", "settings")
	if err == nil {
		t.Error("the rescan went on without the settings")
	}
	if !notePaths(t, s, verID)[note] {
		t.Error("the note in the specials folder was dropped")
	}
	if r := reasonOf(t, s, note); r != "no_episode_numbers" {
		t.Errorf("the note in the specials folder has the reason %q", r)
	}
}
