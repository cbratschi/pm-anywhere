package desktop

import (
    "fmt"
    "strings"
    "testing"

    pm "pmanywhere/runtime"
)

// TestMenuLanguage verifies that unknown nested commands preserve the menu's
// original language while separators and shortcuts permit full translation.
func TestMenuLanguage(t *testing.T) {
    opts := Options{Language: "de"}
    menu := []pm.Menu{{
        Label: "~File",
        Children: []pm.Menu{{
            Label: "~Open...\bCtrl+O",
        }, {}, {
            Label: "~Quit",
        }},
    }}

    if !opts.translatesMenu(menu) ||
        opts.label(menu[0].Children[0].Label) != "Ö~ffnen...\bCtrl+O" {
        t.Fatal("a complete menu lost its translation or shortcut")
    }

    menu[0].Children[2].Label = "~Custom"

    if opts.translatesMenu(menu) {
        t.Fatal("a partial translation changed the menu language")
    }
}

// TestPreferences checks presets and language fallback without opening a display.
func TestPreferences(t *testing.T) {
    for _, theme := range []string{"warp4", "warp3", "candybarz", "ecs", "native"} {
        opts := Options{Language: "de", Theme: theme}

        if err := opts.Validate(); err != nil {
            t.Error(err)
        }

        if opts.label("~File") != "~Datei" || opts.label("~Custom") != "~Custom" {
            t.Fatal(opts)
        }
    }

    for _, opts := range []Options{{Language: "it", Theme: "ecs"}, {Language: "en", Theme: "unknown"}} {
        if opts.Validate() == nil {
            t.Errorf("accepted %+v", opts)
        }
    }
}

// checkHostMenu invokes the platform-specific system menu return command
// when the host offers it. Other platforms use the Window menu.
var checkHostMenu func() error

// checkWindowRoles inspects the native owner chain on Windows and macOS.
// Other platforms draw suspended owners inside the shared application frame.
var checkWindowRoles func(*window) error

// checkDialogThemes changes the style with a live modal stack, including
// native window decorations. All owners must change before the dialog ends.
func (w *window) checkDialogThemes() error {
    depth := len(w.owners)
    title := w.guest.Title()
    bounds := call("wm", "geometry", ".")

    for _, theme := range []string{"warp3", "ecs", "candybarz", "native", "warp4"} {
        event := []string{"theme", theme}

        if w.Theme == "native" {
            call("set", "::pending", "")

            if checkHostMenu != nil {
                if err := checkHostMenu(); err != nil {
                    return err
                }
            } else {
                call(call("set", "::hostMenu"), "invoke", "OS/2 Warp 4")
            }

            event = strings.Fields(call("nextEvent", "0"))

            if len(event) != 2 || event[0] != "theme" || event[1] != theme {
                return fmt.Errorf("missing native theme command, got %v", event)
            }
        }

        if err := w.dispatch(event); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if w.Theme != theme || call("set", "::theme") != theme ||
            w.guest.Title() != title || len(w.owners) != depth ||
            call("winfo", "ismapped", ".") != "1" {
            return fmt.Errorf("dialog state lost under %s", theme)
        }

        if checkWindowRoles != nil {
            if err := checkWindowRoles(w); err != nil {
                return err
            }
        }

        for i, owner := range w.owners {
            if owner.host == nil {
                continue
            }

            var actual string

            owner.host.withParent(func() {
                actual = call("set", "::theme")
            })

            if actual != theme || w.ownerGeometry(i + 1) == "" {
                return fmt.Errorf("owner %d retained %s after selecting %s", i + 1, actual, theme)
            }
        }
    }

    if current := call("wm", "geometry", "."); current != bounds {
        return fmt.Errorf("theme switch moved %q from %s to %s", title, bounds, current)
    }

    return nil
}
