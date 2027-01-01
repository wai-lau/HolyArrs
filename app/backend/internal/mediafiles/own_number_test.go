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
