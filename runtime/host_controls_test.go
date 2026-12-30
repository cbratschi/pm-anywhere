package pm

import (
    "bytes"
    "testing"
)

// TestHostNotebook uses the original notebook renderer for both PM themes
// and confirms the exact visible tab geometry controls actual host input.
func TestHostNotebook(t *testing.T) {
    const (
        width  = 800
        height = 440
        active = 1
    )

    for _, theme := range []string{"warp4", "warp3"} {
        n := RenderHostNotebook(theme, []string{"Programs", "Favorites", "Settings"}, active, width, height)

        if n == nil || n.Image.Bounds().Dx() != width || n.Content.Empty() {
            t.Fatal("missing native PM notebook", theme)
        }

        for _, tab := range n.tabs {
            if tab.part == majorTab && n.PageAt(tab.x + tab.w / 2, height - tab.y - tab.h / 2 - 1) != tab.page - 1 {
                t.Fatal("host page hit differs from shared notebook", theme, tab)
            }
        }
    }

    const buttonWidth, buttonHeight = 120, 26

    normal := HostPushButton("warp4", "Launch", buttonWidth, buttonHeight, false, false, true)
    pressed := HostPushButton("warp4", "Launch", buttonWidth, buttonHeight, true, false, true)

    if bytes.Equal(normal.Pix, pressed.Pix) {
        t.Fatal("PM press appearance did not change")
    }
}
