package pm

import "pmanywhere/internal/chrome"

// frameBorder paints the Warp 4 frame within a logical client rectangle.
// The two outer rules and the inner face share the top-level frame inset.
func (v *ClientView) frameBorder(x, y, w, h, face int) {
    const rule = 1 // Width of each outer PM line in logical pels.

    if min(w, h) <= 2 * chrome.FrameInset {
        return
    }

    dark := pmColor(sysClrButtonDark)
    light := pmColor(sysClrButtonLight)

    v.controlEdge(x, y, w, h, dark, pmColor(clrBlack))
    v.controlEdge(x + rule, y + rule, w - 2 * rule, h - 2 * rule, light, dark)

    for inset := 2 * rule; inset < chrome.FrameInset; inset += rule {
        v.controlEdge(x + inset, y + inset, w - 2 * inset, h - 2 * inset, face, face)
    }
}
