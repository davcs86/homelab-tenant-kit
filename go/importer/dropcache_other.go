//go:build !linux

package importer

import "os"

// dropCache is Linux-only advice; elsewhere the synced pages are left for reclaim.
func dropCache(*os.File, int64, int64) {}
