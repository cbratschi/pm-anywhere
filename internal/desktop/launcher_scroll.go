package desktop

import (
    "image"
    "strconv"
    "strings"

    pm "pmanywhere/runtime"
)

// dialog services the same PM scrollbars as the notebook while waiting
// for a modal choice. Tcl remains asleep until the next control event.
func (a *launcherArtwork) dialog(theme, window, choice string, words ...string) (string, error) {
    if _, err := evalWords(words...); err != nil {
        return "", err
    }

    defer call("launcherCloseDialog", window)

    return a.waitDialog(theme, window, choice)
}

// waitDialog runs a mapped dialog until a choice is ready. A file picker
// can repeat this wait after a preview without rebuilding the list.
func (a *launcherArtwork) waitDialog(theme, window, choice string) (string, error) {
    for {
        result, err := evalWords("launcherWait", choice)

        if err != nil || result != "" {
            return result, err
        }

        if dpi := rasterDPIFor(window, a.points); dpi != a.device {
            a.device = dpi

            a.dialogImages(theme)
            call("launcherRefreshBars", window)
        }

        a.scrollbars(theme)
    }
}

// scrollbars drains only launcher input. The client event queue and
// guest capture stay independent of scans through host files and text.
func (a *launcherArtwork) scrollbars(theme string) {
    //launcherNextScroll emits trusted widget paths and numeric viewport fields
    const (
        widget = iota
        kind
        horizontal
        vertical
        width
        height
        first
        last
        fields
    )

    const (
        fractionBits = 64 // Keep Tk's double precision when converting a thumb position.
        shortest     = -1 // Round-trip the original fraction without extra decimal places.
    )

    for {
        event := strings.Fields(call("launcherNextScroll"))

        if len(event) != fields {
            return
        }

        path, action := event[widget], event[kind]
        x, y := number(event[horizontal]), number(event[vertical])
        size := image.Pt(number(event[width]), number(event[height]))
        start, _ := strconv.ParseFloat(event[first], fractionBits)
        end, _ := strconv.ParseFloat(event[last], fractionBits)
        bar := a.bars[path]

        if bar == nil {
            bar = &pm.HostScrollbar{}
            a.bars[path] = bar
        }

        if action != "wheel" {
            //a captured thumb still follows y when x leaves the shaft
            x = a.logicalPoint(x, 0).X
            y = a.logicalPoint(0, y).Y
        }

        logicalHeight := size.Y * logicalDPI / a.points
        frame := bar.Update(theme, start, end, logicalHeight, a.device, action, x, y)

        if frame.Image == nil {
            call("launcherStopRepeat", path)

            continue
        }

        name := "pmLauncherScroll" + path

        a.publish(name, frame.Image, size)

        args := []string{"launcherPaintScroll", path, name, num(frame.Delay)}

        switch {
            case frame.Lines != 0:
                args = append(args, "scroll", num(frame.Lines), "units")

            case frame.Pages != 0:
                args = append(args, "scroll", num(frame.Pages), "pages")

            case frame.Position != nil:
                args = append(args, "moveto", strconv.FormatFloat(*frame.Position, 'f', shortest, fractionBits))
        }

        call(args...)
    }
}
