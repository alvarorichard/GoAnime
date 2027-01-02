//go:build windows

// Package updater checks for, verifies and installs new GoAnime releases.
package updater

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// updateLock holds an exclusive lock on the update lock file for the lifetime
// of PerformUpdate or Rollback. Windows releases the lock when the handle is
// closed, including when the process exits.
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
	overlapped := new(windows.Overlapped)
	err = windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		overlapped,
	)
	if err != nil {
		_ = f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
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
	overlapped := new(windows.Overlapped)
	_ = windows.UnlockFileEx(windows.Handle(l.file.Fd()), 0, 1, 0, overlapped)
	_ = l.file.Close()
	l.file = nil
}
