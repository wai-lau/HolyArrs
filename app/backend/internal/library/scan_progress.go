package library

import (
	"context"
	"os"
	"strings"
)

// ScanWants says whether a scan reads the Library folder entry e: a
// folder, not hidden or kept by a NAS, sorting after after.
func ScanWants(e os.DirEntry, after string) bool {
	return e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !NasSystemDir(e.Name()) && (after == "" || e.Name() > after)
}

// ScanTotal is how many folders one scan reads: those it wants, at most limit.
func ScanTotal(ents []os.DirEntry, after string, limit int) int {
	n := 0
	for _, e := range ents {
		if ScanWants(e, after) {
			n++
		}
	}
	return min(n, limit)
}

// ScanPlace is how many folders a scan from the start reads in all, and
// how many of them sort at or before after.
func ScanPlace(ents []os.DirEntry, after string) (before, total int) {
	for _, e := range ents {
		if ScanWants(e, "") {
			total++
			if after != "" && e.Name() <= after {
				before++
			}
		}
	}
	return before, total
}

type scanProgressKey struct{}

// WithScanProgress makes the folder scans run under ctx tell f how many
// folders are read so far out of how many, so a long scan shows progress.
func WithScanProgress(ctx context.Context, f func(done, total int)) context.Context {
	return context.WithValue(ctx, scanProgressKey{}, f)
}

// ReportScan tells the scan's progress hook, if any, how far it is.
func ReportScan(ctx context.Context, done, total int) {
	if f, ok := ctx.Value(scanProgressKey{}).(func(done, total int)); ok {
		f(done, total)
	}
}
