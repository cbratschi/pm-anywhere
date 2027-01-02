//go:build !windows

package workspace

import (
    "errors"
    "os"
    "syscall"
)

// lockContended identifies another open owner of a nonblocking file lock.
func lockContended(err error) bool {
    return errors.Is(err, syscall.EWOULDBLOCK)
}

// lockFile holds a nonblocking kernel file lock until process/file close.
func lockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX | syscall.LOCK_NB) }

// waitForReader always declines a retry because Unix readers do not block
// an atomic rename. Propagate the original error without any delay.
func waitForReader(_ error, _ int) bool {
    return false
}
