//go:build (darwin && cgo) || linux || windows

package main

import (
    "os"
    "testing"

    "pmanywhere/internal/workspace"
)

// TestSessionMemory samples this process and prevents duplicate readings
// for a Live C: member. A missing PID must never refer to the launcher.
func TestSessionMemory(t *testing.T) {
    host := workspace.RunningSession{PID: os.Getpid(), Key: liveHostKey}

    if value := sessionMemory(host); value == "" || value == "Shared" || value == "—" {
        t.Fatalf("missing host memory: %q", value)
    }

    host.Key = liveMemberKey

    if sessionMemory(host) != "Shared" || sessionMemory(workspace.RunningSession{}) != "—" {
        t.Fatal("shared or missing process reported a private working set")
    }
}
