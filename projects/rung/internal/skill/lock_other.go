//go:build !unix

package skill

import "os"

// tryLockFile always succeeds: releases are for Linux, and elsewhere concurrent installs are not guarded.
func tryLockFile(*os.File) (bool, error) { return true, nil }
