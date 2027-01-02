package shows

import (
	"context"
	"database/sql"

	"github.com/HolyArrs/holyarrs/app/backend/internal/library"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// whyExtra is why a video in an extras folder fills no episode: a featurette
// named for an episode is not that episode. Its found note has the reason
// extra, which holds no episode back from search.
const whyExtra = "it is in an extras folder"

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
