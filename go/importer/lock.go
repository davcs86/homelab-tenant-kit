package importer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// lockFile is the import lock's name in DATA_DIR; the guard never reads dot-names.
const lockFile = ".tenantkit-import.lock"

// ErrLocked refuses a process that cannot take the import lock: another serve or import holds it.
var ErrLocked = errors.New("importer: another process holds the import lock on DATA_DIR; refusing to start")

// Lock is the held import lock.
type Lock struct{ f *os.File }

// TakeLock takes an exclusive flock on dataDir's lockFile, creating dataDir (0700) and the file (0600) if missing. It
// never waits: a held lock is ErrLocked. The kernel releases the lock when the process exits.
func TakeLock(dataDir string) (*Lock, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("importer: create data directory: %w", err)
	}
	path := filepath.Join(dataDir, lockFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("importer: open the import lock: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w (%s)", ErrLocked, path)
		}
		return nil, fmt.Errorf("importer: take the import lock %s: %w", path, err)
	}
	return &Lock{f: f}, nil
}

// Release releases the lock; the file stays, so a waiting process never locks a file that is being removed.
func (l *Lock) Release() error {
	return errors.Join(syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN), l.f.Close())
}
