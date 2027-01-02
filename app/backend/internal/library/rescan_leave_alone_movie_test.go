package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// leftAloneMovieNote is a movie whose found file was set to Leave alone while
// a download held the movie, and whose download has since ended.
func leftAloneMovieNote(t *testing.T) (*Service, int64, string, func(string) (linked, dismissed bool)) {
	t.Helper()
	svc, s, id, rel := movieWithFoundCopy(t, "downloading")
	ctx := context.Background()
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	var fileID int64
	if err := s.Read().QueryRow("SELECT id FROM files WHERE relative_path = ? AND origin = 'found'", rel).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DismissLeftover(ctx, id, fileID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE downloads SET state = 'failed'")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	state := func(rel string) (linked, dismissed bool) {
		t.Helper()
		var fileID int64
		var origin string
		if err := s.Read().QueryRow("SELECT id, origin, leftover_dismissed FROM files WHERE relative_path = ?", rel).Scan(&fileID, &origin, &dismissed); err != nil {
			t.Fatal(err)
		}
		sl := slotsOf(t, s, id)[0]
		return origin != "found" || sl.FileID != nil && *sl.FileID == fileID, dismissed
	}
	return svc, id, rel, state
}

// A movie file set to Leave alone stays out: the next scan does not link it,
// as it does not for shows and music.
func TestRescanLeavesMovieFileSetToLeaveAlone(t *testing.T) {
	svc, _, rel, state := leftAloneMovieNote(t)
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	if linked, dismissed := state(rel); linked || !dismissed {
		t.Fatalf("after the scan: linked %v, left alone %v", linked, dismissed)
	}
}

// Another file beside the one left alone is still linked as the movie.
func TestRescanLinksOtherMovieFileBesideOneLeftAlone(t *testing.T) {
	svc, id, rel, state := leftAloneMovieNote(t)
	var lib string
	if err := svc.Store.Read().QueryRow("SELECT path FROM library_folders").Scan(&lib); err != nil {
		t.Fatal(err)
	}
	other := versionsOf(t, svc.Store, id)[0].FolderName + "/Dune.Part.Two.2024.2160p.WEB-DL.H265-GRP.mkv"
	writeFile(t, filepath.Join(lib, filepath.FromSlash(other)), "the movie")
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	if linked, _ := state(other); !linked {
		t.Fatal("the other file was not linked")
	}
	if linked, dismissed := state(rel); linked || !dismissed {
		t.Fatalf("the file left alone: linked %v, left alone %v", linked, dismissed)
	}
	if _, err := os.Stat(filepath.Join(lib, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("the file left alone is gone: %v", err)
	}
}

// When one of two cuts becomes its own Version, the other cut is linked to the
// first Version, unless it was set to Leave alone.
func TestLeftoverVersionLeavesTheOtherCutLeftAlone(t *testing.T) {
	svc, s, id, _, by := twoCuts(t)
	ctx := context.Background()
	intl := by["Dune Part Two (2024) - International Cut.mkv"]
	if err := svc.DismissLeftover(ctx, id, intl.FileID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LeftoverVersion(ctx, id, by["Dune Part Two (2024) - Extended Cut.mkv"].FileID, "", domain.System); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"made a Version", "scanned"} {
		if when == "scanned" {
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
		}
		for _, sl := range slotsOf(t, s, id) {
			if sl.FileID != nil && *sl.FileID == intl.FileID {
				t.Fatalf("%s: the cut left alone was linked", when)
			}
		}
	}
}

// One part of a split movie left alone does not make the other part the
// whole movie: it stays a note and the movie waits in Review.
func TestRescanLeavesAPartBesideOneLeftAlone(t *testing.T) {
	for _, gone := range []string{"Heat.1995.cd1.avi", "Heat.1995.cd2.avi"} {
		t.Run(gone, func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			for i, f := range []string{"Heat.1995.cd1.avi", "Heat.1995.cd2.avi"} {
				writeFile(t, filepath.Join(lf.Path, "Heat (1995)", f), strings.Repeat("x", 100-i))
			}
			svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt %+v %v", res, err)
			}
			id := res[0].TitleID
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			needsParts(t, s, id, 2)
			notes, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found' AND relative_path = ?", "Heat (1995)/"+gone)
			if err != nil || len(notes) != 1 {
				t.Fatalf("note %+v %v", notes, err)
			}
			if err := svc.DismissLeftover(ctx, id, notes[0].ID, true); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			needsParts(t, s, id, 2)
		})
	}
}

// A cut made its own Version beside a split movie, one part of it left alone,
// does not link the other part as the last cut.
func TestLeftoverVersionLeavesAPartBesideOneLeftAlone(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	for f, size := range map[string]int{"Heat.1995.cd1.avi": 100, "Heat.1995.cd2.avi": 99, "Heat.1995.Extended.Cut.avi": 50} {
		writeFile(t, filepath.Join(lf.Path, "Heat (1995)", f), strings.Repeat("x", size))
	}
	svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	id := res[0].TitleID
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	needsParts(t, s, id, 2)
	note := func(name string) int64 {
		t.Helper()
		notes, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found' AND relative_path = ?", "Heat (1995)/"+name)
		if err != nil || len(notes) != 1 {
			t.Fatalf("%s: note %+v %v", name, notes, err)
		}
		return notes[0].ID
	}
	if err := svc.DismissLeftover(ctx, id, note("Heat.1995.cd2.avi"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LeftoverVersion(ctx, id, note("Heat.1995.Extended.Cut.avi"), "", domain.System); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"made a Version", "scanned"} {
		if got := linkedFiles(t, s, id); len(got) != 1 || got[0] != "Heat (1995)/Heat.1995.Extended.Cut.avi" {
			t.Fatalf("%s: linked %v, want only the cut", when, got)
		}
		if _, err := svc.Rescan(ctx, domain.System); err != nil {
			t.Fatal(err)
		}
	}
}

// While the metadata server cannot tell whether "pt1" and "pt2" are two films,
// a part beside one left alone is not linked as the whole movie, by a scan
// or as the last cut.
func TestPartBesideOneLeftAloneWhenMetadataFails(t *testing.T) {
	for _, cut := range []bool{false, true} {
		t.Run(map[bool]string{false: "scan", true: "last cut"}[cut], func(t *testing.T) {
			s := open(t)
			ctx := context.Background()
			lf := addFolder(t, s)
			files := map[string]int{"Heat.1995.pt1.avi": 100, "Heat.1995.pt2.avi": 99}
			if cut {
				files["Heat.1995.Extended.Cut.avi"] = 50
			}
			for f, size := range files {
				writeFile(t, filepath.Join(lf.Path, "Heat (1995)", f), strings.Repeat("x", size))
			}
			svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
			res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
			if err != nil || res[0].Error != "" {
				t.Fatalf("adopt %+v %v", res, err)
			}
			id := res[0].TitleID
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			needsParts(t, s, id, 2)
			note := func(name string) int64 {
				t.Helper()
				notes, err := database.Select[mediafiles.File](ctx, s.Read(), "files", "origin = 'found' AND relative_path = ?", "Heat (1995)/"+name)
				if err != nil || len(notes) != 1 {
					t.Fatalf("%s: note %+v %v", name, notes, err)
				}
				return notes[0].ID
			}
			if err := svc.DismissLeftover(ctx, id, note("Heat.1995.pt2.avi"), true); err != nil {
				t.Fatal(err)
			}
			svc.Metadata = failingTMDB{splitTMDB, "Heat part"}
			want := []string{}
			if cut {
				if _, err := svc.LeftoverVersion(ctx, id, note("Heat.1995.Extended.Cut.avi"), "", domain.System); err != nil {
					t.Fatal(err)
				}
				want = []string{"Heat (1995)/Heat.1995.Extended.Cut.avi"}
			}
			if _, err := svc.Rescan(ctx, domain.System); err != nil {
				t.Fatal(err)
			}
			if got := linkedFiles(t, s, id); !slices.Equal(got, want) {
				t.Fatalf("linked %v, want %v", got, want)
			}
		})
	}
}

// A part noticed only after the other was set to Leave alone sends the movie
// to Review, as the two parts found together do.
func TestLatePartBesideOneLeftAloneGoesToReview(t *testing.T) {
	s, _, id := latePartBesideOneLeftAlone(t, splitTMDB, "Heat.1995.cd1.avi", "Heat.1995.cd2.avi")
	needsParts(t, s, id, 2)
}

// While the metadata server cannot tell whether "pt1" and "pt2" are two
// films, a part noticed late is neither linked nor marked: the next scan that
// gets an answer sends the movie to Review.
func TestLatePartBesideOneLeftAloneWaitsForMetadata(t *testing.T) {
	s, svc, id := latePartBesideOneLeftAlone(t, failingTMDB{splitTMDB, "Heat part"}, "Heat.1995.pt1.avi", "Heat.1995.pt2.avi")
	if sl := slotsOf(t, s, id)[0]; sl.State != mediafiles.SlotWanted || sl.FileID != nil {
		t.Fatalf("slot %s, file %v, want still wanted", sl.State, sl.FileID)
	}
	var reason sql.NullString
	if err := s.Read().QueryRow("SELECT leftover_reason FROM files WHERE relative_path = ?", "Heat (1995)/Heat.1995.pt2.avi").Scan(&reason); err != nil || reason.Valid {
		t.Fatalf("pt2 reason %v %v, want none", reason, err)
	}
	svc.Metadata = splitTMDB
	if _, err := svc.Rescan(context.Background(), domain.System); err != nil {
		t.Fatal(err)
	}
	needsParts(t, s, id, 2)
}

// latePartBesideOneLeftAlone finds a movie in two parts, sets the first to
// Leave alone, and scans again, asking md, as if the second had only just
// come in.
func latePartBesideOneLeftAlone(t *testing.T, md metadata.Provider, first, second string) (*database.Store, *Service, int64) {
	t.Helper()
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	for i, f := range []string{first, second} {
		writeFile(t, filepath.Join(lf.Path, "Heat (1995)", f), strings.Repeat("x", 100-i))
	}
	svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	id := res[0].TitleID
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	needsParts(t, s, id, 2)
	var one, two int64
	for name, dst := range map[string]*int64{first: &one, second: &two} {
		if err := s.Read().QueryRow("SELECT id FROM files WHERE origin = 'found' AND relative_path = ?", "Heat (1995)/"+name).Scan(dst); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := svc.DismissLeftover(ctx, id, one, true); err != nil {
		t.Fatal(err)
	}
	// Back to looking, and the second part not noticed yet: it comes in later.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := mediafiles.MoveSlotTx(tx, slotsOf(t, s, id)[0].ID, mediafiles.SlotWanted, "search again", domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM files WHERE id = ?", two)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	svc.Metadata = md
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	return s, svc, id
}

// A part left alone for another reason than the split (a download held the
// movie when it was found) still counts as a part: the other part and a cut
// found later send the movie to Review, and making the cut its own Version
// does not link the other part as the last cut.
func TestLatePartAndCutBesideOneLeftAloneForAnotherReason(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	lf := addFolder(t, s)
	for f, size := range map[string]int{"Heat.1995.cd1.avi": 100, "Heat.1995.cd2.avi": 99, "Heat.1995.Extended.Cut.avi": 50} {
		writeFile(t, filepath.Join(lf.Path, "Heat (1995)", f), strings.Repeat("x", size))
	}
	svc := &Service{Store: s, Metadata: splitTMDB, Now: func() time.Time { return now }}
	res, err := svc.Adopt(ctx, lf.ID, []AdoptChoice{{Folder: "Heat (1995)", TMDB: "949"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	id := res[0].TitleID
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	note := func(name string) int64 {
		t.Helper()
		var fid int64
		if err := s.Read().QueryRow("SELECT id FROM files WHERE origin = 'found' AND relative_path = ?", "Heat (1995)/"+name).Scan(&fid); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return fid
	}
	cd1 := note("Heat.1995.cd1.avi")
	if err := svc.DismissLeftover(ctx, id, cd1, true); err != nil {
		t.Fatal(err)
	}
	// cd1 was left alone while a download held the movie, and cd2 and the
	// cut were not noticed yet: they come in later.
	if err := s.Write(ctx, func(tx *sql.Tx) error {
		if err := mediafiles.SetLeftoverReason(ctx, tx, cd1, "movie_copy_choice"); err != nil {
			return err
		}
		if err := mediafiles.MoveSlotTx(tx, slotsOf(t, s, id)[0].ID, mediafiles.SlotWanted, "search again", domain.System); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM files WHERE origin = 'found' AND id != ?", cd1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rescan(ctx, domain.System); err != nil {
		t.Fatal(err)
	}
	needsParts(t, s, id, 2)
	if _, err := svc.LeftoverVersion(ctx, id, note("Heat.1995.Extended.Cut.avi"), "", domain.System); err != nil {
		t.Fatal(err)
	}
	if got := linkedFiles(t, s, id); len(got) != 1 || got[0] != "Heat (1995)/Heat.1995.Extended.Cut.avi" {
		t.Fatalf("linked %v, want only the cut", got)
	}
}
