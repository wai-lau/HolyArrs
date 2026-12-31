package releasename

import (
	"slices"
	"testing"
)

// A name that holds every episode by running number, or the whole show by
// name, is read as that show's.
func TestWholeRun(t *testing.T) {
	cases := []struct {
		name, kind, title string
		abs               []int
	}{
		{"Copper Valley - All episodes 1-39", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper.Valley.All.Episodes.1-39.DVDRip.x264-X", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper Valley Complete Episodes 1 to 52 1080p", KindAbsolute, "Copper Valley", seq(1, 52)},
		{"Copper Valley Complete 1-39 Episods Some Uploader RG", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper Valley Full 1-26 Episodes 720p", KindAbsolute, "Copper Valley", seq(1, 26)},
		{"Copper Valley All Episodes (1-39)", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper Valley All Episodes 1–39", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper Valley All seasons", KindComplete, "Copper Valley", nil},
		{"Copper Valley All Seasons 1080p", KindComplete, "Copper Valley", nil},
		{"Copper Valley: The Complete Seasons", KindComplete, "Copper Valley", nil},
		// A season before it: that season's episodes, as before.
		{"Copper.Valley.S02.All.Episodes.1-12.1080p-X", KindSeasonPack, "Copper Valley", nil},
		// Seasons named by number are those seasons, not the whole show.
		{"Copper Valley Complete Seasons 1-3", KindMultiSeason, "", nil},
		{"Copper Valley All Seasons S01-S05 1080p", KindMultiSeason, "", nil},
		// Its seasons in brackets are not the whole show either.
		{"Copper Valley Complete Seasons (1-3)", "", "", nil},
		// A show whose own name says so keeps its episode.
		{"For All Seasons S01E02 1080p", KindEpisode, "For All Seasons", nil},
		// Years are not episodes.
		{"Copper Valley All Episodes 1994-1998", KindComplete, "", nil},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Show: true})
		if c.title == "" { // only the kind matters, or that no numbers are read
			if c.kind == KindMultiSeason && r.Kind.Value != c.kind || r.Kind.Value == KindAbsolute || c.kind == "" && r.Kind.Value == KindComplete {
				t.Errorf("%s: read as %s %v", c.name, r.Kind.Value, r.Show)
			}
			continue
		}
		if r.Kind.Value != c.kind || !SameName(c.title, CleanName(r.Title.Value)) { // a trailing ":" is no part of the name
			t.Errorf("%s: kind %s title %q, want %s %q (show %+v)", c.name, r.Kind.Value, r.Title.Value, c.kind, c.title, r.Show)
			continue
		}
		if c.abs != nil && (r.Show == nil || !slices.Equal(r.Show.Absolute, c.abs)) {
			t.Errorf("%s: numbers %+v, want %v", c.name, r.Show, c.abs)
		}
	}
	// A film named so stays a film when no show is judged.
	if r := Parse("A Man for All Seasons 1966 1080p BluRay x264-X", Hints{}); r.Kind.Value != "movie" {
		t.Errorf("film: kind %s (show %+v)", r.Kind.Value, r.Show)
	}
}
