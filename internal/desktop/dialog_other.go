//go:build !windows && (!darwin || !cgo)

package desktop

import pm "pmanywhere/runtime"

// openDialogWindow selects the portable suspended-frame renderer.
func (w *window) openDialogWindow(_ *pm.Presentation) dialogHost {
    return nil
}

// restyleWindows refreshes portable owner snapshots at their original
// positions and rebuilds the active frame using the new control palette.
func (w *window) restyleWindows(theme string) {
    for i, owner := range w.owners {
        if owner.pixels > 0 {
            w.refreshOwnerClient(num(i + 1), owner.view, owner.pixels)
        }
    }

    w.restyleFrame(theme)
}
