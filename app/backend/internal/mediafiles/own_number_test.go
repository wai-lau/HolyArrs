package mediafiles

import (
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
)

// A padded number that ends one of the show's names is part of that name, not
// an episode's running number: "Agent 007 - The Mission".
func TestParseForShowOwnNumber(t *testing.T) {
	eps := []EpisodeRef{{ItemID: 7, Season: 1, Episode: 7, Absolute: 7}}
	for _, show := range []TitleRef{
		{ID: 1, Name: "Agent 007"},
		{ID: 1, Name: "Double Oh", Aliases: []string{"Agent 007"}},
		{ID: 1, Name: "Agent 7"},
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
}
