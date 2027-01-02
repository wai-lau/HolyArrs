package shows

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A featurette named for an episode, in the show's or a season's extras
// folder, is not that episode's file when it can be a clip: it is noted as
// an extra, which holds no episode back from search.
func TestShowExtrasAreNotEpisodes(t *testing.T) {
	for _, extra := range []string{"Extras/S01 - Inside Episode 1.mkv", "Behind.The.Scenes/S01 - Inside Episode 1.mkv", "Season 1/Featurettes/Lab.Show.S01E01.Making.Of.mkv", "Season 1/Trailers/Lab.Show.S01E01.1080p.WEB.mkv"} {
		t.Run(extra, func(t *testing.T) {
			svc, s, _, _ := addShowService(t)
			ctx := context.Background()
			lf := addShowFolder(t, s)
			show := filepath.Join(lf.Path, "Lab Show (2025)")
			writeFile(t, filepath.Join(show, "Season 1", "Lab.Show.S01E02.mkv"), "two")
			writeFile(t, filepath.Join(show, filepath.FromSlash(extra)), strings.Repeat("e", 100))
			p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, lf.ID, "")
			if err != nil {
				t.Fatal(err)
			}
			if c := byFolder(p)["Lab Show (2025)"]; c.Episodes != 1 || whyOf(c.Files, extra) != extraWhy {
				t.Fatalf("plan %+v", c)
			}
			res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
			if err != nil || res[0].Error != "" || res[0].Episodes != 1 || len(res[0].Unknown) != 1 {
				t.Fatalf("adopt %+v %v", res, err)
			}
			for range 2 {
				if _, err := svc.Rescan(ctx, domain.System); err != nil {
					t.Fatal(err)
				}
			}
			if f := episodes(t, s, res[0].TitleID)["S01E01"].State; f == mediafiles.SlotInLibrary || f == mediafiles.SlotBetterWanted {
				t.Errorf("S01E01 took the extra: %s", f)
			}
			if r := reasonOf(t, s, "Lab Show (2025)/"+extra); r != "extra" {
				t.Errorf("the extra's note has the reason %q", r)
			}
			if heldBack(t, s, res[0].TitleID, "S01E01") {
				t.Error("the extra holds S01E01 back from search")
			}
			// Nor is the show read for leftovers that hold episodes back.
			if ls, err := mediafiles.ShowsWithLeftovers(ctx, s.Read(), []string{string(mediafiles.SlotWanted)}, res[0].TitleID, 0); err != nil || len(ls) != 0 {
				t.Errorf("shows with leftovers %+v %v", ls, err)
			}
		})
	}
}

// A full-length episode in an extras folder is still that episode, when the
// show is added and at a rescan: only a video that can be a clip is an extra
// there, as with a bonus video's name.
func TestShowFullLengthEpisodeInExtrasFolder(t *testing.T) {
	for _, rel := range []string{"Season 1/Trailers/Lab.Show.S01E01.1080p.WEB.mkv", "Other/Lab.Show.S01E01.1080p.WEB.mkv"} {
		for _, when := range []string{"add", "rescan"} {
			t.Run(when+" "+rel, func(t *testing.T) {
				svc, s, _, _ := addShowService(t)
				ctx := context.Background()
				lf := addShowFolder(t, s)
				show := filepath.Join(lf.Path, "Lab Show (2025)")
				writeFile(t, filepath.Join(show, "Season 1", "Lab.Show.S01E02.mkv"), "two")
				full := filepath.Join(show, filepath.FromSlash(rel))
				put := func() {
					writeFile(t, full, "e")
					if err := os.Truncate(full, mediafiles.SampleBelow); err != nil {
						t.Fatal(err)
					}
				}
				if when == "add" {
					put()
				}
				res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
				if err != nil || res[0].Error != "" {
					t.Fatalf("adopt %+v %v", res, err)
				}
				if when == "rescan" {
					put()
					for range 2 {
						if _, err := svc.Rescan(ctx, domain.System); err != nil {
							t.Fatal(err)
						}
					}
				}
				if got := linked(t, s, res[0].TitleID, "S01E01"); got != filepath.Base(full) {
					t.Errorf("S01E01 linked to %q", got)
				}
			})
		}
	}
}

// When an episode's own file goes, a rescan leaves the episode missing
// rather than taking its featurette.
func TestShowExtraNotTakenWhenEpisodeFileGoes(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	show := filepath.Join(lf.Path, "Lab Show (2025)")
	own := filepath.Join(show, "Season 1", "Lab.Show.S01E01.mkv")
	writeFile(t, own, strings.Repeat("a", 300))
	writeFile(t, filepath.Join(show, "Season 1", "Lab.Show.S01E02.mkv"), "two")
	writeFile(t, filepath.Join(show, "Extras", "S01 - Inside Episode 1.mkv"), "e")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 2 {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var path string
	linked := func() string {
		path = ""
		_ = s.Read().QueryRow("SELECT f.relative_path FROM files f, slots sl WHERE sl.file_id = f.id AND sl.id = ?",
			episodes(t, s, res[0].TitleID)["S01E01"].SlotID).Scan(&path)
		return path
	}
	if got := linked(); got != "Lab Show (2025)/Season 1/Lab.Show.S01E01.mkv" {
		t.Fatalf("S01E01 linked to %q", got)
	}
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	// The second rescan is the one that could fill the freed episode.
	for range 2 {
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	// The episode keeps its own file, noted as missing.
	if got := linked(); got != "Lab Show (2025)/Season 1/Lab.Show.S01E01.mkv" {
		t.Errorf("S01E01 linked to %q", got)
	}
	var state string
	if err := s.Read().QueryRow("SELECT state FROM files WHERE relative_path = ?", path).Scan(&state); err != nil || state != "missing" {
		t.Errorf("S01E01's file is %q, want missing: %v", state, err)
	}
}

// Only folders inside the show's folder count: a show in a group folder
// named like an extras folder (a genre called Other) is read as usual.
func TestShowInAGroupNamedOther(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	lf := addShowFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Other", "Lab Show (2025)", "Season 1", "Lab.Show.S01E01.mkv"), "one")
	p, err := PlanShowAdoptFrom(context.Background(), s.Read(), svc.Shows, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Other/Lab Show (2025)"]; c.Episodes != 1 {
		t.Errorf("plan %+v", p.Folders)
	}
}

// Specials holds season 0, so a show scan still reads it, though not an
// extras folder inside it.
func TestShowSpecialsStillScanned(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	show := filepath.Join(lf.Path, "Lab Show (2025)")
	writeFile(t, filepath.Join(show, "Specials", "Lab Show - S00E01 - Behind the Lab.mkv"), "s")
	writeFile(t, filepath.Join(show, "Specials", "Extras", "Lab Show - Making Of.mkv"), strings.Repeat("e", 100))
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 1 || len(res[0].Unknown) != 1 || !strings.Contains(res[0].Unknown[0], extraWhy) {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var path string
	if err := s.Read().QueryRow("SELECT f.relative_path FROM files f, slots sl WHERE sl.file_id = f.id AND sl.id = ?",
		episodes(t, s, res[0].TitleID)["S00E01"].SlotID).Scan(&path); err != nil || path != "Lab Show (2025)/Specials/Lab Show - S00E01 - Behind the Lab.mkv" {
		t.Errorf("S00E01 linked to %q %v", path, err)
	}
}

// A specials folder the naming settings call by an extras folder's name
// holds season 0, so it is still read: also a video in it with no season 0
// number, which only the setting keeps.
func TestShowSpecialsFolderSettingStillScanned(t *testing.T) {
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
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Extras", "Lab Show - S00E01 - Behind the Lab.mkv"), "s")
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Extras", "Lab Show - Lab Tour.mkv"), "t")
	p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Lab Show (2025)"]; len(c.Videos) != 2 || c.Episodes != 1 || whyOf(c.Files, "Extras/Lab Show - Lab Tour.mkv") == extraWhy {
		t.Fatalf("plan %+v", c)
	}
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 1 || len(res[0].Unknown) != 1 || strings.Contains(res[0].Unknown[0], extraWhy) {
		t.Fatalf("adopt %+v %v", res, err)
	}
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	if st := episodes(t, s, res[0].TitleID)["S00E01"].State; st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
		t.Errorf("S00E01 is %s", st)
	}
}

// A note an earlier scan made of a featurette, as a video without episode
// numbers or one numbered another way, becomes an extra at the next rescan,
// so the episode it is named for is searched again. The note stays,
// protected or not, so it can still be matched by hand or left alone.
func TestShowExtraNoteBecomesExtra(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	show := filepath.Join(lf.Path, "Lab Show (2025)")
	writeFile(t, filepath.Join(show, "Season 1", "Lab.Show.S01E02.mkv"), "two")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	const note = "Lab Show (2025)/Extras/S01 - Inside Episode 1.mkv"
	const kept = "Lab Show (2025)/Featurettes/S01 - Kept Episode 1.mkv"
	const other = "Lab Show (2025)/Interviews/S01 - Cast Episode 1.mkv"
	var verID int64
	if err := s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ?", res[0].TitleID).Scan(&verID); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		for _, rel := range []string{note, kept, other} {
			writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(rel)), "e")
			reason := "no_episode_numbers"
			if rel == other {
				reason = mediafiles.ReasonNumberedOtherwise
			}
			f := &mediafiles.File{SlotIDs: []int64{}, VersionID: verID, RelativePath: rel, Size: 1, AddedAt: now, Languages: []string{},
				MediaInfo: map[string]any{}, Origin: "found", PlacedBy: "none", Role: "main", State: "present", LeftoverReason: &reason,
				Protected: rel == kept}
			if _, err := database.Insert(tx, "files", f, domain.System); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !heldBack(t, s, res[0].TitleID, "S01E01") {
		t.Fatal("the seeded notes do not hold S01E01")
	}
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{note, kept, other} {
		if r := reasonOf(t, s, rel); r != "extra" {
			t.Errorf("%s has the reason %q", rel, r)
		}
	}
	if heldBack(t, s, res[0].TitleID, "S01E01") {
		t.Error("S01E01 is still held")
	}
}

// The specials folder setting is matched as it is written on disk: a
// character a folder name can't hold is left out there, and here too.
func TestShowSpecialsFolderSettingAsOnDisk(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	ns, err := mediafiles.ReadNaming(ctx, s.Read())
	if err != nil {
		t.Fatal(err)
	}
	ns.SpecialsFolder = "Extras?"
	if err := library.SaveNamingAndRepoint(ctx, s, ns, domain.System); err != nil {
		t.Fatal(err)
	}
	lf := addShowFolder(t, s)
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Extras", "Lab Show - Lab Tour.mkv"), "t")
	p, err := PlanShowAdoptFrom(ctx, s.Read(), svc.Shows, lf.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if c := byFolder(p)["Lab Show (2025)"]; len(c.Videos) != 1 || whyOf(c.Files, "Extras/Lab Show - Lab Tour.mkv") == extraWhy {
		t.Errorf("plan %+v", c)
	}
}

// A special named as a season 0 episode and put in Extras after the show
// was added is linked by a rescan, with the default specials setting.
func TestShowSeasonZeroInExtrasOnRescan(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	show := filepath.Join(lf.Path, "Lab Show (2025)")
	writeFile(t, filepath.Join(show, "Season 1", "Lab.Show.S01E02.mkv"), "two")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	writeFile(t, filepath.Join(show, "Extras", "Lab Show - S00E01 - Behind the Lab.mkv"), "s")
	for range 2 {
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
	}
	if st := episodes(t, s, res[0].TitleID)["S00E01"].State; st != mediafiles.SlotInLibrary && st != mediafiles.SlotBetterWanted {
		t.Errorf("S00E01 is %s", st)
	}
}

// A video in the naming setting's specials folder is no extra, though the
// folder is named Extras: a second copy of a special keeps its own reason.
func TestShowSpecialsFolderSettingNoteKept(t *testing.T) {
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
	extras := filepath.Join(lf.Path, "Lab Show (2025)", "Extras")
	writeFile(t, filepath.Join(extras, "Lab Show - S00E01 - Behind the Lab.mkv"), strings.Repeat("s", 300))
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" || res[0].Episodes != 1 {
		t.Fatalf("adopt %+v %v", res, err)
	}
	// No season 0 number in its name: only the setting keeps it read.
	const copyPath = "Lab Show (2025)/Extras/Lab Show - Behind the Lab (Extended).mkv"
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(copyPath)), "copy")
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	if r := reasonOf(t, s, copyPath); r == "" || r == "extra" {
		t.Error("the copy in the specials folder is noted as an extra")
	}
}

// A featurette an earlier scan linked as an episode's file stays linked: a
// rescan never takes a file from its episode for sitting in an extras
// folder.
func TestShowLinkedExtraStays(t *testing.T) {
	svc, s, _, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	const extra = "Lab Show (2025)/Extras/S01 - Inside Episode 1.mkv"
	writeFile(t, filepath.Join(lf.Path, "Lab Show (2025)", "Season 1", "Lab.Show.S01E02.mkv"), "two")
	writeFile(t, filepath.Join(lf.Path, filepath.FromSlash(extra)), "e")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Lab Show (2025)", ID: "tmdb:100"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var fileID int64
	if err := s.Read().QueryRow("SELECT id FROM files WHERE relative_path = ?", extra).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	slot := episodes(t, s, res[0].TitleID)["S01E01"].SlotID
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE files SET slot_ids = ?, origin = 'adopted', leftover_reason = NULL WHERE id = ?", fmt.Sprintf("[%d]", slot), fileID); err != nil {
			return err
		}
		_, err := tx.Exec("UPDATE slots SET file_id = ?, state = 'in_library' WHERE id = ?", fileID, slot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RescanTitle(ctx, res[0].TitleID, domain.System); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.Read().QueryRow("SELECT f.relative_path FROM files f, slots sl WHERE sl.file_id = f.id AND sl.id = ?", slot).Scan(&got); err != nil || got != extra {
		t.Errorf("S01E01 links %q, want the extra: %v", got, err)
	}
	if r := reasonOf(t, s, extra); r != "" {
		t.Errorf("the linked extra has the reason %q", r)
	}
}

// extraWhy is why a scan leaves a video in an extras folder out of the
// episodes.
const extraWhy = "it is in an extras folder"

// whyOf is why the plan leaves the video at rel (inside the show folder)
// alone, or "" when it is not in files.
func whyOf(files []library.AdoptEpisodeFile, rel string) string {
	for _, f := range files {
		if strings.HasSuffix(f.Path, "/"+rel) {
			return f.Why
		}
	}
	return ""
}

func reasonOf(t *testing.T, s *database.Store, rel string) string {
	t.Helper()
	var r sql.NullString
	if err := s.Read().QueryRow("SELECT leftover_reason FROM files WHERE relative_path = ?", rel).Scan(&r); err != nil {
		t.Fatalf("no row for %s: %v", rel, err)
	}
	return r.String
}

// heldBack says a leftover of the show's main Version holds the episode key
// (S01E01) back from automatic search.
func heldBack(t *testing.T, s *database.Store, titleID int64, key string) bool {
	t.Helper()
	ctx := context.Background()
	var verID int64
	if err := s.Read().QueryRow("SELECT id FROM versions WHERE title_id = ? ORDER BY id LIMIT 1", titleID).Scan(&verID); err != nil {
		t.Fatal(err)
	}
	e := episodes(t, s, titleID)[key]
	var season, number int
	if _, err := fmt.Sscanf(key, "S%02dE%02d", &season, &number); err != nil {
		t.Fatal(err)
	}
	m, err := mediafiles.LeftoverEpisodes(ctx, s.Read(), verID, "", func() ([]mediafiles.EpisodeRef, error) {
		return []mediafiles.EpisodeRef{{ItemID: e.ItemID, Season: season, Episode: number}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m[e.ItemID]
}
