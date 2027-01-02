package shows

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// leaveBonus takes the episodes back from a file on disk named as a bonus
// video, see importer.BonusVideo.
func (x *episodeIndex) leaveBonus(m fileMatch, sh metadata.Show, rel string, dir []string) fileMatch {
	if len(dir) == 0 || len(m.idx) == 0 {
		return m
	}
	file := filepath.Join(dir[0], filepath.FromSlash(rel))
	if !importer.BonusWord(file) {
		return m
	}
	key := x.key(m.idx[0])
	i := slices.IndexFunc(sh.Episodes, func(e metadata.Episode) bool { return e.Season == key[0] && e.Number == key[1] })
	if i < 0 {
		return m
	}
	e := sh.Episodes[i]
	if !importer.BonusByName(e.Season, releasename.SourceForm(e.Name).Plain == "", e.Runtime) ||
		!importer.BonusVideo(file, showFileNames(sh), cmp.Or(e.Runtime, sh.Runtime)) {
		return m
	}
	return fileMatch{why: importer.BonusNote}
}

// addRunningTimes adds the stored running times to a show read back.
func addRunningTimes(sh *metadata.Show, t mediafiles.Title, items []mediafiles.Item) {
	sh.Runtime = t.RuntimeMinutes
	for _, it := range items {
		if it.Runtime == nil || it.Numbers.Season == nil || it.Numbers.Episode == nil {
			continue
		}
		for i := range sh.Episodes {
			if e := &sh.Episodes[i]; e.Season == *it.Numbers.Season && e.Number == *it.Numbers.Episode {
				e.Runtime = *it.Runtime
			}
		}
	}
}

// seasonsDiffer is the leftover reason of a file the old app numbered by
// other seasons than the show here.
const seasonsDiffer = "seasons_differ"

// leftoverReason is the app's key for why a found file fills no episode; slots counts its episodes' Slots.
func leftoverReason(af library.AdoptEpisodeFile, slots int) string {
	switch {
	case af.Why == importer.BonusNote || strings.Contains(af.Why, whyExtra):
		return "extra"
	case len(af.Keys) > 0 && slots == len(af.Keys):
		return "episode_has_file"
	case len(af.Keys) > 0:
		return "episode_not_listed"
	case strings.Contains(af.Why, whyOtherLayout) || strings.Contains(af.Why, whyNumbersAlone):
		// Other files of its season are numbered another way (outvoted, shaky).
		return mediafiles.ReasonNumberedOtherwise
	case strings.Contains(af.Why, "no episode numbers"):
		return "no_episode_numbers"
	case strings.Contains(af.Why, "whole seasons"):
		return "whole_season"
	case strings.Contains(af.Why, "bigger file"):
		return "bigger_file_same_episode"
	case af.Check == checkDisagree && !strings.Contains(af.Why, "claims"):
		// Its episode name is another episode's, or close to one.
		return "name_disagrees"
	}
	return "episode_not_listed"
}
