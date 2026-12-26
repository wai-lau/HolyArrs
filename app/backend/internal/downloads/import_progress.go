package downloads

import "github.com/HolyArrs/holyarrs/app/backend/internal/importer"

// A variable so that tests can stand in for a running copy.
var copiedBytes = importer.CopiedBytes

// markImportProgress says how far the copy of each importing row has got.
func markImportProgress(rows []DownloadRow) {
	for i := range rows {
		r := &rows[i]
		if r.Phase != "importing" || r.Size <= 0 {
			continue
		}
		if n := copiedBytes(r.ID); n > 0 {
			r.ImportProgress = min(float64(n)/float64(r.Size), 1)
		}
	}
}
