//go:build unix

package skill

import (
	"errors"
	"os"
	"syscall"
)

// tryLockFile takes the exclusive lock on f unless someone holds it, without waiting. Closing f releases the lock,
// and the kernel releases it when its holder exits however it exits, so a dead holder never blocks anyone.
func tryLockFile(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
