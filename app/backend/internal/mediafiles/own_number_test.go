package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A padded number that ends one of the show's names is part of that name, not
// an episode's running number: "Agent 007 - The Mission".
func TestParseForShowOwnNumber(t *testing.T) {
	eps := []EpisodeRef{{ItemID: 2, Season: 1, Episode: 2, Absolute: 2}, {ItemID: 7, Season: 1, Episode: 7, Absolute: 7}}
	for _, show := range []TitleRef{
		{ID: 1, Name: "Agent 007"},
		{ID: 1, Name: "Double Oh", Aliases: []string{"Agent 007"}},
	} {
		if p := ParseForShow("Agent 007 - The Mission.mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure); p.IsShow() {
			t.Errorf("show %q: read as %+v, want no episode", show.Name, p.Show)
		}
	}
	// Another show's name keeps its running number.
	p := ParseForShow("Copper Valley 007 - The Mission.mkv", releasename.Hints{}, TitleRef{ID: 1, Name: "Copper Valley"}, nil, OrderAired, eps, NumberingUnsure)
	if p.Show == nil || !slices.Equal(p.Show.Absolute, []int{7}) {
		t.Errorf("Copper Valley: show %+v, want running number 7", p.Show)
	}
	// An alias that ends in a plain number ("Copper Valley 2") does not take
	// the "02" of these names: each is running number 2.
	sequel := TitleRef{ID: 1, Name: "Copper Valley", Aliases: []string{"Copper Valley 2"}}
	for _, name := range []string{"Copper Valley - 02.mkv", "Copper Valley - 02 - The Arrival.mkv", "Copper Valley 02 - The Arrival.mkv"} {
		p := ParseForShow(name, releasename.Hints{}, sequel, nil, OrderAired, eps, NumberingUnsure)
		if p.Show == nil || !slices.Equal(p.Show.Absolute, []int{2}) {
			t.Errorf("%s: show %+v, want running number 2", name, p.Show)
		}
	}
}

// A search reads the names of a show in the library the same way. With no
// such show the number is an episode's, as the name gives nothing else.
func TestParseForLibraryOwnNumber(t *testing.T) {
	h := releasename.Hints{Show: true}
	name := "Agent 007 - The Mission 1080p WEB-DL-GRP"
	if p := ParseForLibrary(name, h, []TitleRef{{ID: 1, Name: "Agent 007", Kind: "show"}}); p.IsShow() {
		t.Errorf("show Agent 007: read as %+v, want no episode", p.Show)
	}
	p := ParseForLibrary(name, h, []TitleRef{{ID: 2, Name: "Agent", Kind: "show"}})
	if p.Show == nil || !slices.Equal(p.Show.Absolute, []int{7}) || p.Title.Value != "Agent" {
		t.Errorf("show Agent: title %q show %+v, want running number 7 of Agent", p.Title.Value, p.Show)
	}
}

// A show whose name goes on after its padded number ("Copper 009: The Call")
// keeps that number too, on import and in a search.
func TestOwnNumberNameGoesOn(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Copper 009: The Call", Kind: "show"}
	eps := []EpisodeRef{{ItemID: 9, Season: 1, Episode: 9, Absolute: 9}}
	name := "[Grp] Copper 009 - The Call [1080p]"
	if p := ParseForShow(name+".mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure); p.Show != nil && len(p.Show.Absolute) > 0 {
		t.Errorf("import: read as %+v, want no running number", p.Show)
	}
	if p := ParseForLibrary(name, releasename.Hints{Show: true}, []TitleRef{show}); p.Show != nil && len(p.Show.Absolute) > 0 {
		t.Errorf("search: title %q show %+v, want no running number", p.Title.Value, p.Show)
	}
}

// Only the padded number is read as part of the name: "Part 1" still gives
// the first episode, as it does for any show.
func TestOwnNumberKeepsPart(t *testing.T) {
	show := TitleRef{ID: 1, Name: "Agent 007", Kind: "show"}
	eps := []EpisodeRef{{ItemID: 1, Season: 1, Episode: 1, Absolute: 1}, {ItemID: 7, Season: 1, Episode: 7, Absolute: 7}}
	p := ParseForShow("Agent 007 - The Mission, Part 1 1080p.mkv", releasename.Hints{}, show, nil, OrderAired, eps, NumberingUnsure)
	if p.Show == nil || !slices.Equal(p.Show.Episodes, []int{1}) || len(p.Show.Absolute) > 0 {
		t.Errorf("read as %+v, want episode 1", p.Show)
	}
}

// A film whose name ends in the number is not a show: the number stays the
// running number of the show named without it.
func TestOwnNumberShowsOnly(t *testing.T) {
	lib := []TitleRef{{ID: 1, Name: "Agent 007", Kind: "movie"}, {ID: 2, Name: "Agent", Kind: "show"}}
	p := ParseForLibrary("Agent 007 - The Mission 1080p WEB-DL-GRP", releasename.Hints{Show: true}, lib)
	if p.Show == nil || !slices.Equal(p.Show.Absolute, []int{7}) {
		t.Errorf("show %+v, want running number 7 of Agent", p.Show)
	}
}
