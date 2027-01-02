package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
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
