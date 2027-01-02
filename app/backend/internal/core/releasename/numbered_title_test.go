package releasename

import (
	"slices"
	"testing"
)

// An episode file named "Show 001 - Episode Name", with no season, is read as
// that running number of the show.
func TestNumberedTitle(t *testing.T) {
	cases := []struct {
		name  string
		abs   int
		title string
	}{
		{"Copper Valley 001 - The Arrival, Part 1.avi", 1, "Copper Valley"},
		{"Copper Valley 002 - The Arrival, Part 2.avi", 2, "Copper Valley"},
		{"Copper Valley 003 - Under The Bridge eng.avi", 3, "Copper Valley"},
		{"Copper Valley 019- The Night Runner.avi", 19, "Copper Valley"},
		{"Copper Valley 039 - Last Light.avi", 39, "Copper Valley"},
		{"Copper Valley 07 - Seven.mkv", 7, "Copper Valley"},
		{"Copper Valley 0112 - Long Runner.mkv", 112, "Copper Valley"},
		{"Copper Valley 001 – The Arrival.avi", 1, "Copper Valley"},
		{"Copper Valley 001 — The Arrival.avi", 1, "Copper Valley"},
		{"Copper Valley 001v2 - The Arrival.avi", 1, "Copper Valley"},
		{"Copper Valley 012 - The Arrival (2004).avi", 12, "Copper Valley"},
		{"Copper Valley (2004) 012 - The Arrival.avi", 12, "Copper Valley"},
		{"Copper.Valley.012.-.The.Arrival.1080p.WEB-DL-X", 12, "Copper Valley"},
		{"Copper Valley 012 -The Arrival.mkv", 12, "Copper Valley"},
		{"Copper Valley 012 - 'Quoted' Name.mkv", 12, "Copper Valley"},
		{"Copper Valley 012 - ...And Then.mkv", 12, "Copper Valley"},
		{"Copper.Valley.012.-.Pilot.mkv", 12, "Copper Valley"},
		{"Copper_Valley_012_-_Pilot.1080p.mkv", 12, "Copper Valley"},
		{"Copper Valley 012 - Season of Rain.mkv", 12, "Copper Valley"},
		{"Mister Ed 012 - The Arrival, Part 1.avi", 12, "Mister Ed"},
		{"The Jungle Book 012 - Name.avi", 12, "The Jungle Book"},
		{"Agent 007 - The Mission.mkv", 7, "Agent"}, // the importer knows the show and its name
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Show: true})
		if r.Kind.Value != KindAbsolute || r.Show == nil || !slices.Equal(r.Show.Absolute, []int{c.abs}) ||
			!SameName(c.title, CleanName(r.Title.Value)) {
			t.Errorf("%s: kind %s title %q show %+v, want running number %d of %q",
				c.name, r.Kind.Value, r.Title.Value, r.Show, c.abs, c.title)
		}
	}
	// A season or an episode named another way is read as before: a word
	// before the number says it counts seasons, or the name holds a season or
	// an episode. Dots stand for spaces.
	keep := []struct{ name, wantKind string }{
		{"Copper Valley Season 01 - The Beginning.mkv", KindSeasonPack},
		{"Copper.Valley.Season.01.-.The.Beginning.1080p.WEB-X", KindSeasonPack},
		{"Copper Valley Saison 01 - Le Debut.mkv", KindSeasonPack},
		{"Copper.Valley.Saison.01.-.Le.Debut.mkv", KindSeasonPack},
		{"Copper Valley Staffel 01 - Der Anfang.mkv", KindSeasonPack},
		{"Шоу Сезон 01 - Начало", KindSeasonPack},
		{"Copper Valley 05 - S2.mkv", KindSeasonPack},
		{"Copper Valley 05 - Season 2.mkv", KindSeasonPack},
		{"Copper Valley 05 - Saison 2.mkv", KindSeasonPack},
		{"Шоу 05 - Сезон 2", KindSeasonPack},
		{"Copper Valley 02 - E05.mkv", KindEpisode},
		{"Copper Valley 02 - Ep05.mkv", KindEpisode},
		{"Copper Valley 02 - Episode 05 - Name.mkv", KindEpisode},
		{"Copper Valley Part 01 - Arrival.mkv", KindEpisode},
		{"Copper.Valley.Part.01.-.Arrival.mkv", KindEpisode},
	}
	for _, c := range keep {
		if r := Parse(c.name, Hints{Show: true}); r.Kind.Value != c.wantKind {
			t.Errorf("%s: kind %s show %+v, want %s", c.name, r.Kind.Value, r.Show, c.wantKind)
		}
	}
	// A number written any other way wins, wherever it stands: the padded
	// number is then part of the show's name ("Cyborg 009").
	other := []struct {
		name, kind string
		n          int // the running number, episode or season read
	}{
		{"Cyborg 009 - Call of Justice - 05 [1080p]", KindAbsolute, 5},
		{"[Grp] Cyborg 009 - Call of Justice 05 [1080p]", KindAbsolute, 5},
		{"Cyborg 009 - Call of Justice E05", KindEpisode, 5},
		{"Cyborg 009 - Call of Justice S02 1080p", KindSeasonPack, 2},
		{"Copper Valley - 05 - Mission 01 - Name", KindAbsolute, 5},
	}
	for _, c := range other {
		r := Parse(c.name, Hints{Show: true})
		var got []int
		if r.Show != nil {
			got = map[string][]int{KindAbsolute: r.Show.Absolute, KindEpisode: r.Show.Episodes, KindSeasonPack: r.Show.Seasons}[c.kind]
		}
		if r.Kind.Value != c.kind || !slices.Equal(got, []int{c.n}) {
			t.Errorf("%s: kind %s show %+v, want %s %d", c.name, r.Kind.Value, r.Show, c.kind, c.n)
		}
	}
	// Not a running number: no zero before it (part of the name), a number
	// after the dash (a range), a word before it that says what it counts, a
	// bare number before it (a season), or two numbers joined. The kind, where
	// given, stays as it was.
	never := []struct {
		name, kind string
		n          int
	}{
		{"The 100 - Pilot.mkv", "movie", 100},
		{"Copper 01 - 12 1080p", "", 1},
		{"Copper Valley Vol 01 - Arrival.mkv", "movie", 1},
		{"Copper.Valley.Vol.01.-.Arrival.mkv", "movie", 1},
		{"Copper Valley 000 - Unaired.mkv", "movie", 0},
		{"Copper Valley S01 001 - The Arrival.avi", KindSeasonPack, 1},
		{"Copper Valley 001 & 002 - The Arrival.avi", "movie", 2},
		{"Copper.Valley.001.&.002.-.The.Arrival.avi", "movie", 2},
		{"Copper Valley 012, 013 - The Arrival.avi", "movie", 13},
		{"Copper.Valley.012,.013.-.The.Arrival.avi", "movie", 13},
		{"Copper Valley 012 and 013 - The Arrival.avi", "movie", 13},
		{"Copper Valley NCOP 01 - Opening.mkv", "movie", 1},
		{"Copper.Valley.NCOP.01.-.Opening.mkv", "movie", 1},
		{"Copper Valley ED 01 - Ending.mkv", "movie", 1},
		{"Copper Valley Chapter 01 - Arrival.mkv", "movie", 1},
		{"Copper.Valley.Chapter.01.-.Arrival.mkv", "movie", 1},
		{"Copper Valley Řada 01 - Name.mkv", "", 1},
		{"Copper Valley PV 01 - Trailer.mkv", "movie", 1},
		{"Copper Valley CM 01 - Name.mkv", "movie", 1},
		{"Copper Valley Menu 01 - Name.mkv", "movie", 1},
		{"Copper Valley 001 to 002 - Name.mkv", "movie", 2},
		{"Copper Valley 2.05 - The Arrival.mkv", "", 5},
		{"Copper Valley 2 05 - The Arrival.mkv", "", 5},
	}
	for _, c := range never {
		r := Parse(c.name, Hints{Show: true})
		if r.Kind.Value == KindAbsolute && r.Show != nil && slices.Contains(r.Show.Absolute, c.n) || c.kind != "" && r.Kind.Value != c.kind {
			t.Errorf("%s: kind %s show %+v, want %s and not running number %d", c.name, r.Kind.Value, r.Show, c.kind, c.n)
		}
	}
	// Two numbers joined before the name are a range, read as before.
	if r := Parse("Copper Valley - 001 - 002 - The Arrival.avi", Hints{Show: true}); r.Show == nil || !slices.Equal(r.Show.Absolute, []int{1, 2}) {
		t.Errorf("a range: show %+v, want running numbers 1 and 2", r.Show)
	}
	// Outside a show search the name is left as it was: a film may be named so,
	// also with a group in brackets in front.
	for _, name := range []string{"Agent 007 - The Mission.mkv", "[Grp] Agent 007 - The Mission (1995) [1080p]"} {
		if r := Parse(name, Hints{}); r.Kind.Value == KindAbsolute {
			t.Errorf("film %s: read as running number %+v", name, r.Show)
		}
	}
	if r := Parse("Agent.007.-.GRP.mkv", Hints{}); r.Group.Value != "GRP" {
		t.Errorf("film: group %q, want GRP", r.Group.Value)
	}
}

// The tags and the version after "Show 001 - Name" are read as they are after
// "Show - 001 - Name".
func TestNumberedTitleTags(t *testing.T) {
	for _, c := range []struct{ name, source, codec, audio string }{
		{"Copper Valley 012 - Pilot WEB-DL x265 AAC", "web_dl", "h265", "aac"},
		{"[Grp] Copper Valley 05 - Title [BD][FLAC]", "bluray", "", "flac"},
	} {
		r := Parse(c.name, Hints{Show: true})
		if r.Kind.Value != KindAbsolute || r.Source.Value != c.source || r.Codec.Value != c.codec || r.Audio.Format != c.audio {
			t.Errorf("%s: kind %s source %q codec %q audio %q, want %s %s %s",
				c.name, r.Kind.Value, r.Source.Value, r.Codec.Value, r.Audio.Format, c.source, c.codec, c.audio)
		}
	}
	for _, name := range []string{"Copper Valley 01v2 - The Arrival.mkv", "Copper Valley - 01v2 - The Arrival.mkv"} {
		if r := Parse(name, Hints{Show: true}); r.Fix != 1 {
			t.Errorf("%s: fix %d, want 1 (the second version)", name, r.Fix)
		}
	}
}

// A show's name may end in a bare number: only a two-digit number after one
// is a season's episode ("Copper Valley 2 05 - Name"), so "Copper 5 012 -
// Name" is running number 12 of "Copper 5".
func TestNumberedTitleAfterNameNumber(t *testing.T) {
	p := Parse("Copper 5 012 - The Arrival.mkv", Hints{Show: true})
	if p.Show == nil || !slices.Equal(p.Show.Absolute, []int{12}) || p.Title.Value != "Copper 5" {
		t.Errorf("title %q show %+v, want running number 12 of Copper 5", p.Title.Value, p.Show)
	}
}

// NumberInName reads the padded number as part of the show's name and
// nothing else differently: "Part 1" is still the first episode.
func TestNumberInNameHint(t *testing.T) {
	name := "Agent 007 - The Mission, Part 1 1080p.mkv"
	p := Parse(name, Hints{Show: true, NumberInName: true})
	if p.Show == nil || !slices.Equal(p.Show.Episodes, []int{1}) || len(p.Show.Absolute) > 0 {
		t.Errorf("show %+v, want episode 1", p.Show)
	}
	if p := Parse("Agent 007 - The Mission.mkv", Hints{Show: true, NumberInName: true}); p.IsShow() {
		t.Errorf("show %+v, want no episode", p.Show)
	}
}
