package downloads

import (
	"context"
	"encoding/json"
	"net/http"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// startStoppedAtLimit starts a pack's torrent again once its next episodes
// are switched on, when qBittorrent stopped it at a share limit after the
// earlier ones: stopped, it would never fetch them. A torrent that cannot be
// shown to have stopped at a limit was stopped by a person, or may have
// been, and stays stopped; History says to start it in the Downloader. j is
// the torrent as it was before the switch. qBittorrent applies share limits
// only to a torrent that has finished, so once started it fetches the new
// files and stops at the limit after them.
func (m *Manager) startStoppedAtLimit(ctx context.Context, dr domain.Downloader, d *domain.Download, j Job) {
	if dr.Adapter != "qbittorrent" || !clientStopped(dr.Adapter, j) {
		return
	}
	if !stoppedAtLimit(j, m.globalLimitsOf(ctx, dr), m.globalRuleOf(ctx, dr)) {
		m.event(ctx, d, "download_changed", "The torrent is stopped in "+dr.Name+", so the next episodes wait: start it there to get them")
		return
	}
	start := func() error {
		return m.ControlEngine(ctx, dr, func(e Engine) error {
			return asController(e, func(c Controller) error { return c.ResumeItem(ctx, d.ExternalID) })
		})
	}
	// Once the new files are on, the torrent no longer reads as finished, so a
	// later switch would not start it: one more try now.
	err := start()
	if err != nil {
		err = start()
	}
	if err != nil {
		m.event(ctx, d, "download_changed", "Could not start the torrent again in "+dr.Name+" for the next episodes: "+
			firstLine(err.Error())+". Start it there to get them")
		return
	}
	m.event(ctx, d, "download_changed", "Started the torrent again in "+dr.Name+" for the next episodes: it had stopped at its seeding limit")
}

// stoppedAtLimit says qBittorrent itself stopped the finished torrent j at
// its share limits, as far as can be shown. The inactive seeding limit shows
// nothing: the time since the last activity keeps growing while a torrent
// is stopped. Nor does a limit whose action is not Stop: Remove takes the
// torrent away and super seeding keeps it going. With Match all, every limit
// that is on must be reached. With the minimum seed count on, the swarm as it
// was then also decided, which is not known now.
func stoppedAtLimit(j Job, g *qbitGlobalLimits, r *qbitShareRule) bool {
	if j.Limits == nil || g == nil || r == nil {
		return false
	}
	if a := j.Limits.Action; a != "stop" && (a != "" || !r.stops) || r.minSeeds {
		return false
	}
	ratio, seed, idle := effectiveLimits(j, g)
	ratioMet := ratio >= 0 && j.Ratio >= ratio
	seedMet := seed >= 0 && float64(j.SeedingTime) >= seed*60
	mode := j.shareMode
	if mode == "" || mode == "Default" {
		mode = r.mode
	}
	if mode == "MatchAll" {
		return (ratio >= 0 || seed >= 0) && idle < 0 && (ratio < 0 || ratioMet) && (seed < 0 || seedMet)
	}
	return ratioMet || seedMet
}

// qbitShareRule is how qBittorrent's own share limits act: mode is MatchAny
// or MatchAll, stops says reaching them stops a torrent, and minSeeds says
// its minimum seed count limit is on.
type qbitShareRule struct {
	mode            string
	stops, minSeeds bool
}

// globalRuleOf reads how dr's own share limits act, nil when it cannot be read.
func (m *Manager) globalRuleOf(ctx context.Context, dr domain.Downloader) *qbitShareRule {
	var out *qbitShareRule
	_ = m.ControlEngine(ctx, dr, func(e Engine) error {
		q, ok := e.(globalRuleReader)
		if !ok {
			return nil
		}
		r, err := q.globalShareRule(ctx)
		if err == nil {
			out = &r
		}
		return err
	})
	return out
}

// globalRuleReader is the part of qBittorrent that tells how its own share
// limits act.
type globalRuleReader interface {
	globalShareRule(ctx context.Context) (qbitShareRule, error)
}

var _ globalRuleReader = (*Qbittorrent)(nil)

// globalShareRule reads how qBittorrent's own share limits act. Versions
// before the limits mode or the seed count limit leave them out: Match any,
// no seed count.
func (q *Qbittorrent) globalShareRule(ctx context.Context) (qbitShareRule, error) {
	b, err := q.call(ctx, http.MethodGet, "app/preferences", nil)
	if err != nil {
		return qbitShareRule{}, err
	}
	var p struct {
		Mode     string `json:"share_limits_mode"`
		Action   int    `json:"max_ratio_act"`
		MinSeeds bool   `json:"min_seed_count_enabled"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return qbitShareRule{}, err
	}
	if p.Mode == "" {
		p.Mode = "MatchAny"
	}
	return qbitShareRule{mode: p.Mode, stops: p.Action == 0, minSeeds: p.MinSeeds}, nil
}
