package shows

import (
	"cmp"
	"context"
	"database/sql"
	"path/filepath"
	"slices"

	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// whyExtra is why a video in an extras folder fills no episode: a featurette
// named for an episode is not that episode. Its found note has the reason
// extra, which holds no episode back from search.
const whyExtra = "it is in an extras folder"

// leaveExtra keeps the episodes of a video in an extras folder only when it
// plays in full, judged as a bonus video is (importer.MayBeClip): a
// full-length episode there is still that episode. With no folder on disk
// to measure it in, it stays an extra.
func (x *episodeIndex) leaveExtra(m fileMatch, sh metadata.Show, rel string, dir []string) fileMatch {
	if len(dir) == 0 || len(m.idx) == 0 {
		return fileMatch{why: whyExtra}
	}
	key, minutes := x.key(m.idx[0]), sh.Runtime
	if i := slices.IndexFunc(sh.Episodes, func(e metadata.Episode) bool { return e.Season == key[0] && e.Number == key[1] }); i >= 0 {
		minutes = cmp.Or(sh.Episodes[i].Runtime, minutes)
	}
	if importer.MayBeClip(filepath.Join(dir[0], filepath.FromSlash(rel)), minutes) {
		return fileMatch{why: whyExtra}
	}
	return m
}

// noteReason is the leftover reason a rescan gives a found video. While the
// show waits for its seasons every video waits too, except an extra, which
// no numbers place; unwaited says the video is such an extra.
func noteReason(af library.AdoptEpisodeFile, slots int, waits bool) (reason string, unwaited bool) {
	reason = leftoverReason(af, slots)
	if waits && reason != "extra" {
		return seasonsDiffer, false
	}
	return reason, waits && reason == "extra"
}

// endSeasonsWait ends a show's wait for its seasons once no file waits, when
// a rescan made an extra of an older note that waited: it may have been the
// last file that did.
func (s *Service) endSeasonsWait(ctx context.Context, titleID int64, sawExtra bool) error {
	if !sawExtra {
		return nil
	}
	return s.Store.Write(ctx, func(tx *sql.Tx) error { return mediafiles.EndSeasonsWaitTx(ctx, tx, titleID) })
}
