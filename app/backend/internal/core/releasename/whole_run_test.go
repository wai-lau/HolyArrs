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
		{"Copper Valley All Eps. 1-26 720p", KindAbsolute, "Copper Valley", seq(1, 26)},
		{"Copper Valley All Episodes: 1-39 720p", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Copper Valley All Episodes 1-39v2 720p", KindAbsolute, "Copper Valley", seq(1, 39)},
		{"Parts Unknown Complete Episodes 1-50 1080p", KindAbsolute, "Parts Unknown", seq(1, 50)},
		{"Book Club All Episodes 1-10", KindAbsolute, "Book Club", seq(1, 10)},
		{"The Seasons Complete Episodes 1-12", KindAbsolute, "The Seasons", seq(1, 12)},
		{"Copper Valley All seasons", KindComplete, "Copper Valley", nil},
		{"Copper Valley All Seasons 1080p", KindComplete, "Copper Valley", nil},
		{"Copper Valley: The Complete Seasons", KindComplete, "Copper Valley", nil},
		{"Copper Valley Complete All Seasons 1080p", KindComplete, "Copper Valley", nil},
		// "Complete Series" is read first, as before.
		{"Copper Valley Complete Series All Episodes 1-39", KindComplete, "Copper Valley", nil},
		// A season or an episode anywhere in the name wins. A title "" is not
		// checked: the words before a season stay in it, as before.
		{"Copper.Valley.S02.All.Episodes.1-12.1080p-X", KindSeasonPack, "Copper Valley", nil},
		{"Copper.Valley.Season.2.All.Episodes.1-12.1080p", KindSeasonPack, "Copper Valley", nil},
		{"Copper Valley Saison 2 Complete Episodes 1-12", KindSeasonPack, "Copper Valley", nil},
		{"Copper Valley All Episodes 1-12 S02 1080p", KindSeasonPack, "", nil},
		{"Copper Valley All Seasons S01 1080p", KindSeasonPack, "", nil},
		{"Copper Valley S02 All Seasons", KindSeasonPack, "Copper Valley", nil},
		{"For All Seasons S02 1080p", KindSeasonPack, "For All Seasons", nil},
		{"For All Seasons S01E02 1080p", KindEpisode, "For All Seasons", nil},
		{"[Grp] For All Seasons - 05 [1080p]", KindAbsolute, "For All Seasons", []int{5}},
		{"Copper Valley All Seasons S01-S05 1080p", KindMultiSeason, "", nil},
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Show: true})
		if r.Kind.Value != c.kind || c.title != "" && !SameName(c.title, CleanName(r.Title.Value)) { // a trailing ":" is no part of the name
			t.Errorf("%s: kind %s title %q, want %s %q (show %+v)", c.name, r.Kind.Value, r.Title.Value, c.kind, c.title, r.Show)
			continue
		}
		if c.abs != nil && (r.Show == nil || !slices.Equal(r.Show.Absolute, c.abs)) {
			t.Errorf("%s: numbers %+v, want %v", c.name, r.Show, c.abs)
		}
	}
	// Not the whole run or the whole show: years, two runs, seasons by number.
	never := []struct{ name, notKind string }{
		{"Copper Valley All Episodes 1994-1998", KindAbsolute},
		{"Copper Valley All Episodes 1-13 and 14-26", KindAbsolute},
		{"Copper Valley All Episodes 1-13 + 14-26", KindAbsolute},
		{"Copper.Valley.All.Episodes.1-13.&.14-26", KindAbsolute},
		{"Copper.Valley.All.Episodes.1-13.and.14-26", KindAbsolute},
		{"Copper Valley 2nd Season All Episodes 1-12", KindAbsolute},
		{"Copper Valley Cours 2 All Episodes 13-24", KindAbsolute},
		{"Copper Valley Vol.2 All Episodes 1-12", KindAbsolute},
		{"Copper Valley Series II All Episodes 1-12", KindAbsolute},
		{"Copper Valley Series 2 All Episodes 1-12", KindAbsolute},
		{"Copper Valley Second Season All Episodes 1-12", KindAbsolute},
		{"Copper Valley Vol 2 All Episodes 1-12", KindAbsolute},
		{"Copper Valley Complete Seasons 1-3", KindComplete},
		{"Copper Valley Complete Seasons (1-3)", KindComplete},
		{"Copper Valley Complete Seasons I-V", KindComplete},
		{"Copper Valley All Seasons - 1-5", KindComplete},
	}
	for _, c := range never {
		if r := Parse(c.name, Hints{Show: true}); r.Kind.Value == c.notKind {
			t.Errorf("%s: read as %s %+v", c.name, r.Kind.Value, r.Show)
		}
	}
	// A film named so stays a film when no show is judged.
	if r := Parse("A Man for All Seasons 1966 1080p BluRay x264-X", Hints{}); r.Kind.Value != "movie" {
		t.Errorf("film: kind %s (show %+v)", r.Kind.Value, r.Show)
	}
	// The tags after the run are read.
	r := Parse("Copper Valley All Episodes 1-39 1080p WEB-DL x265 German", Hints{Show: true})
	if r.Resolution.Value != 1080 || r.Source.Value != "web_dl" || r.Codec.Value != "h265" || !slices.Contains(r.Languages, "de") {
		t.Errorf("tags: resolution %d source %q codec %q languages %v", r.Resolution.Value, r.Source.Value, r.Codec.Value, r.Languages)
	}
}
