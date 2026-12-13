package importer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// scratchDir is where an attempt copies the source; only the import lock's holder creates or removes it.
const scratchDir = ".tenantkit-import-scratch"

// freeMargin is added to three times the source's size: the space DATA_DIR must have free before a copy.
const freeMargin = 64 << 20

// copyTries bounds the copies of a source that changes while it is copied; then it is refused.
const copyTries = 3

// sqliteSuffixes are the source's files: the database, its WAL and its shared memory.
var sqliteSuffixes = []string{"", "-wal", "-shm"}

// Tests replace these: the free bytes of dir's filesystem, and a hook between a copy's first look and the copy.
var (
	freeBytes = func(dir string) (uint64, error) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(dir, &st); err != nil {
			return 0, err
		}
		return st.Bavail * uint64(st.Bsize), nil
	}
	beforeCopy = func() {}
)

// source is what identifies a source file: its path, and the size and SHA-256 of the database and its WAL. The shared
// memory is copied but not compared: it is an index SQLite rebuilds.
type source struct {
	Path              string
	Size, WALSize     int64
	SHA256, WALSHA256 string
}

// fileState is what a copy compares before and after: a file's size, modification time and inode.
type fileState struct {
	exists bool
	size   int64
	mtime  int64
	ino    uint64
}

// states looks at the source's files; a missing one is a state too.
func states(path string) ([3]fileState, error) {
	var out [3]fileState
	for i, suffix := range sqliteSuffixes {
		info, err := os.Stat(path + suffix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, fmt.Errorf("importer: %w", err)
		}
		out[i] = fileState{exists: true, size: info.Size(), mtime: info.ModTime().UnixNano()}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			out[i].ino = st.Ino
		}
	}
	return out, nil
}

// copyChunk is how much of a copy is written before it is flushed to disk and dropped from the page cache. The page
// cache a process dirties is charged to its memory cgroup: an unbounded copy of a source larger than the container's
// memory limit lets the kernel kill the importer while its own memory is a few MiB, whenever writeback falls behind
// (seen at 128m with a 2.6 GB source). Flushing every chunk bounds the copy's dirty and cached pages to about one
// chunk plus the buffer, whatever the source's size.
const copyChunk = 8 << 20

// copyBuffer is the size of each read and write of a copy.
const copyBuffer = 1 << 20

// copyFile copies src to dst, or only reads it when dst is "", and returns its size and SHA-256; a missing src is
// size 0 and no hash. Every copyChunk bytes the copy is synced and both files' pages are dropped from the cache.
func copyFile(src, dst string) (int64, string, error) {
	in, err := os.Open(src)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("importer: %w", err)
	}
	defer in.Close()
	h := sha256.New()
	w := io.Writer(h)
	var out *os.File
	if dst != "" {
		if out, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
			return 0, "", fmt.Errorf("importer: %w", err)
		}
		defer out.Close()
		w = io.MultiWriter(h, out)
	}
	n, err := copyBounded(w, in, out)
	if err == nil && out != nil {
		err = out.Close()
	}
	if err != nil {
		return 0, "", fmt.Errorf("importer: copy %s: %w", src, err)
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// copyBounded copies in to w, which writes to out unless out is nil, and every copyChunk bytes, and at the end, syncs
// out and drops the bytes since the last flush from both files' page cache.
func copyBounded(w io.Writer, in, out *os.File) (int64, error) {
	buf := make([]byte, copyBuffer)
	var n, flushed int64
	flush := func() error {
		if n == flushed {
			return nil
		}
		if out != nil {
			if err := out.Sync(); err != nil {
				return err
			}
			dropCache(out, flushed, n-flushed)
		}
		dropCache(in, flushed, n-flushed)
		flushed = n
		return nil
	}
	for {
		m, rerr := in.Read(buf)
		if m > 0 {
			if _, err := w.Write(buf[:m]); err != nil {
				return n, err
			}
			n += int64(m)
			if n-flushed >= copyChunk {
				if err := flush(); err != nil {
					return n, err
				}
			}
		}
		if errors.Is(rerr, io.EOF) {
			return n, flush()
		}
		if rerr != nil {
			return n, rerr
		}
	}
}

// identify reads, and copies into dir unless it is "", the database at path and its WAL and shared memory.
func identify(path, dir string) (source, error) {
	id := source{Path: path}
	for _, suffix := range sqliteSuffixes {
		dst := ""
		if dir != "" {
			dst = filepath.Join(dir, filepath.Base(path)+suffix)
		}
		size, sum, err := copyFile(path+suffix, dst)
		if err != nil {
			return source{}, err
		}
		switch suffix {
		case "":
			id.Size, id.SHA256 = size, sum
		case "-wal":
			id.WALSize, id.WALSHA256 = size, sum
		}
	}
	return id, nil
}

// copySource copies the source into a fresh scratch directory under dataDir, again while its files change between
// the looks before and after a copy. It returns the copy's path and the source's identity.
func copySource(path, dataDir string) (string, source, error) {
	dir := filepath.Join(dataDir, scratchDir)
	for range copyTries {
		before, err := states(path)
		if err != nil {
			return "", source{}, err
		}
		beforeCopy()
		if err := os.RemoveAll(dir); err != nil {
			return "", source{}, fmt.Errorf("importer: remove the scratch directory: %w", err)
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return "", source{}, fmt.Errorf("importer: create the scratch directory: %w", err)
		}
		id, err := identify(path, dir)
		if err != nil {
			return "", source{}, err
		}
		after, err := states(path)
		if err != nil {
			return "", source{}, err
		}
		if before == after {
			return filepath.Join(dir, filepath.Base(path)), id, nil
		}
	}
	return "", source{}, &Refusal{Code: CodeSourceChanged}
}

// roomFor refuses with low_disk unless dataDir's filesystem has three times size plus freeMargin free.
func roomFor(dataDir string, size int64) error {
	free, err := freeBytes(dataDir)
	if err != nil {
		return fmt.Errorf("importer: free space on DATA_DIR: %w", err)
	}
	if free < 3*uint64(size)+freeMargin {
		return &Refusal{Code: CodeLowDisk}
	}
	return nil
}
