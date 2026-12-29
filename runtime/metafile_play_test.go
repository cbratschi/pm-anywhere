package pm

import (
    "bytes"
    "encoding/binary"
    "image"
    "strings"
    "testing"

    "pmanywhere/internal/pmfont"
)

// checkGPIError checks the guest-visible return value and the thread's PM error.
func checkGPIError(t *testing.T, m *Machine, result, want, code int) {
    t.Helper()

    if got := m.takePMError(false) & wordMask; result != want || got != code {
        t.Fatalf("return %d, PM error %#x, want %d and %#x", result, got, want, code)
    }
}

// TestMetafileTransfer checks the packed ABI, independent edits of shared
// copies, zero-filled growth, exact slices, signed bounds and stale handles.
func TestMetafileTransfer(t *testing.T) {
    const (
        original = "abcdefgh"
        edit     = "XY"
        offset   = 3 // Embedded edit within the first copy.
        gap      = 2 // Unwritten bytes before the appended edit.
        empty    = 0 // A zero-length transfer needs no buffer.
        negative = -1
        missing  = rasterPage + page // First byte beyond the mapped scratch page.
        out      = rasterPage + dwordBytes
    )

    m := newAPIMachine(t)
    h := m.storeMetafile([]byte(original))
    other := callOrdinal(t, m, "PMGPI.365", h)

    m.write(rasterPage, []byte(edit))

    if callOrdinal(t, m, "PMGPI.536", h, offset, len(edit), rasterPage) != pmTrue ||
        callOrdinal(t, m, "PMGPI.466", h) != len(original) ||
        callOrdinal(t, m, "PMGPI.465", h, offset, len(edit), out) != pmTrue ||
        string(m.read(out, len(edit))) != edit || string(m.services.metafiles[h]) != "abcXYfgh" ||
        string(m.services.metafiles[other]) != original {
        t.Fatal("short edit truncated the file or changed its copy")
    }

    want := original + strings.Repeat("\x00", gap) + edit

    if callOrdinal(t, m, "PMGPI.536", other, len(original) + gap, len(edit), rasterPage) != pmTrue ||
        callOrdinal(t, m, "PMGPI.466", other) != len(want) ||
        callOrdinal(t, m, "PMGPI.465", other, 0, len(want), out) != pmTrue ||
        string(m.read(out, len(want))) != want ||
        callOrdinal(t, m, "PMGPI.465", other, len(want), empty, nullPointer) != pmTrue ||
        callOrdinal(t, m, "PMGPI.536", h, maxFile, empty, nullPointer) != pmTrue {
        t.Fatal("sparse append, length or zero-length transfer failed")
    }

    badOffset := params{h, negative, len(edit), rasterPage}
    beyond := params{h, len(original), len(edit), out}
    overflow := params{h, maxFile, len(edit), rasterPage}

    checkGPIError(t, m, m.gpiSetMetaFileBits(badOffset), pmFalse, pmerrInvMetafileOffset)
    checkGPIError(t, m, m.gpiQueryMetaFileBits(params{h, 0, negative, out}), pmFalse, pmerrInvMetafileLength)
    checkGPIError(t, m, m.gpiQueryMetaFileBits(beyond), pmFalse, pmerrInvMetafileLength)
    checkGPIError(t, m, m.gpiSetMetaFileBits(overflow), pmFalse, pmerrInvMetafileLength)
    checkGPIError(t, m, m.gpiSetMetaFileBits(params{h, offset, len(edit), missing}), pmFalse, pmerrParameterRange)
    checkGPIError(t, m, m.gpiQueryMetaFileBits(params{h, offset, len(edit), missing}), pmFalse, pmerrParameterRange)

    if string(m.services.metafiles[h]) != "abcXYfgh" || callOrdinal(t, m, "PMGPI.375", h) != pmTrue {
        t.Fatal("failed writes damaged the original")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.466", h), gpiAltError, pmerrInvHMF)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.465", h, 0, len(edit), out), pmFalse, pmerrInvHMF)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.536", h, 0, len(edit), out), pmFalse, pmerrInvHMF)
}

// TestMetafileQuota verifies that a shared file is charged only once until
// editing a copy would exceed the aggregate allocation limit.
func TestMetafileQuota(t *testing.T) {
    const (
        start  = 0
        change = "new"
    )

    m := newAPIMachine(t)
    h := m.storeMetafile(make([]byte, maxFile))
    copyID := m.gpiCopyMetaFile(params{h})

    m.write(rasterPage, []byte(change))

    if copyID == nullHandle || m.canStoreMetafile(len(change)) {
        t.Fatal("incorrect quota for shared handles")
    }

    edit := params{copyID, start, len(change), rasterPage}

    checkGPIError(t, m, m.gpiSetMetaFileBits(edit), pmFalse, pmerrHeapExhausted)
    m.gpiDeleteMetaFile(params{h})

    if m.gpiSetMetaFileBits(edit) != pmTrue || string(m.services.metafiles[copyID][:len(change)]) != change {
        t.Fatal("deleting the other handle did not release the shared allocation")
    }
}

// TestMetafileRoundTrip exercises the recorder's Intel32 encoding through
// the virtual drive, including low direct RGB, CP850 and a continued string.
func TestMetafileRoundTrip(t *testing.T) {
    const (
        filename   = "C:\\SAMPLE.MET"
        dest       = rasterPage + len(filename) + 1
        green      = 0x55aa33
        nearBlack  = 2 // Also CLR_RED when misread as a palette index.
        blue       = 0x0000ff
        oneLabel   = 1
        noOptions  = 0
        capacity   = 1 // Room for only the NUL byte.
        baseline   = 35
        firstX     = 7
        sampleY    = 4
        labelBytes = 2 * byteMask // Multiple PMORD continuation orders.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    label := "Grüezi " + strings.Repeat("a", labelBytes)
    at := pair{13, 11}
    face := pmfont.Default

    var recording metafilePage

    recording.line(pair{firstX, sampleY}, pair{18, sampleY}, nearBlack)
    recording.box(pair{5, 9}, pair{20, 19}, metBoxFill, green)
    recording.box(pair{5, 9}, pair{20, 19}, metBoxBoundary, blue)
    recording.text(TextRun{
        X:        firstX,
        Y:        baseline - face.Metrics().Descent,
        Text:     label,
        Font:     face,
        resolved: nearBlack + 1,
    }, false)

    if _, err := m.Drive.Put(filename, recording.document()); err != nil {
        t.Fatal(err)
    }

    m.write(rasterPage, []byte(filename + "\x00"))
    m.words(dest, wordMask)

    file := callOrdinal(t, m, "PMGPI.401", pmAnchor, rasterPage)
    m.positions[h], m.inks[h] = at, clrRed

    if callOrdinal(t, m, "PMGPI.411", h, file, noOptions, nullPointer, nullPointer, capacity, dest) != pmTrue {
        t.Fatalf("playback failed with %#x", m.takePMError(false))
    }

    surface := m.surface.image

    if surface.RGBAAt(firstX, apiSurfaceExtent - 1 - sampleY) != rasterColor(nearBlack) ||
        surface.RGBAAt(at[0], apiSurfaceExtent - 1 - at[1]) != rasterColor(green) ||
        surface.RGBAAt(5, apiSurfaceExtent - 1 - at[1]) != rasterColor(blue) {
        t.Fatal("recorded line, fill or boundary was misplaced or recolored")
    }

    if len(m.Labels) != oneLabel || m.Labels[0].Text != label || m.Labels[0].RGB() != nearBlack ||
        m.Labels[0].X != firstX || m.Labels[0].Y + face.Metrics().Descent != baseline {
        t.Fatal("lost CP850 text, continuation, ink or baseline")
    }

    if m.positions[h] != at || m.inks[h] != clrRed || m.space(h).colors.format != defaultColorTable ||
        m.word(dest) != wordMask &^ byteMask {
        t.Fatal("playback disturbed caller state or overwrote the description buffer")
    }
}

// TestMetafileOptions checks description truncation, the guide's (0, NULL)
// omission, and original-view playback without replacing the current view.
func TestMetafileOptions(t *testing.T) {
    const (
        count       = pmfLoadType + 1
        out         = rasterPage + count * dwordBytes
        limit       = 4 // Three bytes of description and a NUL terminator.
        sentinel    = 0x53
        description = "Point"
        emptyRecord = 3 // Initial comment triplet including the NUL.
        comment     = 0x65
        red         = 0xff0000
        x           = 5
        y           = 11
        shift       = 27
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    view := affine{xx: 1, yy: 1, dx: shift}
    m.space(h).defaultView = view

    var recording metafilePage

    recording.line(pair{x, y}, pair{x + linePel, y}, red)

    raw := metReader(recording.document())
    begin := raw.field(metBeginDocument)
    name := bytes.Clone(begin[:len(begin) - emptyRecord])
    name = append(name, byte(len(description) + emptyRecord), comment)
    name = append(name, description...)
    name = append(name, stringTerminator)
    file := m.storeMetafile(append(metField(nil, metBeginDocument, name), raw...))

    m.words(rasterPage, metDefault, metOriginalView)
    m.write(out, bytes.Repeat([]byte{sentinel}, limit + 1))

    if m.gpiPlayMetaFile(params{h, file, count, rasterPage, nullPointer, limit, out}) != pmTrue ||
        !bytes.Equal(m.read(out, limit + 1), []byte{'P', 'o', 'i', 0, sentinel}) ||
        m.space(h).defaultView != view ||
        m.surface.image.RGBAAt(x, apiSurfaceExtent - 1 - y) != rasterColor(red) {
        t.Fatal("truncated description or original view was incorrect")
    }

    if m.gpiPlayMetaFile(params{h, file}) != pmTrue ||
        m.surface.image.RGBAAt(x + shift, apiSurfaceExtent - 1 - y) != rasterColor(red) {
        t.Fatal("omitted description or current view was incorrect")
    }

    dc := m.devOpenDC(params{pmAnchor, metafileDevice})
    opts := metOptions{pmfReset: metReset}

    m.gpiAssociate(params{h, dc})
    m.words(rasterPage, opts[:]...)
    checkGPIError(t, m, m.gpiPlayMetaFile(params{h, file, len(opts), rasterPage}), pmFalse, pmerrIncompatibleMet)
}

// TestMetafileRetention imports a picture spanning structured fields. The
// retained orders must survive deleting the HMF, replay and reset cleanly.
func TestMetafileRetention(t *testing.T) {
    const (
        rows       = 3000 // Forces both a split order and a 32-bit segment length.
        ink        = 0x264870
        id         = 1 // Segment in the generated PM document.
        older      = 7 // Already retained before playing the picture.
        immediate  = 5 // Must not appear in GpiQuerySegmentNames.
        capacity   = 2
        single     = 1 // An inverted range probes only the first identifier.
        guard      = 0x34567
        noOptions  = 0
        descriptor = rasterPage + (capacity + 1) * dwordBytes
        start      = 4
        sample     = 17
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    var recording metafilePage

    for y := range rows {
        recording.line(pair{start, y}, pair{20, y}, ink)
    }

    file := m.storeMetafile(recording.document())
    play := params{h, file, noOptions, nullPointer, nullPointer, dwordBytes, descriptor}
    before := bytes.Clone(m.surface.image.Pix)

    m.gpiOpenSegment(params{h, immediate})
    m.gpiCloseSegment(params{h})
    m.gpiSetDrawingMode(params{h, retainOnly})
    m.gpiOpenSegment(params{h, older})
    checkGPIError(t, m, m.gpiPlayMetaFile(play), pmFalse, pmerrInSegment)
    m.gpiCloseSegment(params{h})

    if m.gpiPlayMetaFile(play) != pmTrue || !bytes.Equal(before, m.surface.image.Pix) ||
        len(m.space(h).segments.picture) != capacity || m.space(h).segments.picture[0].id != older {
        t.Fatal("DM_RETAIN failed or changed drawing priority")
    }

    budget := m.pictureBudget

    checkGPIError(t, m, m.gpiPlayMetaFile(play), pmFalse, pmerrDuplicateSegment)
    m.gpiDeleteMetaFile(params{file})
    m.words(rasterPage, guard, guard, guard)

    if m.pictureBudget != budget ||
        callOrdinal(t, m, "PMGPI.483", h, id, older, capacity, rasterPage) != capacity ||
        m.gpiPoint(rasterPage) != (pair{id, older}) || m.word(rasterPage + pointBytes) != guard ||
        m.gpiQuerySegmentNames(params{h, older, id, capacity, rasterPage}) != single || m.word(rasterPage) != older {
        t.Fatal("duplicate, names, bounds or inverted identifier range failed")
    }

    if m.gpiDrawChain(params{h}) != pmTrue ||
        m.surface.image.RGBAAt(start, apiSurfaceExtent - 1 - sample) != rasterColor(ink) {
        t.Fatal("retained picture was lost with its HMF")
    }

    if callOrdinal(t, m, "PMGPI.498", h, resetSegments) != pmTrue || m.pictureBudget != (pictureBudget{}) ||
        m.gpiQuerySegmentNames(params{h, id, older, capacity, rasterPage}) != 0 {
        t.Fatal("GpiResetPS did not release the picture")
    }
}

// TestMetafileInvalid covers truncated fields, a valid order followed by a
// malformed one, oversized lengths and unmapped option and output buffers.
func TestMetafileInvalid(t *testing.T) {
    const (
        count   = pmfDefaults + 1
        out     = rasterPage + count * dwordBytes
        bad     = rasterPage + page
        marker  = 0x7654321
        unknown = 0xff // GESD is not valid within a graphics segment.
        black   = 0x000000
        prefix  = 0 // First byte in the structured field.
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    var recording metafilePage

    recording.line(pair{5, 8}, pair{12, 8}, black)

    data := recording.document()

    for i := range len(data) {
        if _, ok := readMetPicture(data[:i]); ok {
            t.Fatalf("accepted a truncated document of %d bytes", i)
        }
    }

    file := m.storeMetafile(data)
    before := bytes.Clone(m.surface.image.Pix)
    args := params{h, file, count, rasterPage, nullPointer, dwordBytes, out}

    m.words(out, marker)
    m.words(rasterPage, marker)
    checkGPIError(t, m, m.gpiPlayMetaFile(args), pmFalse, pmerrInvPlayOption)
    m.words(rasterPage, metDefault)

    invalid := args
    invalid[3] = bad

    checkGPIError(t, m, m.gpiPlayMetaFile(invalid), pmFalse, pmerrParameterRange)

    invalid = args
    invalid[6] = bad

    checkGPIError(t, m, m.gpiPlayMetaFile(invalid), pmFalse, pmerrParameterRange)

    invalid = args
    invalid[5] = 0

    checkGPIError(t, m, m.gpiPlayMetaFile(invalid), pmFalse, pmerrInvLengthOrCount)

    invalid = args
    invalid[0] = nullHandle

    checkGPIError(t, m, m.gpiPlayMetaFile(invalid), pmFalse, pmerrInvHPS)

    invalid = args
    invalid[1] = nullHandle

    checkGPIError(t, m, m.gpiPlayMetaFile(invalid), pmFalse, pmerrInvHMF)

    start := bytes.Index(data, recording.orders) - metSegmentHeader

    if start <= prefix {
        t.Fatal("generated segment not found")
    }

    binary.BigEndian.PutUint16(data[start + metSegmentHigh:], wordMask)
    checkGPIError(t, m, m.gpiPlayMetaFile(args), pmFalse, pmerrInvMetafile)
    recording.add(unknown, nil)

    m.services.metafiles[file] = recording.document()

    checkGPIError(t, m, m.gpiPlayMetaFile(args), pmFalse, pmerrInvMetafile)

    var oversized metafilePage

    oversized.box(pair{}, pair{maxSurfaceAxis - 1, maxSurfaceAxis - 1}, metBoxFill, black)

    m.services.metafiles[file] = oversized.document()

    checkGPIError(t, m, m.gpiPlayMetaFile(args), pmFalse, pmerrInvMetafile)

    if !bytes.Equal(before, m.surface.image.Pix) || m.word(out) != marker {
        t.Fatal("invalid input drew part of the picture or changed output")
    }
}

// TestMetafileResetLevels distinguishes the resources released at each
// reset level and verifies that no reset erases the viewport or the device.
func TestMetafileResetLevels(t *testing.T) {
    const (
        id       = 31 // Retained segment and upper bound of the identifier query.
        first    = 1
        invalid  = -1
        clip     = 91 // Private clip region tied to this PS.
        bitmap   = 92 // Selected bitmap survives all three levels.
        font     = 17
        pattern  = 18
        capacity = 1
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    s := m.space(h)
    view := image.Rect(2, 7, 57, 59)
    fontKey := pair{h, font}
    original := bytes.Clone(m.surface.image.Pix)
    s.view = view
    s.bitmapIDs = map[int]int{pattern: bitmap}
    s.colors = logicalColors{format: directRGB}
    s.defaultView = affine{xx: 1, yy: 1, dx: 4}
    m.regions[clip] = view
    m.fonts[fontKey] = pmfont.Default
    m.values[pair{h, psBitmap}] = bitmap
    m.positions[h] = pair{7, 9}

    m.gpiSetClipRegion(params{h, clip})
    m.gpiSetDrawingMode(params{h, retainOnly})
    m.gpiOpenSegment(params{h, id})
    m.gpiSetColor(params{h, clrBlue})

    badName := params{h, invalid, id, capacity, rasterPage}
    badCount := params{h, first, id, invalid, rasterPage}
    names := params{h, first, id, capacity, rasterPage}

    checkGPIError(t, m, m.gpiResetPS(params{h, resetAttrs | resetAll}), pmFalse, pmerrInvResetOptions)
    checkGPIError(t, m, m.gpiResetPS(params{nullHandle, resetAll}), pmFalse, pmerrInvHPS)
    checkGPIError(t, m, m.gpiQuerySegmentNames(badName), gpiAltError, pmerrInvSegmentName)
    checkGPIError(t, m, m.gpiQuerySegmentNames(badCount), gpiAltError, pmerrInvLengthOrCount)

    if m.gpiResetPS(params{h, resetAttrs}) != pmTrue || m.positions[h] != (pair{}) ||
        s.segments.open != nil || s.segments.find(id) == nil || s.segments.mode != retainOnly ||
        s.defaultView == identityTransform || m.gpiQueryClipRegion(params{h}) != clip {
        t.Fatal("GRES_ATTRS lost the retained state or left an open segment")
    }

    if m.gpiResetPS(params{h, resetSegments}) != pmTrue || s.segments.mode != drawImmediate ||
        s.defaultView != identityTransform || m.regionType(clip) != regionError ||
        s.bitmapIDs[pattern] != bitmap || m.fonts[fontKey] != pmfont.Default ||
        s.colors.format != directRGB || m.pictureBudget != (pictureBudget{}) {
        t.Fatal("GRES_SEGMENTS released the wrong resources")
    }

    m.regions[clip] = view

    m.gpiSetClipRegion(params{h, clip})

    if m.gpiResetPS(params{h, resetAll}) != pmTrue || len(s.bitmapIDs) != 0 ||
        len(m.fonts) != 0 || s.colors.format != defaultColorTable || m.regionType(clip) != regionError ||
        s.view != view || m.values[pair{h, psBitmap}] != bitmap || !bytes.Equal(original, m.surface.image.Pix) {
        t.Fatal("GRES_ALL leaked resources or changed device output")
    }

    s.options |= microSpace

    checkGPIError(t, m, m.gpiQuerySegmentNames(names), gpiAltError, pmerrInvMicroPS)
}

// TestMetafileIBM loads the unmodified OS/2 Toolkit Retained Graphics sample
// when available. Exercise IBM's two-call reset and playback sequence.
func TestMetafileIBM(t *testing.T) {
    const (
        variable    = "PMANYWHERE_TEST_MET"
        count       = pmfDefaults + 1
        description = rasterPage + count * dwordBytes
        first       = 1
        last        = 6
        text        = "Retained Graphics Sample"
        face        = "Tms Rmn"
        oneLabel    = 1
        fontID      = 3
        width       = 984 // Frame size in 0.01 inches from the IBM GDD.
        height      = 736
    )

    data := fixtureFile(t, variable, "")
    m := newRasterMachine(t, width, height)
    h := m.clientHWND
    file := m.storeMetafile(data)
    args := params{h, file, count, rasterPage, nullPointer, dwordBytes, description}
    opts := metOptions{
        pmfReset:       metReset,
        pmfSuppress:    metSuppress,
        pmfLoadType:    metOriginalView,
        pmfLCIDs:       metLoadObjects,
        pmfColorTables: metReplaceColors,
        pmfDefaults:    metLoadDefaults,
    }

    m.words(rasterPage, opts[:count]...)

    if m.gpiPlayMetaFile(args) != pmTrue || m.space(h).size != (pair{width, height}) ||
        m.space(h).options & pageUnitMask != pageLowEnglish || len(m.Labels) != 0 ||
        len(m.fonts) != 0 || m.space(h).colors.format != defaultColorTable {
        t.Fatalf("IBM reset/suppress failed: %#x", m.takePMError(false))
    }

    opts[pmfReset], opts[pmfSuppress] = metDefault, metDefault

    m.words(rasterPage, opts[:count]...)
    m.gpiSetDrawingMode(params{h, drawAndRetain})

    if m.gpiPlayMetaFile(args) != pmTrue {
        t.Fatalf("IBM graphics playback failed: %#x", m.takePMError(false))
    }

    if len(m.Labels) != oneLabel || m.Labels[0].Text != text || m.Labels[0].Font.Name != face ||
        m.fonts[pair{h, fontID}].Name != face || m.space(h).colors.format != indexedRGB ||
        m.gpiQuerySegmentNames(params{h, first, last, last, rasterPage}) != last {
        t.Fatalf("missing IBM labels, fonts, colors or segments: %v", m.Labels)
    }

    for id := first; id <= last; id++ {
        if m.word(rasterPage + (id - first) * dwordBytes) != id {
            t.Fatal("missing retained identifier")
        }
    }
}
