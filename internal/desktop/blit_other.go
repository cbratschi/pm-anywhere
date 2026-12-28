//go:build !windows

package desktop

import "image"

// frameImage returns nil so the portable renderer paints a suspended client.
func frameImage(remaining int) *image.RGBA {
    return nil
}
