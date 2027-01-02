//go:build windows

package workspace

import (
    "errors"
    "os"
    "time"

    "golang.org/x/sys/windows"
)

// lockContended distinguishes an active owner from other lock failures.
func lockContended(err error) bool {
    return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// lockFile holds an exclusive lock on the first byte until file close.
func lockFile(f *os.File) error {
    var overlapped windows.Overlapped

    return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &overlapped)
}

// waitForReader allows a short-lived reader without FILE_SHARE_DELETE to
// finish. Windows may deny access to the destination or report a sharing
// violation on the source. A permanent denial must surface to the caller.
func waitForReader(err error, attempt int) bool {
    const (
        firstDelay = 10 * time.Millisecond // Yield promptly to a reader of the previous file.
        retries    = 8                     // Cover observed one-second holds with at most 2.55 s total sleep.
    )

    if attempt >= retries || !errors.Is(err, windows.ERROR_ACCESS_DENIED) &&
        !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
        return false
    }

    time.Sleep(firstDelay << attempt)

    return true
}
