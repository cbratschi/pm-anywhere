//go:build !darwin

package pmfont

// systemPickerFaces limits portable builds to bundled and explicitly supplied
// faces. A browser session never enumerates fonts on the host machine.
func systemPickerFaces() []PickerFace {
    return nil
}
