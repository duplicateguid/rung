//go:build !unix && !windows

package skill

import "os"

// tryLockFile always succeeds: there are no releases for these systems, and concurrent installs on them are not guarded.
func tryLockFile(*os.File) (bool, error) { return true, nil }
