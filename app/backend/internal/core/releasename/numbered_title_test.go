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
	}
	for _, c := range cases {
		r := Parse(c.name, Hints{Show: true})
		if r.Kind.Value != KindAbsolute || r.Show == nil || !slices.Equal(r.Show.Absolute, []int{c.abs}) ||
			!SameName(c.title, CleanName(r.Title.Value)) {
			t.Errorf("%s: kind %s title %q show %+v, want running number %d of %q",
				c.name, r.Kind.Value, r.Title.Value, r.Show, c.abs, c.title)
		}
	}
	// Not this form: no zero before the number (part of the name), a number
	// after the dash (a range), a word that says what the number counts, or a
	// season and episode given.
	keep := []struct{ name, wantKind string }{
		{"Copper Valley Season 01 - The Beginning.mkv", KindSeasonPack},
		{"Copper Valley S02E05 - 005 - The Leap.mkv", KindEpisode},
	}
	for _, c := range keep {
		if r := Parse(c.name, Hints{Show: true}); r.Kind.Value != c.wantKind {
			t.Errorf("%s: kind %s show %+v, want %s", c.name, r.Kind.Value, r.Show, c.wantKind)
		}
	}
	never := []struct {
		name string
		n    int
	}{
		{"The 100 - Pilot.mkv", 100},
		{"Copper 01 - 12 1080p", 1},
		{"Copper Valley Part 01 - Arrival.mkv", 1},
		{"Copper Valley Vol 01 - Arrival.mkv", 1},
		{"Copper Valley 000 - Unaired.mkv", 0},
		{"Copper Valley S01 001 - The Arrival.avi", 1},
		{"Copper Valley 001 & 002 - The Arrival.avi", 2},
	}
	for _, c := range never {
		if r := Parse(c.name, Hints{Show: true}); r.Kind.Value == KindAbsolute && r.Show != nil && slices.Contains(r.Show.Absolute, c.n) {
			t.Errorf("%s: read as running number %v", c.name, r.Show.Absolute)
		}
	}
	// Two numbers joined before the name are a range, read as before.
	if r := Parse("Copper Valley - 001 - 002 - The Arrival.avi", Hints{Show: true}); r.Show == nil || !slices.Equal(r.Show.Absolute, []int{1, 2}) {
		t.Errorf("a range: show %+v, want running numbers 1 and 2", r.Show)
	}
	// Outside a show search the name is left as it was: a film may be named so.
	if r := Parse("Agent 007 - The Mission.mkv", Hints{}); r.Kind.Value == KindAbsolute {
		t.Errorf("film: read as running number %+v", r.Show)
	}
}
