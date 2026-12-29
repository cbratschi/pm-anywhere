//go:build !windows

package workspace

import (
    "os"
    "syscall"
)

// lockFile holds a nonblocking kernel file lock until process/file close.
func lockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX | syscall.LOCK_NB) }
