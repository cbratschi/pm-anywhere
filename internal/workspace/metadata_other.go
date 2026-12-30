//go:build !windows && !linux && (!darwin || !cgo)

package workspace

import (
    "fmt"
    "os"
)

// readEntryMetadata refuses destructive changes when host metadata
// cannot be checked with the current build.
func readEntryMetadata(_ *os.File, _ os.FileInfo) (replacementMetadata, error) {
    return replacementMetadata{}, fmt.Errorf("host metadata verification unavailable")
}

// restoreReplacementMetadata fails closed on unsupported hosts.
func restoreReplacementMetadata(_ *os.File, _ replacementMetadata) error {
    return fmt.Errorf("host metadata preservation unavailable")
}
