package chrome

import (
    "bytes"
    "testing"
)

// TestCaptionStates guards against identical minimize, maximize and restore art.
func TestCaptionStates(t *testing.T) {
    for _, theme := range []string{"warp3", "warp4", "candybarz", "ecs"} {
        for _, size := range []int{18, 24, 27, 36} {
            seen := map[string]bool{}

            for _, kind := range []string{"min", "max", "restore", "close", ToolMenu} {
                if theme == "warp3" && kind == "close" {
                    continue
                }

                data := Control(theme, kind, size, false).Pix

                if seen[string(data)] || bytes.Equal(data, Control(theme, kind, size, true).Pix) {
                    t.Fatalf("%s %s at %d pixels", theme, kind, size)
                }

                seen[string(data)] = true
            }
        }
    }
}
