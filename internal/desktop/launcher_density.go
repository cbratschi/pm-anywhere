package desktop

import (
    "image"
    "image/color"
    "image/draw"
    "runtime"

    "pmanywhere/internal/chrome"

    pm "pmanywhere/runtime"
)

// launcherArtwork keeps Tk placement in screen points and paints PM
// controls at the device density of the window that owns them.
type launcherArtwork struct {
    points   int // Tk points in one logical PM inch.
    device   int // Backing pixels in one logical PM inch.
    bars     map[string]*pm.HostScrollbar
    fallback *image.RGBA // Resampled PM Anywhere artwork for the current backing scale.
    rasters  rasterCache
    images   map[string]bool
    actions  []string // Modal button captions to repaint when backing density changes.
}

// launcherFolderLabel describes the file manager command on this platform.
// The dialog controls and their PM button images need the same caption.
func launcherFolderLabel() string {
    if runtime.GOOS == "darwin" {
        return "Show in Finder"
    }

    return "Show folder"
}

// newLauncherArtwork fits the logical minimum inside the current work
// area without letting a Retina scale change the size of a hit target.
func newLauncherArtwork(minWidth, minHeight int) *launcherArtwork {
    requested := displayDPI(monitorDPI(), call("set", "::pmPercent"))
    dpi := number(call("launcherDensity", num(requested), num(logicalDPI), num(minWidth), num(minHeight)))

    //reserve the complete PM scrollbar before Tk packs the owner
    width := (pm.ChoiceBarWidth * dpi + logicalDPI - 1) / logicalDPI
    height := (pm.HostScrollbarHeight() * dpi + logicalDPI - 1) / logicalDPI

    call("set", "::launcherFolderLabel", launcherFolderLabel())
    call("set", "::launcherBarWidth", num(width))
    call("set", "::launcherBarHeight", num(height))

    return &launcherArtwork{
        points: dpi,
        images: make(map[string]bool),
        bars:   make(map[string]*pm.HostScrollbar),
    }
}

// bounds rounds the endpoints of each edge consistently with the shared
// painter, including the right and bottom boundaries at fractional zoom.
func (a *launcherArtwork) bounds(r image.Rectangle) image.Rectangle {
    return image.Rect(
        pixels(r.Min.X, a.points),
        pixels(r.Min.Y, a.points),
        pixels(r.Max.X, a.points),
        pixels(r.Max.Y, a.points),
    )
}

// logicalPoint inverts PM edge rounding for a Tk click. The final point
// before a rounded boundary belongs to the pel on its left or above it.
func (a *launcherArtwork) logicalPoint(x, y int) image.Point {
    if x < 0 || y < 0 {
        const outside = -1 // A pointer release outside the notebook.

        return image.Pt(outside, outside)
    }

    return image.Pt(
        ((2 * x + 1) * logicalDPI - 1) / (2 * a.points),
        ((2 * y + 1) * logicalDPI - 1) / (2 * a.points),
    )
}

// notebook measures the canvas in PM pels before running the standard
// page layout. Fall back to point density if the full device surface
// would exceed the shared renderer's allocation bound.
func (a *launcherArtwork) notebook(theme string, labels []string, active, width, height int) *pm.HostNotebook {
    w := width * logicalDPI / a.points
    h := height * logicalDPI / a.points
    book := pm.RenderHostNotebookAtDPI(theme, labels, active, w, h, a.device)

    if book == nil && a.device > a.points {
        book = pm.RenderHostNotebookAtDPI(theme, labels, active, w, h, a.points)
    }

    return book
}

// aligned pads a fractional final point using the same raster placement
// as PM text. The last incomplete logical pel at a canvas edge must not
// stretch the entire image. A reduced backing keeps its allocation bound.
func (a *launcherArtwork) aligned(layer *image.RGBA, size image.Point) *image.RGBA {
    if a.device % a.points != 0 {
        return layer
    }

    backing := size.Mul(a.device / a.points)
    extra := backing.Sub(layer.Rect.Size())
    step := pixels(1, a.device) // Maximum padding for one incomplete PM pel.

    if extra.X < 0 || extra.Y < 0 || extra.X > step || extra.Y > step {
        return layer
    }

    return (rasterPlacement{backing: backing}).padded(layer)
}

// publish keeps the original PM raster on Aqua and a point-sized photo on
// other Tk implementations. Every state reuses its name during a resize.
func (a *launcherArtwork) publish(name string, layer *image.RGBA, size image.Point) {
    layer = a.aligned(layer, size)

    if !a.rasters.upload(name, layer, size) {
        frame := resample(layer, size.X, size.Y)

        call("image", "create", "photo", name, "-data", photo(frame), "-format", "png")
    }

    a.images[name] = true
}

// close releases the Tk image and its backing after the widgets are gone.
func (a *launcherArtwork) close() {
    for name := range a.images {
        call("image", "delete", name)
    }

    a.rasters.close()
}

// buttonSize includes the final partial Tk point when the work area
// limits the PM scale. Rounding the point and device heights separately
// would otherwise force Tk to rescale the entire button.
func (a *launcherArtwork) buttonSize(width, height int) image.Point {
    if a.device > a.points && a.device % a.points == 0 {
        source := image.Pt(pixels(width, a.device), pixels(height, a.device))
        placement, _ := placeDevice(image.Point{}, source, a.device / a.points)

        return placement.points
    }

    return image.Pt(pixels(width, a.points), pixels(height, a.points))
}

// button registers the PM normal, pressed and disabled views for a single
// host action. All three views have the same Tk dimensions.
func (a *launcherArtwork) button(index int, theme, label string, width int, primary bool) {
    const height = 26 // Logical PM button height in the workplace.

    size := a.buttonSize(width, height)
    key := "pmLauncherButton" + num(index)
    states := []struct {
        suffix            string
        pressed, disabled bool
    }{
        {"Normal", false, false},
        {"Pressed", true, false},
        {"Disabled", false, true},
    }
    args := []string{"launcherButtonArt", label}

    for _, state := range states {
        frame := pm.HostPushButtonAtDPI(
            theme, label, width, height, state.pressed, state.disabled, primary, a.device,
        )
        name := key + state.suffix

        a.publish(name, frame, size)

        args = append(args, name)
    }

    call(args...)
}

// combos gives each workplace drop-down the PM button, paper and insets
// of a read-only WC_COMBOBOX. Text placement uses the same rounded edges
// as the notebook, independent of the monitor's backing scale.
func (a *launcherArtwork) combos(theme string) {
    if theme == "native" {
        return
    }

    //logical PM widths include the selection and the shared arrow strip
    const (
        fieldHeight   = 24 // One LauncherBody line with the PM bevel and text margins.
        categoryWidth = 150
        orderWidth    = 150
        settingWidth  = 180
        driveWidth    = 58
        letterWidth   = 48
    )

    for role, width := range map[string]int{
        "category": categoryWidth,
        "sort":     orderWidth,
        "setting":  settingWidth,
        "drive":    driveWidth,
        "letter":   letterWidth,
    } {
        layer, text := pm.HostComboAtDPI(theme, width, fieldHeight, a.device)
        name := "pmLauncherCombo" + role
        box := a.bounds(text)

        a.publish(name, layer, a.buttonSize(width, fieldHeight))
        call("set", "::launcherCombo(" + role + ")", call("list", name, num(box.Min.X), num(box.Min.Y), num(box.Dx()), num(box.Dy())))
    }
}

// caption publishes the same PM window controls used by guest frames.
// The icons keep their point dimensions on a change of backing density.
func (a *launcherArtwork) caption(theme string) {
    titleSide := captionCell(theme)
    size := a.buttonSize(titleSide, titleSide)
    side := pixels(titleSide, a.device)
    names := []string{"list"}

    for _, kind := range []string{"min", "close", "max", "restore", chrome.ToolMenu} {
        name := "pmLauncherCaption" + kind

        for _, down := range []bool{false, true} {
            icon := chrome.Control(theme, kind, side, down)
            layer := image.NewRGBA(icon.Bounds())
            key := name

            if down {
                key += "Down"
            }

            draw.Draw(layer, layer.Bounds(), icon, image.Point{}, draw.Src)
            a.publish(key, layer, size)
        }

        names = append(names, name)
    }

    call("set", "::workspaceCaption", call(names...))
}

// dialogImages redraws the controls when a dialog moves between displays.
// Labels and actions stay bound to the same widgets.
func (a *launcherArtwork) dialogImages(theme string) {
    const buttonWidth = 148 // Logical PM width for dialog actions.

    a.caption(theme)
    a.combos(theme)

    if theme != "native" {
        for _, state := range []string{"Off", "On"} {
            layer, side := pm.HostCheckboxAtDPI(theme, state == "On", a.device)

            a.publish("pmLauncherCheck" + state, layer, a.buttonSize(side, side))
        }
    }

    for i, label := range a.actions {
        a.button(i, theme, label, buttonWidth, false)
    }
}

// launcherIconName identifies one original program image across all pages.
func launcherIconName(index int) string {
    return "pmLauncherIcon" + num(index)
}

// applicationIcon decodes the full-size fallback once per backing scale.
// Each entry gets a private copy so disabled items can be grayed independently.
func (a *launcherArtwork) applicationIcon(original image.Image) *image.RGBA {
    if original != nil {
        return launcherIcon(original, a.device)
    }

    if a.fallback == nil || a.fallback.Rect.Dx() != pixels(launcherIconSide, a.device) {
        a.fallback = launcherIcon(nil, a.device)
    }

    icon := image.NewRGBA(a.fallback.Bounds())

    copy(icon.Pix, a.fallback.Pix)

    return icon
}

// workplaceImages prepares all caption and application images for the calls
// that construct the Tk window. A monitor change updates the same names.
func (a *launcherArtwork) workplaceImages(theme string, choices []ApplicationChoice) {
    a.caption(theme)
    a.combos(theme)

    size := a.buttonSize(launcherIconSide, launcherIconSide)

    for i, choice := range choices {
        icon := a.applicationIcon(choice.Icon)

        if choice.Showcase {
            for y := range icon.Rect.Dy() {
                for x := range icon.Rect.Dx() {
                    pixel := icon.RGBAAt(x, y)
                    gray := color.GrayModel.Convert(pixel).(color.Gray).Y

                    icon.SetRGBA(x, y, color.RGBA{R: gray, G: gray, B: gray, A: pixel.A})
                }
            }
        }

        a.publish(launcherIconName(i), icon, size)
    }
}

// launcherButtons installs the shared WC_BUTTON artwork. Tk supplies
// mouse and keyboard activation while PM draws the face and its label.
func (a *launcherArtwork) launcherButtons(theme string) {
    //logical PM widths keep all variants of a button in the same slot
    const (
        launchWidth   = 100
        openWidth     = 130
        filesWidth    = 148
        favoriteWidth = 140
        saveWidth     = 140
        mountWidth    = 112
        finderWidth   = 122
    )

    buttons := []struct {
        label   string
        width   int
        primary bool
    }{
        {"Launch", launchWidth, true},
        {"Open program…", openWidth, false},
        {"Shared C:…", openWidth, false},
        {"Installed programs", filesWidth, false},
        {"Command prompt…", favoriteWidth, false},
        {"View / Export files…", filesWidth, true},
        {"Add to favorites", favoriteWidth, false},
        {"Remove favorite", favoriteWidth, false},
        {"Save preferences", saveWidth, true},
        {"Mount folder…", mountWidth, false},
        {"End session…", openWidth, false},
        {"Reset / Restore…", openWidth, false},
        {launcherFolderLabel(), finderWidth, false},
    }

    for i, button := range buttons {
        a.button(i, theme, button.label, button.width, button.primary)
    }

    call("launcherApplyButtons")
}
