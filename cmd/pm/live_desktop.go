package main

import (
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
    "os"

    "pmanywhere/internal/desktop"
    "pmanywhere/internal/workspace"
    pm "pmanywhere/runtime"
)

// Workplace object IDs are SHA-256 digests in lowercase hex. The pipe has
// fixed-size records and carries no text commands, arguments or host paths.
const (
    objectKeyBytes = sha256.Size * 2
    liveHostKey    = "shared-desktop-host"
    liveMemberKey  = "shared-desktop-member"
)

// launchPipe connects one Workplace to the process holding its volume
// lock. No network endpoint or writable request directory is involved.
type launchPipe struct {
    requests chan string
    done     chan struct{}
}

// newLaunchPipe bounds queued requests even if the guest host stops reading.
func newLaunchPipe() *launchPipe {
    return &launchPipe{
        requests: make(chan string, pm.MaxSessions),
        done:     make(chan struct{}),
    }
}

// validObjectKey rejects malformed records on both ends of the pipe.
// The desktop still has to resolve the ID against the locked drive.
func validObjectKey(key string) bool {
    if len(key) != objectKeyBytes {
        return false
    }

    digest, err := hex.DecodeString(key)

    return err == nil && hex.EncodeToString(digest) == key
}

// send queues one program request without blocking the launcher's UI.
func (p *launchPipe) send(key string) error {
    if !validObjectKey(key) {
        return fmt.Errorf("invalid Workplace program identifier")
    }

    select {
    case <-p.done:
        return fmt.Errorf("the live desktop has closed")

    default:
    }

    select {
    case p.requests <- key:
        return nil

    default:
        return fmt.Errorf("the live desktop has too many pending requests")
    }
}

// forward sends complete object keys to just the original child. Closing
// either side ends the sender without retrying on a later desktop.
func (p *launchPipe) forward(out io.WriteCloser, exited <-chan struct{}) {
    defer close(p.done)
    defer out.Close()

    for {
        select {
        case <-exited:
            return

        case key := <-p.requests:
            if n, err := io.WriteString(out, key); err != nil || n != objectKeyBytes {
                return
            }
        }
    }
}

// desktopKeys reads the inherited launcher pipe outside the event loop.
// EOF, partial records and invalid keys never become program selections.
func desktopKeys(reader io.Reader) <-chan string {
    requests := make(chan string, pm.MaxSessions)

    go func() {
        defer close(requests)

        var buf [objectKeyBytes]byte

        for {
            if _, err := io.ReadFull(reader, buf[:]); err != nil {
                return
            }

            key := string(buf[:])

            if !validObjectKey(key) {
                return
            }

            requests <- key
        }
    }()

    return requests
}

// liveSelection restricts live launches to registered PM objects. A
// document or one-time command grant belongs to its original selection.
func (app launcherApp) liveSelection() bool {
    return app.installed != nil && !app.terminal && !app.installed.commands && app.installed.document == ""
}

// liveController gives each member its own launch token while a separate
// host watchdog remains able to stop the entire system in an emergency.
func liveController() *desktop.DesktopHost {
    control := &desktop.DesktopHost{}

    var base string

    if os.Getenv("PMANYWHERE_LAUNCHER_CHILD") == "1" {
        control.Programs = desktopKeys(os.Stdin)
        base = os.Getenv(launchActivityBase)
    }

    if base == "" {
        base, _ = workplaceDirectory()
    }

    control.Track = func(name string) desktop.DesktopMember {
        lease, err := workspace.StartSession(base, workspace.RunningSession{
            Key:    liveMemberKey,
            Name:   name,
            Shared: true,
        })

        if err != nil {
            fmt.Fprintln(os.Stderr, "Running programs:", err)

            return nil
        }

        return lease
    }

    return control
}
