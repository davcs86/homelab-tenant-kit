//go:build linux

package importer

import (
	"os"

	"golang.org/x/sys/unix"
)

// dropCache asks the kernel to drop length bytes of f from offset out of the page cache. The pages are clean (read, or
// synced), so it only frees memory; it is advice, and a failure leaves them for reclaim.
func dropCache(f *os.File, offset, length int64) {
	_ = unix.Fadvise(int(f.Fd()), offset, length, unix.FADV_DONTNEED)
}
