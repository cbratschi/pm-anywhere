package desktop

import (
    "fmt"
    "slices"
    "strings"

    pm "pmanywhere/runtime"
)

// themes defines the order used by Ctrl+Shift+T and the frame system menu.
// The renderer redraws the same window when the selection changes.
var themes = []string{"warp4", "warp3", "candybarz", "ecs", "native"}

// Options selects the initial chrome and language for a seamless host window.
type Options struct {
    Language     string            // Language code for translated controls, currently en or de.
    Theme        string            // Frame renderer. Warp 4 is the launcher default.
    Workspace    *WorkspaceOptions // Optional persistent native profile.
    LiveDesktop  bool              // Explicit opt-in for one shared group of installed PM programs.
    Desktop      *DesktopHost      // Native launcher pipe and per-member tracking for that group.
    SharedDrive  bool              // Installed programs use the common system volume.
    SessionEnded *bool             // Set on a confirmed emergency stop to retain the last saved drive.
}

// DriveLabel describes the session's C: drive without exposing any host path.
func (o Options) DriveLabel() string {
    switch {
        case o.LiveDesktop && o.SharedDrive:
            return o.label("Live desktop · Shared C:")

        case o.SharedDrive:
            return o.label("Shared C:")

        case o.Workspace != nil:
            return o.label("Private C:")

        default:
            return o.label("Temporary C:")
    }
}

// installSessionMenu supplies host-only commands to the running window.
// The normal Close command is still dispatched through the guest queue.
func (o Options) installSessionMenu(parent string) {
    warning := o.label("All windows in this session will close. Unsaved changes may be lost.")

    if o.LiveDesktop && o.SharedDrive {
        warning += "\n\n" + o.label("Other programs keep running. Changes to Shared C: from all programs will be discarded at the end.")
    }

    call(
        "sessionMenu",
        parent,
        o.DriveLabel(),
        o.label("End session…"),
        o.label("End this session?"),
        warning,
        o.label("Command prompt…"),
    )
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
