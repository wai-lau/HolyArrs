package importer

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pacedCopyFixture(t *testing.T, size int) (src, dst string, data []byte) {
	t.Helper()
	dir := t.TempDir()
	data = make([]byte, size)
	_, _ = rand.Read(data)
	src = filepath.Join(dir, "a.mkv")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return src, filepath.Join(dir, "b.mkv"), data
}

// With a rate set, a copy waits so the whole file takes at least size/rate,
// and the copy is still exact.
func TestImportCopyKeepsToTheRate(t *testing.T) {
	var slept time.Duration
	sleepHook = func(d time.Duration) { slept += d }
	t.Cleanup(func() { sleepHook = time.Sleep })
	t.Setenv(copyRateEnv, "20")
	src, dst, data := pacedCopyFixture(t, 3*copyChunk+12345)
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("copy differs (err %v)", err)
	}
	// 192 MB at 20 MB/s is about 9.6 s; allow for the time the copy itself took.
	if slept < 8*time.Second {
		t.Fatalf("waited %v in all, want about 9.6s for 192 MB at 20 MB/s", slept)
	}
}

// Without a rate, nothing waits.
func TestImportCopyUncappedByDefault(t *testing.T) {
	sleepHook = func(time.Duration) { t.Fatal("waited with no rate set") }
	t.Cleanup(func() { sleepHook = time.Sleep })
	t.Setenv(copyRateEnv, "")
	src, dst, data := pacedCopyFixture(t, copyChunk+1)
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
		t.Fatal("copy differs")
	}
}

// A file of exactly one chunk, and an empty one, copy whole.
func TestImportCopyChunkEdges(t *testing.T) {
	sleepHook = func(time.Duration) {}
	t.Cleanup(func() { sleepHook = time.Sleep })
	t.Setenv(copyRateEnv, "20")
	for _, size := range []int{0, copyChunk} {
		src, dst, data := pacedCopyFixture(t, size)
		if err := copyFile(src, dst); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
			t.Fatalf("size %d: copy differs", size)
		}
	}
}
