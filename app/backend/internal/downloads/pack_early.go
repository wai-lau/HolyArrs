package downloads

import (
	"context"
	"encoding/json"
	"path"
	"slices"
	"time"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
)

// SettingEarlyEpisodes keeps a multi-episode torrent in qBittorrent fetching
// its episodes in order and imports each episode as soon as its own file is
// complete, without waiting for the whole torrent. On unless "false".
const SettingEarlyEpisodes = "pack_episodes"

const (
	// earlyEvery is how often one pack is looked at: one file list per pass.
	earlyEvery = 15 * time.Second
	// earlySettle is when an import is asked for once more after an episode
	// finished, in case the first request met an import already running.
	earlySettle = time.Minute
	// earlyAhead is how many unfinished episode files are fetched first.
	earlyAhead = 2
)

// earlyMark is what the last pass over one pack did.
type earlyMark struct {
	at     time.Time // the last pass
	done   int       // how many episode files were complete then
	queued time.Time // when an import was last asked for
	again  bool      // an import is asked for once more at queued + earlySettle
}

// earlyPack reports a download that fetches several episodes in one torrent
// the Downloader runs by itself: not a season pack taken a few episodes at a
// time (that one has its own switch-on and import cycle), and only
// qBittorrent, which tells the progress and priority of each file.
func earlyPack(dr domain.Downloader, d domain.Download) bool {
	return dr.Adapter == "qbittorrent" && dr.Protocol == "torrent" && d.PackFiles == nil && len(d.SlotIDs) > 1
}

// packEarly runs for a multi-episode torrent that is still downloading. It
// puts the lowest unfinished episode files first in the Downloader, records
// each file's progress on the Download, and asks for an Import when another
// episode file has completed. The Import places only the episodes whose file
// is complete (see importer.earlyReady) and leaves the others downloading.
// It never fails the Download: any problem waits for the next pass.
func (m *Manager) packEarly(ctx context.Context, dr domain.Downloader, d *domain.Download, e Engine, st settings) {
	if !st.earlyEpisodes || !earlyPack(dr, *d) || (st.failDangerous && len(d.FilesSeen) == 0) {
		return
	}
	now := m.now()
	m.mu.Lock()
	if m.early == nil {
		m.early = map[int64]earlyMark{}
	}
	mark := m.early[d.ID]
	if !mark.at.IsZero() && now.Sub(mark.at) < earlyEvery {
		m.mu.Unlock()
		return
	}
	mark.at = now
	m.early[d.ID] = mark
	m.mu.Unlock()

	j, err := e.Get(ctx, d.ExternalID)
	if err != nil || len(j.Files) < 2 {
		return
	}
	type epFile struct{ i, season, ep int }
	var eps []epFile
	complete := 0
	seen := make([]domain.SeenFile, len(j.Files))
	for i, f := range j.Files {
		seen[i] = domain.SeenFile{Name: f.Name, Size: f.Size, Progress: f.Progress, Priority: f.Priority}
		if f.Priority == 0 || !importer.IsVideo(path.Ext(f.Name)) {
			continue
		}
		if f.Progress >= 1 {
			complete++
			continue
		}
		if sh := releasename.Parse(path.Base(f.Name), releasename.Hints{Show: true}).Show; sh != nil && len(sh.Episodes) > 0 && len(sh.Seasons) <= 1 {
			ef := epFile{i: i, ep: sh.Episodes[0]}
			if len(sh.Seasons) == 1 {
				ef.season = sh.Seasons[0]
			}
			eps = append(eps, ef)
		}
	}
	slices.SortStableFunc(eps, func(a, b epFile) int {
		if a.season != b.season {
			return a.season - b.season
		}
		if a.ep != b.ep {
			return a.ep - b.ep
		}
		return a.i - b.i
	})
	if !readOnlyFor(dr) {
		var first, rest []int
		for k, f := range eps {
			switch {
			case k < earlyAhead && j.Files[f.i].Priority != 7:
				first = append(first, f.i)
			case k >= earlyAhead && j.Files[f.i].Priority == 7:
				rest = append(rest, f.i)
			}
		}
		if len(first)+len(rest) > 0 {
			_ = m.ControlEngine(ctx, dr, func(e Engine) error {
				return asInspector(e, func(t TorrentInspector) error {
					if err := t.SetFilePriority(ctx, d.ExternalID, first, 7); err != nil {
						return err
					}
					return t.SetFilePriority(ctx, d.ExternalID, rest, 1)
				})
			})
		}
	}
	d.FilesSeen = seen
	if b, err := json.Marshal(seen); err == nil {
		if err := m.saveFilesSeen(ctx, d.ID, string(b)); err != nil {
			return
		}
	}
	m.mu.Lock()
	mark = m.early[d.ID]
	ask := complete > mark.done
	if ask {
		mark.again = true
	} else if mark.again && now.Sub(mark.queued) >= earlySettle {
		ask, mark.again = true, false
	}
	if ask {
		mark.queued = now
	}
	mark.done = complete
	m.early[d.ID] = mark
	m.mu.Unlock()
	if !ask || complete == 0 {
		return
	}
	switch {
	case m.QueueImport != nil:
		_ = m.QueueImport(ctx, d.ID)
	case m.OnFinished != nil:
		m.OnFinished(ctx, d.ID)
	}
}
