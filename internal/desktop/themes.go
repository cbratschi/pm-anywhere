package desktop

import (
    "fmt"
    pm "pmanywhere/runtime"
    "slices"
    "strings"
)

// themes defines the order used by Ctrl+Shift+T and the frame system menu.
// The renderer redraws the same window when the selection changes.
var themes = []string{"warp4", "warp3", "candybarz", "ecs", "native"}

// Options selects the initial chrome and language for a seamless host window.
type Options struct {
    Language  string            // Language code for translated controls, currently en or de.
    Theme     string            // Frame renderer. Warp 4 is the launcher default.
    Workspace *WorkspaceOptions // Optional persistent native profile.

}

// WorkspaceOptions defines host-only mount selection and warnings.
type WorkspaceOptions struct {
    MountFolder   func(*pm.Drive, string, string, bool) error
    Sync          func(*pm.Drive, bool) error // Explicit checkpoint of mounted changes.
    MountWarnings []string
}

// Validate rejects unknown preferences before any guest instructions run.
func (o Options) Validate() error {
    if o.Language != "en" && o.Language != "de" {
        return fmt.Errorf("unknown language %q (choose en or de)", o.Language)
    }

    if !slices.Contains(themes, o.Theme) {
        return fmt.Errorf("unknown theme %q (choose %s)", o.Theme, strings.Join(themes, ", "))
    }

    return nil
}

// requestedTheme resolves a system menu selection or keyboard cycle without
// changing any window. A bad selection leaves the current theme intact.
func (o Options) requestedTheme(event []string) (string, error) {
    if len(event) > 1 {
        o.Theme = event[1]
    } else {
        o.Theme = themes[(slices.Index(themes, o.Theme) + 1) % len(themes)]
    }

    return o.Theme, o.Validate()
}

// selectTheme updates the visible dialog and every suspended owner.
// It returns an error for an unknown theme before touching any widgets.
func (w *window) selectTheme(event []string) error {
    theme, err := w.requestedTheme(event)

    if err != nil {
        return err
    }

    if w.Theme != theme {
        w.guest.SetControlTheme(theme)
        w.restyleWindows(theme)
    }

    return nil
}

// restyleFrame rebuilds one Tk frame in its current interpreter. It keeps
// the focused control and position when the host replaces the title bar.
func (w *window) restyleFrame(theme string) {
    w.Theme = theme

    call("beginRestyle")
    w.controls()
    call("endRestyle")
}
