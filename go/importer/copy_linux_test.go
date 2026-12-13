//go:build linux

package importer

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// TestCopyFileLeavesLittleInThePageCache copies a source several chunks long, not a whole number of buffers, and
// checks the copy is exact and that at most one chunk of it is left in the page cache: an unbounded copy leaves it
// all, which a memory cgroup charges to the importer (commsgun's import smoke: killed at 128m copying 2.6 GB).
func TestCopyFileLeavesLittleInThePageCache(t *testing.T) {
	dir := t.TempDir()
	var fs unix.Statfs_t
	if err := unix.Statfs(dir, &fs); err != nil {
		t.Fatal(err)
	}
	if fs.Type == unix.TMPFS_MAGIC {
		t.Skip("the temporary directory is tmpfs, whose pages are its storage and are never dropped")
	}
	data := make([]byte, 6*copyChunk+12345)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(dir, "src.db"), filepath.Join(dir, "dst.db")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	n, sum, err := copyFile(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(data)
	if n != int64(len(data)) || sum != hex.EncodeToString(want[:]) {
		t.Fatalf("copyFile = %d %s, want %d %x", n, sum, len(data), want)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("the copy differs from the source")
	}
	// ReadFile cached the copy again: copy once more, to a fresh file, and look at that one's pages.
	dst2 := filepath.Join(dir, "dst2.db")
	if _, _, err := copyFile(src, dst2); err != nil {
		t.Fatal(err)
	}
	if cached := residentBytes(t, dst2); cached > copyChunk {
		t.Fatalf("%d bytes of the %d-byte copy are in the page cache, want at most one chunk (%d)", cached, len(data),
			copyChunk)
	}
}

// residentBytes is how much of the file at path the page cache holds, by mincore over a read-only mapping.
func residentBytes(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	m, err := unix.Mmap(int(f.Fd()), 0, int(st.Size()), unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Munmap(m) }()
	page := os.Getpagesize()
	vec := make([]byte, (len(m)+page-1)/page)
	// x/sys/unix has no mincore wrapper.
	if _, _, errno := unix.Syscall(unix.SYS_MINCORE, uintptr(unsafe.Pointer(&m[0])), uintptr(len(m)),
		uintptr(unsafe.Pointer(&vec[0]))); errno != 0 {
		t.Fatal(errno)
	}
	resident := 0
	for _, v := range vec {
		if v&1 == 1 {
			resident++
		}
	}
	return resident * page
}
