package downloads

import (
	"context"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// startStoppedAtLimit starts a pack's torrent again once its next episodes
// are switched on, when qBittorrent stopped it at a share limit after the
// earlier ones: stopped, it would never fetch them. A torrent stopped short
// of its limits was stopped by a person and stays stopped, and so does one
// whose limits cannot be read. j is the torrent as it was before the switch.
// qBittorrent applies share limits only to a torrent that has finished, so
// once started it fetches the new files and stops at the limit after them.
func (m *Manager) startStoppedAtLimit(ctx context.Context, dr domain.Downloader, d *domain.Download, j Job) {
	if dr.Adapter != "qbittorrent" || !clientStopped(dr.Adapter, j) {
		return
	}
	if met, known := qbitLimitMet(j, m.globalLimitsOf(ctx, dr), m.now()); !known || !met {
		return
	}
	err := m.ControlEngine(ctx, dr, func(e Engine) error {
		return asController(e, func(c Controller) error { return c.ResumeItem(ctx, d.ExternalID) })
	})
	if err != nil {
		m.event(ctx, d, "download_changed", "Could not start the torrent again in "+dr.Name+" for the next episodes: "+firstLine(err.Error()))
		return
	}
	m.event(ctx, d, "download_changed", "Started the torrent again in "+dr.Name+" for the next episodes: it had stopped at its seeding limit")
}
