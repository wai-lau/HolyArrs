package downloads

import (
	"context"
	"database/sql"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// stalledReleases is how many different Releases must stall on a Downloader,
// with nothing moving in between, before the Downloader itself is suspected.
// One stall is as likely a torrent nobody shares.
const stalledReleases = 2

// StalledDownloaders lists the Downloaders that stalled (see the function of
// that name) and that the background reader does not see moving data now, with
// when that wait ends. Seeding counts as moving: a client behind a dead VPN
// sends nothing.
func (m *Manager) StalledDownloaders(ctx context.Context, now time.Time) (map[int64]time.Time, map[int64]string, error) {
	stalled, protocol, err := StalledDownloaders(ctx, m.Store.Read(), now)
	for id := range stalled {
		if m.movingData(id) {
			delete(stalled, id)
		}
	}
	return stalled, protocol, err
}

// movingData reports whether the last fresh read of a Downloader shows data
// going in or out.
func (m *Manager) movingData(id int64) bool {
	if m.Sync == nil {
		return false
	}
	for _, j := range m.Sync.View(id).Items {
		if j.Speed > 0 || j.UpSpeed > 0 {
			return true
		}
	}
	return false
}

// StalledDownloaders lists the Downloaders (not paused or removed) on which
// stalledReleases different Releases stalled within mediafiles.StallWait(1) and
// that moved no byte since, with when that wait ends. A Release that stalled
// before is left out: its next stall says nothing about the Downloader. A send
// alone, or a Download that failed for another reason, is not moving: only real
// progress or a finished Download is.
func StalledDownloaders(ctx context.Context, db *sql.DB, now time.Time) (map[int64]time.Time, map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `WITH moved AS (
			SELECT downloader_id, MAX(CASE WHEN state IN ('finished', 'seeding', 'cleaned') THEN MAX(COALESCE(finished_at, ''), COALESCE(progress_at, ''))
				WHEN progress > 0 AND COALESCE(state_reason, '') NOT LIKE ?1 || '%' THEN COALESCE(progress_at, '') ELSE '' END) AS at
			FROM downloads GROUP BY downloader_id
		), stalls AS (
			SELECT x.downloader_id, COUNT(DISTINCT COALESCE(r.name, x.id)) AS releases, MAX(x.updated_at) AS at
			FROM downloads x JOIN moved ON moved.downloader_id = x.downloader_id
			LEFT JOIN releases r ON r.id = x.release_id LEFT JOIN release_stalls st ON st.name = r.name
			WHERE x.state = 'failed' AND x.state_reason LIKE ?1 || '%' AND x.updated_at >= moved.at AND x.updated_at > ?2
				AND COALESCE(st.count, 1) <= 1
			GROUP BY x.downloader_id
		)
		SELECT d.id, d.protocol, COALESCE(stalls.releases, 0), COALESCE(stalls.at, '')
		FROM downloaders d LEFT JOIN stalls ON stalls.downloader_id = d.id WHERE d.state != 'disabled' AND d.removed = 0`,
		mediafiles.StallReasonPrefix, database.FormatTime(now.Add(-mediafiles.StallWait(1))))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	stalled, protocol := map[int64]time.Time{}, map[int64]string{}
	for rows.Next() {
		var id int64
		var releases int
		var proto, at string
		if err := rows.Scan(&id, &proto, &releases, &at); err != nil {
			return nil, nil, err
		}
		protocol[id] = proto
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil || releases < stalledReleases {
			continue
		}
		if until := t.Add(mediafiles.StallWait(1)); now.Before(until) {
			stalled[id] = until
		}
	}
	return stalled, protocol, rows.Err()
}

// DeadRoutes tells which protocols have no Downloader that can take a Release
// now: every one of them stalled (StalledDownloaders). The value is when the
// newest stall's wait ends. One Downloader that never stalled, or moves, keeps
// its protocol out of the map.
func (m *Manager) DeadRoutes(ctx context.Context, now time.Time) (map[string]time.Time, error) {
	stalled, protocol, err := m.StalledDownloaders(ctx, now)
	if err != nil {
		return nil, err
	}
	dead, alive := map[string]time.Time{}, map[string]bool{}
	for id, p := range protocol {
		until, ok := stalled[id]
		if !ok {
			alive[p] = true
		} else if until.After(dead[p]) {
			dead[p] = until
		}
	}
	for p := range alive {
		delete(dead, p)
	}
	return dead, nil
}

// stalledLast moves the Downloaders that stalled behind the others, keeping
// each group's order, so a working one of the same protocol gets the Release.
func stalledLast(dls []domain.Downloader, stalled map[int64]time.Time) []domain.Downloader {
	if len(stalled) == 0 {
		return dls
	}
	out := make([]domain.Downloader, 0, len(dls))
	var later []domain.Downloader
	for _, d := range dls {
		if _, ok := stalled[d.ID]; ok {
			later = append(later, d)
		} else {
			out = append(out, d)
		}
	}
	return append(out, later...)
}
