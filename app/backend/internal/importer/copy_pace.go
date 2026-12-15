package importer

import (
	"errors"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/files"
)

// copyRateEnv caps how fast an import writes a copy, in MB/s. A slow library
// disk (a USB spinning drive) that gets a whole file in one burst can stall
// every other reader of that disk for minutes. Unset or 0: no cap.
const copyRateEnv = "HOLYARRS_IMPORT_COPY_MBPS"

// copyChunk is how much is written before the copy is flushed to the disk
// and dropped from the page cache, so no burst bigger than this builds up.
const copyChunk = 64 << 20

// sleepHook stands in for time.Sleep in tests.
var sleepHook = time.Sleep

func copyRate() int64 {
	n, err := strconv.ParseInt(os.Getenv(copyRateEnv), 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n << 20
}

// copyData copies in to out. With a rate set it writes a chunk at a time,
// flushes each chunk to the disk, drops both files' pages from the cache and
// waits as long as the rate needs before the next chunk.
func copyData(out, in *os.File) error {
	rate := copyRate()
	if rate == 0 {
		_, err := files.CopyData(out, in)
		return err
	}
	buf := make([]byte, 1<<20)
	var done int64
	start := time.Now()
	for {
		n, err := io.CopyBuffer(out, io.LimitReader(in, copyChunk), buf)
		if n > 0 {
			if serr := out.Sync(); serr != nil {
				return serr
			}
			dropCache(out, done, n)
			dropCache(in, done, n)
			done += n
			want := time.Duration(float64(done) / float64(rate) * float64(time.Second))
			if wait := want - time.Since(start); wait > 0 {
				sleepHook(wait)
			}
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if n < copyChunk {
			return nil
		}
	}
}
