package mediafiles

import (
	"context"
	"database/sql"
)

// DownloadPlaced says an import of the download placed at least one file
// (done, or partly done).
func DownloadPlaced(ctx context.Context, db *sql.DB, downloadID int64) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM imports WHERE download_id = ? AND state IN ('done', 'partly_done')", downloadID).Scan(&n)
	return n > 0, err
}
