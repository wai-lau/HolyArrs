package shows

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A file in a show's folder that names its season by the season's name is
// linked to that season's episode, not left for a person.
func TestMapEpisodeFilesReadsSeasonNames(t *testing.T) {
	for _, other := range [][]string{nil, {"Bleach Thousand-Year Blood War"}} {
		sh := metadata.Show{Source: "tvdb", Name: "Bleach", OtherNames: other,
			Seasons: []metadata.Season{{Number: 2, Name: "Season 2"}, {Number: 17, Name: "Thousand-Year Blood War"}},
			Episodes: []metadata.Episode{
				{Season: 2, Number: 22, Absolute: 42, Name: "Ulquiorra"}, {Season: 17, Number: 42, Absolute: 408, Name: "Son of Darkness"}}}
		for _, file := range []string{
			"[Knight-Subs] Bleach Thousand-Year Blood War - E42 - Son of Darkness (1080p CR WEB-DL).mkv",
			"[Knight-Subs] Bleach Thousand-Year Blood War - E42v2 - Son of Darkness (1080p CR WEB-DL).mkv",
			"[SubsPlease] Bleach - Thousand-Year Blood War - 42v2 (1080p) [ABCD1234].mkv",
		} {
			got := mapEpisodeFiles([]library.AdoptVideo{{Path: "Bleach/" + file, Size: 1}}, sh, mediafiles.OrderAired)[0]
			if !slices.Equal(got.Keys, [][2]int{{17, 42}}) {
				t.Errorf("other names %v, %q: %v %q", other, file, got.Keys, got.Why)
			}
		}
	}
}

// Files in a folder that count by running numbers after a season's name are
// still left for a person: the name alone does not say how they count.
func TestMapEpisodeFilesLeavesRunningNumbers(t *testing.T) {
	for _, source := range []string{"tvdb", "tmdb"} {
		sh := metadata.Show{Source: source, Name: "Some Show", Seasons: []metadata.Season{{Number: 2, Name: "Rising"}}}
		for n := 1; n <= 36; n++ {
			e := metadata.Episode{Season: 1, Number: n, Name: fmt.Sprintf("Name %d", n)}
			if n > 12 {
				e.Season, e.Number = 2, n-12
			}
			if source == "tvdb" {
				e.Absolute = n
			}
			sh.Episodes = append(sh.Episodes, e)
		}
		var vids []library.AdoptVideo
		for n := 13; n <= 36; n++ {
			vids = append(vids, library.AdoptVideo{Path: fmt.Sprintf("Some Show/[G] Some Show Rising - %d [1080p].mkv", n), Size: 1})
		}
		for _, f := range mapEpisodeFiles(vids, sh, mediafiles.OrderAired) {
			if len(f.Keys) > 0 {
				t.Errorf("%s: %s linked to %v", source, f.Path, f.Keys)
			}
		}
	}
}

// A plain "Show Rising - 03.mkv" is the season's third; a movie and a season
// the show does not have yet are not linked to the season named.
func TestMapEpisodeFilesSeasonNameEdges(t *testing.T) {
	sh := metadata.Show{Source: "tvdb", Name: "Some Show", Seasons: []metadata.Season{{Number: 2, Name: "Rising"}}}
	for n := 1; n <= 24; n++ {
		e := metadata.Episode{Season: 1, Number: n, Absolute: n, Name: fmt.Sprintf("Name %d", n)}
		if n > 12 {
			e.Season, e.Number = 2, n-12
		}
		sh.Episodes = append(sh.Episodes, e)
	}
	for file, want := range map[string][][2]int{
		"Some Show Rising - 03.mkv":               {{2, 3}},
		"Some Show Rising 2 (2021) [1080p].mkv":   nil,
		"Some.Show.Rising.S03E05.1080p.WEB-G.mkv": nil,
		"Some.Show.Rising.S01E05.1080p.WEB-G.mkv": {{1, 5}},
		"Some.Show.Rising.E05.1080p.WEB-G.mkv":    {{2, 5}},
		"Some Show Rising - 15 [1080p].mkv":       nil,
		"[G] Some Show Rising - 05v2 [1080p].mkv": {{2, 5}},
	} {
		got := mapEpisodeFiles([]library.AdoptVideo{{Path: "Some Show/" + file, Size: 1}}, sh, mediafiles.OrderAired)[0]
		if !slices.Equal(got.Keys, want) {
			t.Errorf("%q: %v %q, want %v", file, got.Keys, got.Why, want)
		}
	}
}

// An extra is no episode, so it has no say in how a folder is numbered: one
// whose number runs past the season's end does not make the episodes beside
// it count by running numbers.
func TestFolderNumberingSkipsExtras(t *testing.T) {
	svc, s, tmdb, _ := addShowService(t)
	ctx := context.Background()
	lf := addShowFolder(t, s)
	sh := metadata.Show{Source: "tmdb", Name: "Some Show", Year: 2020, Status: "ended", IDs: map[string]string{"tmdb": "600"},
		Seasons: []metadata.Season{{Number: 1}, {Number: 2, Name: "Rising"}}}
	for n := 1; n <= 24; n++ {
		e := metadata.Episode{Season: 1, Number: n, Name: fmt.Sprintf("Name %d", n), AirDate: tm("2020-01-01T00:00:00Z"), ID: fmt.Sprintf("r-%d", n)}
		if n > 12 {
			e.Season, e.Number = 2, n-12
		}
		sh.Episodes = append(sh.Episodes, e)
	}
	tmdb.set(sh, "tmdb:600")
	writeFile(t, filepath.Join(lf.Path, "Some Show (2020)", "Season 2", "Some Show Rising - 03.mkv"), "three")
	writeFile(t, filepath.Join(lf.Path, "Some Show (2020)", "Extras", "Some Show Rising - 15.mkv"), "e")
	res, err := svc.Adopt(ctx, lf.ID, []library.AdoptChoice{{Folder: "Some Show (2020)", ID: "tmdb:600"}}, domain.System)
	if err != nil || res[0].Error != "" {
		t.Fatalf("adopt %+v %v", res, err)
	}
	var linked string
	if err := s.Read().QueryRow("SELECT f.relative_path FROM slots sl JOIN files f ON f.id = sl.file_id WHERE sl.id = ?",
		episodes(t, s, res[0].TitleID)["S02E03"].SlotID).Scan(&linked); err != nil || linked != "Some Show (2020)/Season 2/Some Show Rising - 03.mkv" {
		t.Errorf("S02E03 has the file %q (%v); unknown %v", linked, err, res[0].Unknown)
	}
}
