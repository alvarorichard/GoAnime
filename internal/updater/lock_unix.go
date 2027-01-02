//go:build !windows

// Package updater checks for, verifies and installs new GoAnime releases.
package updater

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// updateLock holds an exclusive advisory lock on the update lock file for the
// lifetime of PerformUpdate or Rollback. The kernel drops the lock if the
// process exits, even on a crash.
type updateLock struct {
	file *os.File
}

func acquireUpdateLock(currentExe string) (*updateLock, error) {
	lockPath := updateLockPath(currentExe)
	// #nosec G304 -- lockPath is derived from the running executable.
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("failed to open update lock %s: %w", lockPath, err)
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return nil, ErrUpdateInProgress
		}
		return nil, fmt.Errorf("failed to lock %s: %w", lockPath, err)
	}
	return &updateLock{file: f}, nil
}

func (l *updateLock) release() {
	if l == nil || l.file == nil {
		return
	}
	_ = unix.Flock(int(l.file.Fd()), unix.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}
