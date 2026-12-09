package importer

import (
	"os"

	"golang.org/x/sys/unix"
)

// dropCache tells the kernel the copied range is no longer needed in memory.
func dropCache(f *os.File, off, n int64) {
	_ = unix.Fadvise(int(f.Fd()), off, n, unix.FADV_DONTNEED)
}
