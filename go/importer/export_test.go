package importer

import "testing"

// SetFreeBytes replaces the free-space probe until the test ends.
func SetFreeBytes(t testing.TB, f func(dir string) (uint64, error)) {
	old := freeBytes
	freeBytes = f
	t.Cleanup(func() { freeBytes = old })
}

// SetBeforeCopy runs f between each copy's first look at the source and the copy, until the test ends.
func SetBeforeCopy(t testing.TB, f func()) {
	old := beforeCopy
	beforeCopy = f
	t.Cleanup(func() { beforeCopy = old })
}
