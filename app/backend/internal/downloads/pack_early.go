package downloads

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/importer"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// SettingEarlyEpisodes keeps a multi-episode torrent in qBittorrent fetching
// its episodes in order and imports each episode as soon as its own file is
// complete, without waiting for the whole torrent. Off unless "true".
const SettingEarlyEpisodes = importer.SettingPackEpisodes

const (
	// earlyEvery is how often one pack is looked at: one file list per pass.
	earlyEvery = 15 * time.Second
	// earlySettle is when an import is asked for once more after an episode
	// finished: the importer leaves a file alone for a minute after its last
	// write, and the first request may have met an import already running.
	earlySettle = 90 * time.Second

	// filePriorityNormal is the priority every file starts at.
	filePriorityNormal = 1
)

// earlyPriorities are the Downloader priorities of the next unfinished episode
// files, the next one first. Each is lower than the one before, so the next
// episode completes before the one after it; that one takes the speed the
// first cannot use.
var earlyPriorities = []int{7, 6}

// earlyMark is what the last pass over one pack did.
type earlyMark struct {
	at     time.Time // the last pass
	done   int       // how many episode files were complete then
	queued time.Time // when an import was last asked for
	again  bool      // an import is asked for once more at queued + earlySettle
	// raised is the priority this pass gave each file it put first in the
	// Downloader, by file index.
	raised map[int]int
}

// creditless is how anime batches name an opening or ending without credits:
// "Show - NCOP 01", "Show - NCED 02b".
var creditless = regexp.MustCompile(`(?i)\bNC(?:OP|ED)(?:\b|\d)`)

// packExtra says a file of a pack is bonus material. Its number counts
// openings or clips, so it must not be taken for an episode's. The outermost
// folder is the pack itself and can carry the title of a show named "Extras".
func packExtra(name string) bool {
	dir, file := path.Split(strings.ReplaceAll(name, `\`, "/"))
	if folders := strings.Split(strings.ToLower(dir), "/"); slices.ContainsFunc(folders[1:], func(d string) bool {
		return d == "extra" || d == "extras" || d == "bonus"
	}) {
		return true
	}
	return creditless.MatchString(file)
}

// earlyPack reports a download that fetches several episodes in one torrent
// the Downloader runs by itself: not a season pack taken a few episodes at a
// time (that one has its own switch-on and import cycle), and only
// qBittorrent, which tells the progress and priority of each file.
func earlyPack(dr domain.Downloader, d domain.Download) bool {
	return dr.Adapter == "qbittorrent" && dr.Protocol == "torrent" && d.PackFiles == nil && len(d.SlotIDs) > 1 && !domain.HasLinkPair(dr.PathMap)
}

// packEarly runs for a multi-episode torrent that is still downloading. It
// puts the lowest unfinished episode files first in the Downloader, records
// each file's progress on the Download, and asks for an Import when another
// episode file has completed. The Import places only the episodes whose file
// is complete (see importer.earlyReady) and leaves the others downloading.
// A torrent kept in qBittorrent's folder for incomplete torrents is fetched
// in order too, but imported only when it finishes (see inTempFolder).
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
		if f.Priority == 0 || !importer.IsVideo(path.Ext(f.Name)) || packExtra(f.Name) {
			continue
		}
		if f.Progress >= 1 {
			complete++
			continue
		}
		if sh := releasename.Parse(path.Base(f.Name), releasename.Hints{Show: true}).Show; sh != nil && len(sh.Episodes)+len(sh.Absolute) > 0 && len(sh.Seasons) <= 1 {
			ef := epFile{i: i, ep: append(sh.Episodes, sh.Absolute...)[0]}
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
	byHand := false
	for _, f := range eps {
		// Every file starts at normal. A priority other than the one this pass
		// gave the file is a person's choice.
		expected, mine := mark.raised[f.i]
		if !mine {
			expected = filePriorityNormal
		}
		if j.Files[f.i].Priority != expected {
			byHand = true
		}
	}
	if !readOnlyFor(dr) && !byHand {
		want := map[int]int{}
		change := map[int][]int{} // the files to set, by their new priority
		for k, f := range eps {
			priority := filePriorityNormal
			if k < len(earlyPriorities) {
				priority = earlyPriorities[k]
				want[f.i] = priority
			}
			if j.Files[f.i].Priority != priority {
				change[priority] = append(change[priority], f.i)
			}
		}
		if len(change) > 0 {
			err := m.ControlEngine(ctx, dr, func(e Engine) error {
				return asInspector(e, func(t TorrentInspector) error {
					for _, priority := range append(slices.Clone(earlyPriorities), filePriorityNormal) {
						if err := t.SetFilePriority(ctx, d.ExternalID, change[priority], priority); err != nil {
							return err
						}
					}
					return nil
				})
			})
			if err != nil {
				want = mark.raised
			}
		}
		mark.raised = want
	}
	raised := mark.raised
	d.FilesSeen = seen
	if b, err := json.Marshal(seen); err == nil {
		if err := m.saveFilesSeen(ctx, d.ID, string(b)); err != nil {
			return
		}
	}
	m.mu.Lock()
	mark = m.early[d.ID]
	mark.raised = raised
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
	if !ask || complete == 0 || inTempFolder(j) {
		return
	}
	switch {
	case m.QueueImport != nil:
		_ = m.QueueImport(ctx, d.ID)
	case m.OnFinished != nil:
		m.OnFinished(ctx, d.ID)
	}
}

// inTempFolder says qBittorrent keeps the unfinished torrent in its folder for
// incomplete torrents, not in its save folder: its content path is neither the
// save folder nor a folder right in it. The files move to the save folder only
// when the whole torrent is done, so nothing is imported before then.
func inTempFolder(j Job) bool {
	if j.ContentPath == "" || j.SavePath == "" {
		return false
	}
	clean := func(p string) string { return path.Clean(strings.ReplaceAll(p, `\`, "/")) }
	c, s := clean(j.ContentPath), clean(j.SavePath)
	return c != s && path.Dir(c) != s
}

// episodesWaiting says a torrent whose episodes are imported one by one still
// has some to give: it is downloading, or an episode still waits for it.
func (m *Manager) episodesWaiting(ctx context.Context, d domain.Download) bool {
	if d.PackFiles != nil || len(d.SlotIDs) < 2 {
		return false
	}
	if isActive(d.State) {
		return true
	}
	if database.SettingOr(ctx, m.Store.Read(), "links", SettingEarlyEpisodes, "") != "true" {
		return false
	}
	wait, err := mediafiles.SlotsWaiting(ctx, m.Store.Read(), d.ID)
	return err != nil || wait
}
