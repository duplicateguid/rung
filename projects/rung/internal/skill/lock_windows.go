//go:build windows

package skill

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// tryLockFile takes the exclusive lock on f unless someone holds it, without waiting. Closing f releases the lock,
// and the system releases it when its holder exits however it exits, so a dead holder never blocks anyone.
func tryLockFile(f *os.File) (bool, error) {
	const (
		flags    = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
		reserved = 0
		lowBytes = 1
	)
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, reserved, lowBytes, 0, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
