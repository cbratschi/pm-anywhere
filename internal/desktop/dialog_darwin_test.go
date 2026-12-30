//go:build darwin && cgo

package desktop

import (
    "bytes"
    "fmt"
    "strings"
)

// init enables the AppKit ownership check in the shared Tk tests.
func init() {
    checkWindowRoles = checkMacOwners
}

// checkMacOwners verifies that Aqua attached each child to the preceding
// interpreter's window and successfully installed the modal event monitor.
func checkMacOwners(w *window) error {
    const noMonitor = 0 // No AppKit event monitor token.

    if !dockIconActive {
        return fmt.Errorf("AppKit did not accept the application Dock icon")
    }

    root := w.guest.Presentation

    for root.DialogOwner() != nil {
        root = root.DialogOwner()
    }

    want := dockIcon

    if id := root.FrameIconID(); id > 0 {
        if art := w.guest.Image.Icon(id); art != nil {
            want = pngData(art)
        }
    }

    if !bytes.Equal(activeDockIcon, want) {
        return fmt.Errorf("Dock artwork differs from the document icon")
    }

    child := macDrawable()

    for i := len(w.owners) - 1; i >= 0; i-- {
        host, ok := w.owners[i].host.(*macDialog)

        if !ok || !host.visible || host.child != child || host.monitor == noMonitor {
            return fmt.Errorf("Aqua dialog %d has no active owner (%+v)", i, host)
        }

        if child == macDrawable() {
            var area []string

            host.withParent(func() {
                area = macMonitorArea()
            })

            //the first command word is the procedure name
            got := call("monitorArea") + " " + call("monitorArea", "1")
            want := strings.Join(area[1:], " ")

            if got != want {
                return fmt.Errorf("dialog monitor %s differs from its owner's %s", got, want)
            }
        }

        child = host.drawable
    }

    return nil
}
