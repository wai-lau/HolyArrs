package importer

import (
	"context"
	"errors"
	"fmt"

	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// ErrAllImported means every Slot of a finished download was already placed
// by an earlier import, one per episode that finished while the rest of the
// torrent was still coming. There is nothing left to place.
var ErrAllImported = errors.New("every episode of the download is already in the Library")

// earlyPack reports a download of several episodes that qBittorrent is still
// fetching: its finished episode files may be placed one by one (a season
// pack fetched a few episodes at a time has its own cycle, see packReady).
// The Downloads poll records each file's progress while it runs.
func earlyPack(d domain.Download, dr domain.Downloader) bool {
	return d.State == "downloading" && dr.Adapter == "qbittorrent" && dr.Protocol == "torrent" && d.PackFiles == nil && len(d.SlotIDs) > 1
}

// earlyReady keeps the files of an unfinished multi-episode torrent that are
// complete and not skipped.
func earlyReady(d domain.Download) []domain.SeenFile {
	var files []domain.SeenFile
	for _, f := range d.FilesSeen {
		if f.Priority != 0 && f.Progress >= 1 {
			files = append(files, f)
		}
	}
	return files
}

// seenCands lists every file the client reports, finished or not: the size a
// Release is measured by when only some of its files are here.
func seenCands(d domain.Download) []Candidate {
	all := make([]Candidate, 0, len(d.FilesSeen))
	for _, f := range d.FilesSeen {
		all = append(all, Candidate{Path: f.Name, Size: f.Size})
	}
	return all
}

// noneLive is the answer of an import that finds no Slot waiting for the
// download. Placed already, with the rest of the torrent still coming, it
// waits; with every Slot placed by earlier imports of a finished download, it
// runs the after-import step once and ends; else it is an error.
func (im *Importer) noneLive(ctx context.Context, d domain.Download, dr domain.Downloader, early bool) error {
	if early {
		return ErrPackWaiting
	}
	if im.allImportedEarly(ctx, d, dr) {
		if im.OnImported != nil {
			im.OnImported(ctx, d.ID)
		}
		return ErrAllImported
	}
	return fmt.Errorf("no Slot of download %d waits for it; nothing to import", d.ID)
}

// allImportedEarly says a multi-file qBittorrent download has no Slot left to
// fill: each holds a file and none waits for this download, and an import of
// it placed something.
func (im *Importer) allImportedEarly(ctx context.Context, d domain.Download, dr domain.Downloader) bool {
	if dr.Adapter != "qbittorrent" || d.PackFiles != nil || len(d.SlotIDs) < 2 {
		return false
	}
	for _, id := range d.SlotIDs {
		var sl mediafiles.Slot
		if mediafiles.LoadSlot(ctx, im.Store.Read(), id, &sl) != nil || sl.FileID == nil || sl.State == mediafiles.SlotDownloading || sl.State == mediafiles.SlotImporting {
			return false
		}
		if sl.ActiveDownloadID != nil && *sl.ActiveDownloadID == d.ID {
			return false
		}
	}
	placed, err := mediafiles.DownloadPlaced(ctx, im.Store.Read(), d.ID)
	return err == nil && placed
}

// earlySlots sets aside the Slots of a torrent still downloading that got no
// step yet: their episode file is not complete (or not listed), so they stay
// downloading and no import is held against them. A Slot a file was refused
// for keeps its answer. It reports whether anything is left to place or answer.
func (im *Importer) earlySlots(slots map[int64]*showSlot, ids []int64, root string, plan []mediafiles.PlanStep) bool {
	work := false
	for _, id := range ids {
		ss := slots[id]
		if ss == nil || !ss.live {
			continue
		}
		if ss.step < 0 && ss.lie == "" {
			if _, refused := slotRefusedWhy(root, refLabel(ss.it), plan, ss.sl.ID); !refused {
				ss.live = false
				continue
			}
		}
		work = true
	}
	return work
}
