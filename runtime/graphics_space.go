package pm

import (
    "image"
    "maps"
    "math"
    "slices"

    "pmanywhere/internal/pmfont"
)

// drawingState contains the current attributes and mappings saved by GpiSavePS.
// Region and palette handles remain references to the original resources.
type drawingState struct {
    codePage    int // Code page for LCID_DEFAULT on this presentation space.
    model       affine
    defaultView affine           // CVTC_DEFAULTPAGE to CVTC_PAGE, independent of the device viewport.
    view        image.Rectangle  // Presentation page in device pixels.
    field       *image.Rectangle // Immutable inclusive graphics field in page units. Nil is unbounded.
    arc         [4]int           // P, Q, R and S of the current ellipse.
    pick        pair             // Pick aperture center in page coordinates.
    aperture    pair             // Zero selects the default character cell height.
    attrs       [5]attributeBundle
    palette     int
    colors      logicalColors
    bitmapIDs   map[int]int
}

// savedSpace stores legacy individual attributes alongside the structured state.
// Saving the selected bitmap or changing the draw controls is outside GpiSavePS.
type savedSpace struct {
    drawingState
    position pair
    ink      int
    hasInk   bool
    values   map[int]int
    fonts    map[int]pmfont.Face
}

// graphicsSpace owns an OS/2 presentation space. The save stack, path bracket,
// draw controls and inclusive model-space boundary have independent lifetimes.
type graphicsSpace struct {
    drawingState
    segments segmentChain // Retained picture and editing state live outside GpiSavePS.
    device   int
    options  int
    size     pair
    controls [lastDrawControl + 1]int
    boundary image.Rectangle
    saved    []savedSpace
    path     graphicsPath
}

// defaultSpace uses the associated device's pel dimensions for an implicit PS.
func defaultSpace(device int, size pair) *graphicsSpace {
    space := new(graphicsSpace)

    space.initialize(device, size)

    return space
}

// initialize replaces all saved and current attributes with the device
// defaults. A recycled micro PS starts with the same state as a new one.
func (s *graphicsSpace) initialize(device int, size pair) {
    if size[0] <= 0 || size[1] <= 0 {
        size = pair{deviceCaps[capWidth], deviceCaps[capHeight]}
    }

    *s = graphicsSpace{
        drawingState: drawingState{
            model:       identityTransform,
            defaultView: identityTransform,
            view:        image.Rect(0, 0, size[0], size[1]),
            arc:         [4]int{1, 1, 0, 0},
        },
        segments: segmentChain{mode: drawImmediate, edit: segmentInsert, initial: segmentDefaults},
        device:   device,
        options:  longFormat | pagePixels,
        size:     size,
        controls: [lastDrawControl + 1]int{displayControl: drawControlOn},
    }
}

// space gives window presentation spaces the same defaults as explicit PSs.
func (p *Presentation) space(h int) *graphicsSpace {
    if s := p.spaces[h]; s != nil {
        return s
    }

    s := defaultSpace(h, p.sizes[h])

    if len(p.spaces) < maxPresentationSpaces {
        p.spaces[h] = s
    }

    return s
}

// checkedSpace resolves a private PS or a borrowed window PS. Invalid handles
// and exhausted implicit PS storage must not create unreachable pictures.
func (p *Presentation) checkedSpace(h int) *graphicsSpace {
    if h == nullHandle {
        return nil
    }

    if s := p.spaces[h]; s != nil {
        return s
    }

    if !p.liveWindow(h) || len(p.spaces) >= maxPresentationSpaces {
        return nil
    }

    return p.space(h)
}

// pageDefault and the PU_* values select the unit of an OS/2 presentation
// page. GPIF_* controls the width of the coordinates supplied by the guest.
const (
    pageDefault        = 0      // Inherit the virtual device's pixel units.
    pageArbitrary      = 0x04   // PU_ARBITRARY.
    pagePixels         = 0x08   // PU_PELS.
    pageLowMetric      = 0x0c   // PU_LOMETRIC.
    pageHighMetric     = 0x10   // PU_HIMETRIC.
    pageLowEnglish     = 0x14   // PU_LOENGLISH.
    pageHighEnglish    = 0x18   // PU_HIENGLISH.
    pageTwips          = 0x1c   // PU_TWIPS.
    pageUnitMask       = 0xfc   // Bits 2 through 7 in flOptions.
    formatMask         = 0xf00  // Bits 8 through 11 in flOptions.
    defaultFormat      = 0      // GPIF_DEFAULT.
    longFormat         = 0x200  // GPIF_LONG.
    reservedOptions    = 0x03   // The low two option bits must be clear.
    preserveAttributes = 0x8000 // PS_NORESET.
)

// capWidth and the other DevQueryCaps selectors describe the virtual display.
const (
    capWidth          = 4  // CAPS_WIDTH, pixels.
    capHeight         = 5  // CAPS_HEIGHT, pixels.
    capColors         = 14 // CAPS_COLORS, number of displayable colors.
    capResolution     = 8  // CAPS_HORIZONTAL_RESOLUTION, pixels per meter.
    capFontResolution = 37 // CAPS_HORIZONTAL_FONT_RES, pixels per inch.
)

// unitPixels returns display pixels per OS/2 presentation page unit.
// A zero scale identifies an unsupported unit.
func unitPixels(units int) float64 {
    const (
        lowMetricPerMeter  = 10_000  // Tenths of a millimeter.
        highMetricPerMeter = 100_000 // Hundredths of a millimeter.
        lowEnglishPerInch  = 100     // Hundredths of an inch.
        highEnglishPerInch = 1000    // Thousandths of an inch.
        twipsPerInch       = 1440    // Twentieths of a typographic point.
    )

    switch units {
        case pageDefault, pageArbitrary, pagePixels:
            return 1

        case pageLowMetric:
            return float64(deviceCaps[capResolution]) / lowMetricPerMeter

        case pageHighMetric:
            return float64(deviceCaps[capResolution]) / highMetricPerMeter

        case pageLowEnglish:
            return float64(deviceCaps[capFontResolution]) / lowEnglishPerInch

        case pageHighEnglish:
            return float64(deviceCaps[capFontResolution]) / highEnglishPerInch

        case pageTwips:
            return float64(deviceCaps[capFontResolution]) / twipsPerInch
    }

    return 0
}

// configureSpace sets the page dimensions and initializes the default viewport.
// PS_NORESET keeps the current attributes when changing an existing page.
func (m *Machine) configureSpace(h, at, flags int, create bool) int {
    units, format := flags & pageUnitMask, flags & formatMask
    scale := unitPixels(units)

    if scale == 0 || format > longFormat || flags & reservedOptions != 0 {
        return pmFalse
    }

    var size pair

    if at != nullPointer {
        size = m.gpiPoint(at)
    }

    if size[0] < 0 || size[1] < 0 {
        return pmFalse
    }

    if units == pageDefault {
        units = pagePixels
    }

    if format == defaultFormat {
        format = longFormat
    }

    deviceSize := m.sizes[m.drawingWindow(h)]

    if deviceSize[0] <= 0 || deviceSize[1] <= 0 {
        deviceSize = pair{deviceCaps[capWidth], deviceCaps[capHeight]}
    }

    for i := range size {
        if size[i] == 0 {
            size[i] = int(math.Round(float64(deviceSize[i]) / scale))
        }
    }

    s := m.space(h)

    if !create && flags & preserveAttributes == 0 {
        m.resetSpace(h, s, resetAll)
    }

    s.setPage(size, deviceSize, units, format)

    return pmTrue
}

// setPage establishes the common initial viewport for GpiSetPS and for a
// metafile reset. Arbitrary coordinates cover the entire associated device.
func (s *graphicsSpace) setPage(size, deviceSize pair, units, format int) {
    scale := unitPixels(units)
    s.options = s.options & spaceOptions | units | format
    s.size = size
    s.view = image.Rect(
        0,
        0,
        max(1, int(math.Round(float64(size[0]) * scale))),
        max(1, int(math.Round(float64(size[1]) * scale))),
    )

    if units == pageArbitrary {
        s.view = image.Rect(0, 0, deviceSize[0], deviceSize[1])
    }
}

// resetAttrs, resetSegments and resetAll are the mutually exclusive GpiResetPS
// levels GRES_ATTRS, GRES_SEGMENTS and GRES_ALL from PMGPI.H.
const (
    resetAttrs    = 0x0001
    resetSegments = 0x0002
    resetAll      = 0x0004
)

// gpiResetPS resets the requested resources without erasing the device.
func (m *Machine) gpiResetPS(p params) int {
    h, level := p[0], p[1]
    s := m.checkedSpace(h)

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if level != resetAttrs && level != resetSegments && level != resetAll {
        return m.pmFailure(pmerrInvResetOptions)
    }

    m.resetSpace(h, s, level)

    return pmTrue
}

// resetSpace keeps the device, selected bitmap and page viewport at every
// reset level. Only GRES_ALL drops the PS's logical resources.
func (m *Machine) resetSpace(h int, s *graphicsSpace, level int) {
    defaults := defaultSpace(s.device, s.size)
    defaults.options, defaults.view = s.options, s.view

    if level != resetAttrs {
        m.discardSpaceClips(h, s, noSavedClips)
    }

    if level == resetAll {
        m.clearDrawingAttributes(h)
    } else {
        m.clearCurrentAttributes(h)

        defaults.bitmapIDs, defaults.colors, defaults.palette = s.bitmapIDs, s.colors, s.palette
        defaults.pick, defaults.aperture = s.pick, s.aperture
    }

    if level == resetAttrs {
        defaults.field = s.field
        defaults.defaultView, defaults.saved = s.defaultView, s.saved
        defaults.controls, defaults.boundary = s.controls, s.boundary
        defaults.segments = s.segments
        defaults.segments.open, defaults.segments.tag = nil, untagged
    } else {
        for _, segment := range s.segments.picture {
            m.forgetSegment(segment)
        }

        delete(m.values, pair{h, psAttrMode})
    }

    *s = *defaults
}

// clearCurrentAttributes resets primitive attributes while preserving the
// attribute mode, color table, logical fonts and clip region.
func (p *Presentation) clearCurrentAttributes(h int) {
    delete(p.positions, h)
    delete(p.inks, h)

    for key := psPatternY; key < psColorFormat; key++ {
        if key != psAttrMode {
            delete(p.values, pair{h, key})
        }
    }
}

// clearDrawingAttributes releases per-PS drawing values without disturbing
// window words, the associated device or the selected bitmap.
func (p *Presentation) clearDrawingAttributes(h int) {
    p.clearCurrentAttributes(h)
    delete(p.values, pair{h, psColorFormat})
    delete(p.values, pair{h, psClipRegion})

    for key := range p.fonts {
        if key[0] == h {
            delete(p.fonts, key)
        }
    }
}

// saveGraphics pushes a bounded snapshot and returns its one-based depth.
func (p *Presentation) saveGraphics(h int) int {
    s := p.space(h)

    if len(s.saved) >= 64 {
        return 0
    }

    state := p.captureGraphics(h, s)
    s.saved = append(s.saved, state)

    return len(s.saved)
}

// captureGraphics copies mutable drawing attributes without adding a
// guest-visible GpiSavePS level during a WinBeginPaint callback.
func (p *Presentation) captureGraphics(h int, s *graphicsSpace) savedSpace {
    state := savedSpace{
        drawingState: s.drawingState,
        position:     p.positions[h],
        values:       make(map[int]int),
        fonts:        make(map[int]pmfont.Face),
    }
    state.ink, state.hasInk = p.inks[h]
    state.bitmapIDs = maps.Clone(s.bitmapIDs)
    state.colors.entries = slices.Clone(s.colors.entries)

    for key := psPatternY; key <= psClipRegion; key++ {
        if value, ok := p.values[pair{h, key}]; ok && key != psAttrMode {
            state.values[key] = value
        }
    }

    for key, font := range p.fonts {
        if key[0] == h {
            state.fonts[key[1]] = font
        }
    }

    return state
}

// restoreGraphics restores a positive depth or negative relative depth and
// removes that snapshot and all newer ones. An invalid ID leaves the PS intact.
func (p *Presentation) restoreGraphics(h, id int) int {
    s := p.space(h)

    if id < 0 {
        id += len(s.saved) + 1
    }

    if id < 1 || id > len(s.saved) {
        return 0
    }

    p.discardSpaceClips(h, s, id)

    state := s.saved[id - 1]
    s.saved = slices.Delete(s.saved, id - 1, len(s.saved))

    p.applyGraphics(h, s, state)

    return pmTrue
}

// applyGraphics restores the captured GPI state of the supplied PS.
// Window presentation parameters are inherited independently of its fonts.
func (p *Presentation) applyGraphics(h int, s *graphicsSpace, state savedSpace) {
    s.drawingState = state.drawingState

    p.clearDrawingAttributes(h)

    p.positions[h] = state.position

    if state.hasInk {
        p.inks[h] = state.ink
    }

    for key, value := range state.values {
        p.values[pair{h, key}] = value
    }

    for id, font := range state.fonts {
        p.fonts[pair{h, id}] = font
    }
}

// maxPresentationSpaces bounds retained transforms and attribute stacks.
// The flags below are the GpiCreatePS options carried into the new space.
const (
    maxPresentationSpaces = 2048
    spaceOptions          = 0x7000 // Retained space type and association bits.
    microSpace            = 0x1000 // GPIT_MICRO, no retained segment functions.
    associateDevice       = 0x4000 // GPIA_ASSOC
    eraseControl          = 1      // DCTL_ERASE, clear the device before retained replay.
    firstDrawControl      = eraseControl
    displayControl        = 2 // DCTL_DISPLAY.
    boundaryControl       = 3 // DCTL_BOUNDARY.
    dynamicControl        = 4 // DCTL_DYNAMIC, retained dynamic segments.
    lastDrawControl       = 5 // DCTL_CORRELATE.
    drawControlOff        = 0 // DCTL_OFF.
    drawControlOn         = 1 // DCTL_ON.
)

// gpiCreatePS allocates a private presentation space and applies its initial size and
// options.
func (m *Machine) gpiCreatePS(p params) int {
    if len(m.spaces) >= maxPresentationSpaces {
        return nullHandle
    }

    h := m.next()
    s := defaultSpace(nullHandle, pair{})
    s.options |= p[3] & spaceOptions
    m.spaces[h] = s

    if p[3] & associateDevice != 0 {
        s.device = p[1]
    }

    if m.configureSpace(h, p[2], p[3], true) == pmFalse {
        delete(m.spaces, h)

        return nullHandle
    }

    return h
}

// gpiDestroyPS releases a presentation space, selected regions and drawing attributes.
func (m *Machine) gpiDestroyPS(p params) int {
    if m.cachedSpaces[p[0]].target != nullHandle || m.activePaint(p[0]) != nil {
        return m.pmFailure(pmerrInvHPS)
    }

    s := m.spaces[p[0]]

    if s == nil {
        return pmFalse
    }

    m.discardSpace(p[0])
    m.clearDrawingAttributes(p[0])
    delete(m.values, pair{p[0], psBitmap})
    delete(m.values, pair{p[0], psAttrMode})

    return pmTrue
}

// gpiSetPS reconfigures an existing space and its world coordinates.
func (m *Machine) gpiSetPS(p params) int {
    return m.configureSpace(p[0], p[1], p[2], false)
}

// gpiSavePS saves drawing state on the space's stack.
func (m *Machine) gpiSavePS(p params) int {
    return m.saveGraphics(p[0])
}

// gpiRestorePS restores a saved state by signed stack identifier.
func (m *Machine) gpiRestorePS(p params) int {
    return m.restoreGraphics(p[0], int(int32(p[1])))
}

// gpiQueryDevice returns the associated device context.
func (m *Machine) gpiQueryDevice(p params) int {
    s := m.space(p[0])

    return s.device
}

// gpiAssociate binds a device context and releases the old device's clips.
func (m *Machine) gpiAssociate(p params) int {
    s := m.space(p[0])

    if s.device != p[1] {
        m.discardSpaceClips(p[0], s, noSavedClips)
    }

    s.device = p[1]

    return pmTrue
}

// gpiQueryPS returns the options and optionally writes the logical size.
func (m *Machine) gpiQueryPS(p params) int {
    s := m.space(p[0])

    if p[1] != nullPointer {
        m.words(p[1], s.size[:]...)
    }

    return s.options
}

// gpiSetPageViewport validates and installs a nonempty device viewport.
func (m *Machine) gpiSetPageViewport(p params) int {
    s := m.space(p[0])

    if p[1] == nullPointer {
        return pmFalse
    }

    r := m.gpiRect(p[1])

    if r.Empty() {
        return pmFalse
    }

    s.view = r

    return pmTrue
}

// gpiQueryPageViewport writes the current page viewport.
func (m *Machine) gpiQueryPageViewport(p params) int {
    s := m.space(p[0])

    if p[1] == nullPointer {
        return pmFalse
    }

    m.putGPIRect(p[1], s.view)

    return pmTrue
}

// gpiSetPickAperturePosition changes the pick aperture center.
func (m *Machine) gpiSetPickAperturePosition(p params) int {
    s := m.space(p[0])

    if p[1] == nullPointer {
        return pmFalse
    }

    s.pick = m.gpiPoint(p[1])

    return pmTrue
}

// gpiQueryPickAperturePosition writes the current pick aperture center.
func (m *Machine) gpiQueryPickAperturePosition(p params) int {
    s := m.space(p[0])

    if p[1] == nullPointer {
        return pmFalse
    }

    m.words(p[1], s.pick[:]...)

    return pmTrue
}

// gpiQueryPickApertureSize writes the requested aperture or derives its default size
// from the device transform.
func (m *Machine) gpiQueryPickApertureSize(p params) int {
    s := m.space(p[0])

    if p[1] == nullPointer {
        return pmFalse
    }

    value := s.pickSize()

    m.words(p[1], value[:]...)

    return pmTrue
}

// pickSize returns the current aperture in page units for queries and picking.
func (s *graphicsSpace) pickSize() pair {
    const charHeight = 11 // CAPS_CHAR_HEIGHT in pixels.

    value := s.aperture

    if value == (pair{}) {
        height := float64(deviceCaps[charHeight])
        view := s.deviceTransform()
        value = pair{int(math.Round(height / view.xx)), int(math.Round(height / view.yy))}
    }

    return value
}

// gpiSetPickApertureSize sets an explicit positive size or restores the default
// aperture.
func (m *Machine) gpiSetPickApertureSize(p params) int {
    s := m.space(p[0])

    const (
        defaultSize  = 0 // Restore device-dependent picking.
        explicitSize = 2 // Read a SIZEL from guest memory.
    )

    if p[1] == defaultSize {
        s.aperture = pair{}

        return pmTrue
    }

    if p[1] != explicitSize || p[2] == nullPointer {
        return pmFalse
    }

    size := m.gpiPoint(p[2])

    if size[0] <= 0 || size[1] <= 0 {
        return pmFalse
    }

    s.aperture = size

    return pmTrue
}

// gpiQueryDrawControl returns the selected drawing control or the GPI error sentinel.
func (m *Machine) gpiQueryDrawControl(p params) int {
    s := m.space(p[0])

    if p[1] < firstDrawControl || p[1] >= len(s.controls) {
        return gpiAltError
    }

    return s.controls[p[1]]
}

// gpiSetDrawControl enables or disables a supported drawing control.
func (m *Machine) gpiSetDrawControl(p params) int {
    s := m.space(p[0])

    if p[1] < firstDrawControl ||
        p[1] >= len(s.controls) ||
        p[2] < drawControlOff ||
        p[2] > drawControlOn {
        return pmFalse
    }

    //micro presentation spaces ignore both retained segment controls
    if s.options & microSpace != 0 && (p[1] == eraseControl || p[1] == dynamicControl) {
        return pmTrue
    }

    s.controls[p[1]] = p[2]

    return pmTrue
}

// gpiResetBoundaryData clears the accumulated drawing bounds of a live PS.
// An invalid handle returns FALSE with PMERR_INV_HPS.
func (m *Machine) gpiResetBoundaryData(p params) int {
    s := m.checkedSpace(p[0])

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    s.boundary = image.Rectangle{}

    return pmTrue
}

// gpiQueryBoundaryData writes the accumulated bounds with inclusive maxima.
// A bad HPS, output-only metafile or unwritable RECTL leaves both intact.
func (m *Machine) gpiQueryBoundaryData(p params) int {
    s := m.checkedSpace(p[0])

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if m.devices[s.device] == metafileNoQuery {
        return m.pmFailure(pmerrInvDCType)
    }

    if !m.guestBuffer(p[1], rectBytes, writeAccess) {
        return m.pmFailure(pmerrParameterRange)
    }

    r := s.boundary
    r.Max = r.Max.Sub(image.Pt(1, 1))

    m.putGPIRect(p[1], r)

    return pmTrue
}

// outputPoint collects inclusive model bounds before applying the viewport.
// DCTL_DISPLAY can suppress output while boundary accumulation remains enabled.
func (p *Presentation) outputPoint(h int, point pair) (pair, bool) {
    s := p.spaces[h]

    if s == nil {
        return point, true
    }

    model, valid := s.model.apply(point)

    if !valid {
        return pair{}, false
    }

    if s.controls[boundaryControl] != drawControlOff {
        s.boundary = s.boundary.Union(image.Rect(model[0], model[1], model[0] + 1, model[1] + 1))
    }

    if s.controls[displayControl] == drawControlOff {
        return pair{}, false
    }

    return s.worldToDevice().apply(point)
}
