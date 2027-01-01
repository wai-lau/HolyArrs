package importer

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A file named "Show 012 - Episode Name", with no season, goes to the episode
// with that running number and that name. Before, "Part 1" in the name made it
// the show's first episode.
func TestPlanEpisodesNumberedTitle(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley"},
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 1, Season: 1, Episode: 1, Absolute: 1, Name: "Pilot"}, SlotID: 1, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 12, Season: 1, Episode: 12, Absolute: 12, Name: "The Arrival, Part 1"}, SlotID: 12, Wanted: true},
		}}
	steps := PlanEpisodes([]Candidate{{Path: "/dl/x/Copper Valley 012 - The Arrival, Part 1.avi", Size: 1 << 30}}, tgt)
	if len(steps) != 1 || steps[0].Method != "hardlink" || len(steps[0].TargetSlotIDs) != 1 || steps[0].TargetSlotIDs[0] != 12 {
		t.Fatalf("steps %+v", steps)
	}
}
