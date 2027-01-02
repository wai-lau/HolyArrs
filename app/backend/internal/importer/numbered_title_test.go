package importer

import (
	"slices"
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

// A show whose own name ends in a padded number: "Agent 007 - The Mission" names
// no episode. A pack's files are left alone, and a single file takes its episode
// from the grabbed release, as before.
func TestPlanEpisodesShowNamedWithNumber(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Agent 007", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Agent 007"},
		ReleaseName: "Agent.007.S01E03.1080p.WEB-DL-GRP",
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 3, Season: 1, Episode: 3, Absolute: 3, Name: "The Mission"}, SlotID: 3, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 7, Season: 1, Episode: 7, Absolute: 7, Name: "The Return"}, SlotID: 7, Wanted: true},
		}}
	steps := PlanEpisodes([]Candidate{{Path: "/dl/x/Agent 007 - The Mission.mkv", Size: 1 << 30}}, tgt)
	if len(steps) != 1 || steps[0].Method != "hardlink" || len(steps[0].TargetSlotIDs) != 1 || steps[0].TargetSlotIDs[0] != 3 {
		t.Fatalf("one file: steps %+v, want a hardlink to S01E03", steps)
	}
	tgt.ReleaseName = "Agent.007.S01.1080p.WEB-DL-GRP"
	steps = PlanEpisodes([]Candidate{
		{Path: "/dl/x/Agent 007 - The Mission.mkv", Size: 1 << 30},
		{Path: "/dl/x/Agent 007 - The Return.mkv", Size: 1 << 30},
	}, tgt)
	for _, s := range steps {
		if slices.Contains(s.TargetSlotIDs, 7) {
			t.Errorf("pack: %s went to episode 7: %+v", s.SourceFile, s)
		}
	}
}

// "Show 2.05 - Name" gives season 2 and episode 5, not running number 5, so a
// single file still takes its episode from the grabbed release.
func TestPlanEpisodesSeasonBeforeNumber(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley"},
		ReleaseName: "Copper.Valley.S02E05.1080p.WEB-DL-GRP",
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 5, Season: 1, Episode: 5, Absolute: 5, Name: "The Start"}, SlotID: 5, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 25, Season: 2, Episode: 5, Absolute: 15, Name: "The Arrival"}, SlotID: 25, Wanted: true},
		}}
	for _, name := range []string{"Copper Valley 2.05 - The Arrival.mkv", "Copper Valley 2 05 - The Arrival.mkv"} {
		steps := PlanEpisodes([]Candidate{{Path: "/dl/x/" + name, Size: 1 << 30}}, tgt)
		if len(steps) != 1 || steps[0].Method != "hardlink" || !slices.Equal(steps[0].TargetSlotIDs, []int64{25}) {
			t.Errorf("%s: steps %+v, want a hardlink to S02E05", name, steps)
		}
	}
}

// A single file named with a running number takes its episode from the
// grabbed release when that names one: "Copper Valley 05 - Name" of
// S02E05 is not the first season's fifth episode.
func TestPlanEpisodesNumberedSingleFile(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley"},
		ReleaseName: "Copper.Valley.S02E05.1080p.WEB-DL-GRP",
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 5, Season: 1, Episode: 5, Absolute: 5, Name: "The Start"}, SlotID: 5, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 25, Season: 2, Episode: 5, Absolute: 15, Name: "The Arrival"}, SlotID: 25, Wanted: true},
		}}
	for _, name := range []string{"Copper Valley 05 - The Arrival.mkv", "Copper Valley 05 - Night Falls.mkv"} {
		steps := PlanEpisodes([]Candidate{{Path: "/dl/x/" + name, Size: 1 << 30}}, tgt)
		if len(steps) != 1 || steps[0].Method != "hardlink" || !slices.Equal(steps[0].TargetSlotIDs, []int64{25}) {
			t.Errorf("%s: steps %+v, want a hardlink to S02E05", name, steps)
		}
	}
}

// In a pack, a file in another season's folder is not read by its running
// number: "Season 2/Copper Valley 05 - Name" is no first-season episode.
func TestPlanEpisodesNumberedInSeasonFolder(t *testing.T) {
	tgt := ShowTarget{LibraryPath: "/lib", FolderName: "Copper Valley", Order: mediafiles.OrderAired, Show: mediafiles.TitleRef{ID: 1, Name: "Copper Valley"},
		ReleaseName: "Copper.Valley.S01-S02.1080p.WEB-DL-GRP",
		Episodes: []Episode{
			{Ref: mediafiles.EpisodeRef{ItemID: 5, Season: 1, Episode: 5, Absolute: 5, Name: "The Start"}, SlotID: 5, Wanted: true},
			{Ref: mediafiles.EpisodeRef{ItemID: 25, Season: 2, Episode: 5, Absolute: 15, Name: "The Arrival"}, SlotID: 25, Wanted: true},
		}}
	first, second := "/dl/x/Season 1/Copper Valley 05 - The Start.mkv", "/dl/x/Season 2/Copper Valley 05 - Night Falls.mkv"
	steps := PlanEpisodes([]Candidate{{Path: first, Size: 1 << 30}, {Path: second, Size: 2 << 30}}, tgt)
	for _, s := range steps {
		switch s.SourceFile {
		case first:
			if s.Method != "hardlink" || !slices.Equal(s.TargetSlotIDs, []int64{5}) {
				t.Errorf("season 1 file: %+v, want a hardlink to S01E05", s)
			}
		case second:
			if slices.Contains(s.TargetSlotIDs, 5) {
				t.Errorf("season 2 file went to S01E05: %+v", s)
			}
		}
	}
}
