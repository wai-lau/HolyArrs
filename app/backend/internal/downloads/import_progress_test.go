package downloads

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// An importing row says how much of its size has been copied; other rows and
// a copy that has not started say nothing. Not parallel: it replaces copiedBytes.
func TestDownloadsViewShowsImportProgress(t *testing.T) {
	x := seed41(t, mediafiles.SlotDownloading, "downloading")
	old := copiedBytes
	t.Cleanup(func() { copiedBytes = old })
	var copied int64
	copiedBytes = func(id int64) int64 {
		if id != x.dlID {
			return 0
		}
		return copied
	}
	const size = 4000
	exec41(t, x.s, `UPDATE releases SET size = ?`, size)

	copied = 1000
	if r := ownRow(t, x); r.Phase != "downloading" || r.ImportProgress != 0 {
		t.Fatalf("downloading: phase %q import_progress %v", r.Phase, r.ImportProgress)
	}
	exec41(t, x.s, `UPDATE downloads SET state = 'finished'`)
	exec41(t, x.s, `UPDATE slots SET state = 'importing'`)
	for n, want := range map[int64]float64{0: 0, 1000: 0.25, size: 1, 2 * size: 1} {
		copied = n
		if r := ownRow(t, x); r.Phase != "importing" || r.Size != size || r.ImportProgress != want {
			t.Fatalf("copied %d: phase %q size %d import_progress %v, want %v", n, r.Phase, r.Size, r.ImportProgress, want)
		}
	}
	exec41(t, x.s, `UPDATE releases SET size = 0`)
	if r := ownRow(t, x); r.ImportProgress != 0 {
		t.Fatalf("no size: import_progress %v", r.ImportProgress)
	}
}
