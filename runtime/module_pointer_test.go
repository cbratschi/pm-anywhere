package pm

import (
    "bytes"
    "image"
    "testing"
)

// The synthetic CI entries have distinct palettes, depths and hotspots.
// Module identity must survive both a guest HPOINTER and a host redraw.
const (
    moduleEXEDepth   = 4
    moduleDLLDepth   = 8
    moduleHotX       = 9
    moduleHotY       = 11
    moduleFrameFlags = fcfMenu | fcfAccelTable | fcfIcon
)

// moduleIconArray creates one BITMAPARRAYFILEHEADER containing a flat
// opaque CI icon with a normal-size mask followed by the color plane.
func moduleIconArray(rgb, depth, x, y int) []byte {
    const (
        directory = 14 // Size before the first BITMAPFILEHEADER.
        xOffset   = 6  // xHotspot in the mask header.
        yOffset   = 8  // yHotspot in the mask header.
        coreSize  = 14 // Start of BITMAPINFOHEADER in the mask header.
        planes    = 22 // BITMAPINFOHEADER.cPlanes
        bits      = 24 // BITMAPINFOHEADER.cBitCount
        onePlane  = 1
        palette   = directory + 58 // After both headers and the monochrome palette.
        triple    = 3              // RGB entries in blue, green, red byte order.
        maskBytes = maskHalves * pointerSide * pointerSide / byteBits
    )

    mask := palette + triple * (1 << depth)
    colors := mask + maskBytes
    file := make([]byte, colors + pointerSide * pointerSide * depth / byteBits)

    putIconHeader(file, pointerSide, depth, mask, colors)

    header := file[directory:]

    le.PutUint16(header[xOffset:], uint16(x))
    le.PutUint16(header[yOffset:], uint16(y))
    le.PutUint32(header[coreSize:], coreHeaderBytes)
    le.PutUint16(header[planes:], onePlane)
    le.PutUint16(header[bits:], maskDepth)

    ink := rasterColor(rgb)

    copy(file[palette:], []byte{ink.B, ink.G, ink.R})

    return file
}

// modulePointerMachine extends the conflicting menu and accelerator
// fixtures with two RT_POINTER records sharing their numeric ID.
func modulePointerMachine(t *testing.T) *Machine {
    t.Helper()

    const origin = 0 // The executable's hotspot is at the lower left.

    m := moduleResources(t)
    key := resourceID{rtPointer, moduleResourceID}
    m.Image.resources[key] = moduleIconArray(moduleEXEColor, moduleEXEDepth, origin, origin)
    m.Image.libraries[0].image.resources[key] = moduleIconArray(moduleDLLColor, moduleDLLDepth, moduleHotX, moduleHotY)

    return m
}

// TestModulePointer checks WinLoadPointer through the retained WinDrawPointer
// run, WinQueryPointerInfo, GpiQueryBitmapInfoHeader and a copied cursor.
func TestModulePointer(t *testing.T) {
    const (
        info    = rasterPage
        header  = info + pointerInfoBytes
        depthAt = 3 * dwordBytes // cPlanes and cBitCount in BITMAPINFOHEADER2.
        normal  = 0              // No DP_MINI or DP_INVERT.
        oneRun  = 1
    )

    m := modulePointerMachine(t)
    exe := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, moduleResourceID)
    dll := callOrdinal(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)

    if dll == nullHandle || exe == nullHandle || dll == exe ||
        callOrdinal(t, m, "PMWIN.780", hwndDesktop, moduleUnknown, moduleResourceID) != nullHandle {
        t.Fatal("WinLoadPointer aliased an executable and a guest DLL")
    }

    if callOrdinal(t, m, "PMWIN.732", m.clientHWND, 0, 0, dll, normal) != pmTrue || len(m.icons) != oneRun {
        t.Fatal("WinDrawPointer lost the DLL icon")
    }

    if art := m.Image.PointerIcon(m.icons[0]); art == nil || packedRGB(art.At(0, 0)) != moduleDLLColor {
        t.Fatal("retained pointer resolved to the executable")
    }

    if callOrdinal(t, m, "PMWIN.822", dll, info) != pmTrue ||
        m.word(info + pointerHotX * dwordBytes) != moduleHotX ||
        m.word(info + pointerHotY * dwordBytes) != moduleHotY {
        t.Fatal("WinQueryPointerInfo returned the wrong hotspot")
    }

    plane := m.word(info + pointerColor * dwordBytes)

    m.words(header, extendedHeaderBytes)

    if callOrdinal(t, m, "PMGPI.601", plane, header) != pmTrue ||
        m.word(header + depthAt) >> wordBits != moduleDLLDepth {
        t.Fatal("the GPI color plane lost its module")
    }

    clone := callOrdinal(t, m, "PMWIN.942", hwndDesktop, info)
    hot := image.Pt(moduleHotX, pointerSide - 1 - moduleHotY)

    for _, h := range []int{dll, clone} {
        callOrdinal(t, m, "PMWIN.866", hwndDesktop, h)

        pixels, at := m.PointerImage()

        if pixels == nil || packedRGB(pixels.At(0, 0)) != moduleDLLColor || at != hot {
            t.Fatalf("incorrect pointer image or hotspot for %d", h)
        }
    }

    checkModulePlane(t, m, plane)
}

// checkModulePlane exercises the GpiWCBitBlt memory PS path separately
// from WinDrawPointer. The full destination keeps a retained plane key.
func checkModulePlane(t *testing.T, m *Machine, plane int) {
    t.Helper()

    const (
        points      = rasterPage
        count       = 4               // Two target corners and two source corners.
        paint       = 0xee            // ROP_SRCPAINT
        createEmpty = 0               // No CBM_INIT.
        last        = pointerSide - 1 // Inclusive target, exclusive source.
    )

    h, _ := bitmapTestSpace(t, m, bitmapBGR)

    bitmapTestFormat(m, pointerSide, pointerSide, bitmapBGR)

    target := callOrdinal(t, m, "PMGPI.598", h, bitmapTestInfo, createEmpty)

    callOrdinal(t, m, "PMGPI.506", h, target)
    m.words(points, 0, 0, last, last, 0, 0, pointerSide, pointerSide)
    callOrdinal(t, m, "PMGPI.557", h, plane, count, points, paint)

    if art := m.Image.PointerIcon(m.planes[target]); art == nil || packedRGB(art.At(0, 0)) != moduleDLLColor {
        t.Fatal("GpiWCBitBlt lost the DLL color plane")
    }
}

// TestModuleFrame checks both frame resource paths, successive icon changes
// and ignoring an unused HMODULE when the frame has no resource controls.
func TestModuleFrame(t *testing.T) {
    const (
        oneItem = 1
        noID    = 0xffffffff // Applications use -1 for a frame without resources.
        flags   = rasterPage
    )

    m := modulePointerMachine(t)

    m.words(flags, moduleFrameFlags)

    frame := callOrdinal(
        t,
        m,
        "PMWIN.908",
        hwndDesktop,
        wsVisible,
        flags,
        nullPointer,
        nullPointer,
        unusedParam,
        firstDLLHandle,
        moduleResourceID,
    )
    exe := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, moduleResourceID)
    dll := callOrdinal(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)
    table := m.Image.libraries[0].image.Resource(rtAccelTable, moduleResourceID)

    if frame == nullHandle || len(m.Menu) != oneItem || m.Menu[0].Label != "DLL" ||
        !bytes.Equal(m.tables[m.accels[frame]], table) || !isModuleIcon(t, m, m.winDefWindowProc(params{frame, wmQueryIcon})) {
        t.Fatal("WinCreateStdWindow did not load all three DLL resources")
    }

    icons := []struct{ pointer, color int }{
        {dll, moduleDLLColor},
        {exe, moduleEXEColor},
        {dll, moduleDLLColor},
    }

    for _, item := range icons {
        m.winDefWindowProc(params{frame, wmSetIcon, item.pointer})

        icon := m.Image.Icon(m.FrameIconID())

        if m.IconID() != moduleResourceID || icon == nil || packedRGB(icon.At(0, 0)) != item.color {
            t.Fatal("active frame icon did not follow WM_SETICON")
        }
    }

    m = modulePointerMachine(t)

    m.words(flags, fcfTitleBar)

    frame = callOrdinal(
        t,
        m,
        "PMWIN.908",
        hwndDesktop,
        wsVisible,
        flags,
        nullPointer,
        nullPointer,
        unusedParam,
        moduleUnknown,
        noID,
    )

    if frame == nullHandle || len(m.Menu) != 0 {
        t.Fatal("used resource arguments without a resource control")
    }

    m.putShort(flags, frameDataSize)
    m.words(flags + frameCreateFlags, moduleFrameFlags)
    m.putShort(flags + frameModuleAt, firstDLLHandle)
    m.putShort(flags + frameResourceAt, moduleResourceID)

    if callOrdinal(t, m, "PMWIN.906", frame, flags, nullPointer) != pmTrue ||
        len(m.Menu) != oneItem || m.Menu[0].Label != "DLL" || !bytes.Equal(m.tables[m.accels[frame]], table) {
        t.Fatal("WinCreateFrameControls ignored FRAMECDATA.hmodResources")
    }

    if icon := m.Image.Icon(m.FrameIconID()); icon == nil || packedRGB(icon.At(0, 0)) != moduleDLLColor {
        t.Fatal("frame controls lost the DLL icon after creation")
    }
}

// TestModuleChildFrame checks that an embedded child displays its own
// icon and menu without replacing identically numbered parent resources.
func TestModuleChildFrame(t *testing.T) {
    const (
        flags   = rasterPage
        oneItem = 1
    )

    m := modulePointerMachine(t)
    m.ResourceID = moduleResourceID

    m.words(flags, moduleFrameFlags)

    child := callOrdinal(
        t,
        m,
        "PMWIN.908",
        m.clientHWND,
        wsVisible,
        flags,
        nullPointer,
        nullPointer,
        unusedParam,
        firstDLLHandle,
        moduleResourceID,
    )
    state := m.childFrame(child)
    items := m.loadedMenus[m.children[pair{child, fidMenu}]]
    owner := m.Image.Icon(m.FrameIconID())

    if state == nil || state.icon == nil || packedRGB(state.icon.At(0, 0)) != moduleDLLColor ||
        len(items) != oneItem || items[0].Label != "DLL" ||
        owner == nil || packedRGB(owner.At(0, 0)) != moduleEXEColor || len(m.Menu) != 0 {
        t.Fatal("child and owner frame resources were mixed")
    }
}

// TestModuleDialogIcon checks the fallback icon of a dialog created
// from a DLL template without an explicit WM_SETICON.
func TestModuleDialogIcon(t *testing.T) {
    m := modulePointerMachine(t)
    dll := m.Image.libraries[0].image
    dll.resources[resourceID{rtDialog, moduleResourceID}] = registryDialog(nil, wsVisible)

    dialog := callOrdinal(t, m, "PMWIN.924", hwndDesktop, hwndDesktop, nullPointer, firstDLLHandle, moduleResourceID)
    icon := m.Image.Icon(m.FrameIconID())

    if dialog == nullHandle || !isModuleIcon(t, m, m.winDefDlgProc(params{dialog, wmQueryIcon})) ||
        m.IconID() != moduleResourceID || icon == nil || packedRGB(icon.At(0, 0)) != moduleDLLColor {
        t.Fatal("the dialog template and its default icon came from different images")
    }
}

// isModuleIcon reads the hotspot from the actual HPOINTER. Distinct
// handles can identify independent copies of the same DLL resource.
func isModuleIcon(t *testing.T, m *Machine, handle int) bool {
    t.Helper()

    return callOrdinal(t, m, "PMWIN.822", handle, bitmapTestOut) == pmTrue &&
        m.word(bitmapTestOut + pointerHotX * dwordBytes) == moduleHotX &&
        m.word(bitmapTestOut + pointerHotY * dwordBytes) == moduleHotY
}

// TestModulePointerLifetime checks that destroying one handle cannot
// affect a second copy or pixels retained before the caller released it.
func TestModulePointerLifetime(t *testing.T) {
    const normal = 0 // Unmodified DP_NORMAL drawing.

    m := modulePointerMachine(t)
    first := callOrdinal(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)
    second := callOrdinal(t, m, "PMWIN.780", hwndDesktop, firstDLLHandle, moduleResourceID)

    if first == second || !isModuleIcon(t, m, first) || !isModuleIcon(t, m, second) {
        t.Fatal("WinLoadPointer did not create independent copies")
    }

    plane := m.word(bitmapTestOut + pointerColor * dwordBytes)

    if callOrdinal(t, m, "PMWIN.732", m.clientHWND, 0, 0, second, normal) != pmTrue ||
        callOrdinal(t, m, "PMWIN.727", second) != pmTrue ||
        callOrdinal(t, m, "PMWIN.822", second, bitmapTestOut) != pmFalse || !isModuleIcon(t, m, first) {
        t.Fatal("pointer release affected the wrong copy")
    }

    m.words(bitmapTestInfo, extendedHeaderBytes)

    if callOrdinal(t, m, "PMGPI.601", plane, bitmapTestInfo) == pmTrue {
        t.Fatal("released color plane was still usable")
    }

    exe := callOrdinal(t, m, "PMWIN.780", hwndDesktop, nullHandle, moduleResourceID)
    art := m.Image.PointerIcon(m.icons[0])

    if exe == nullHandle || art == nil || packedRGB(art.At(0, 0)) != moduleDLLColor {
        t.Fatal("a later executable icon changed the retained DLL image")
    }

    m.pushFrame()

    const otherThread = pmThreadID + 1 // First worker after the main PM thread.

    m.workerID = otherThread

    if !isModuleIcon(t, m, first) || callOrdinal(t, m, "PMWIN.727", first) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHPTR {
        t.Fatal("another thread lost read access or destroyed the pointer")
    }

    m.workerID = mainThreadID

    if !isModuleIcon(t, m, first) || callOrdinal(t, m, "PMWIN.727", first) != pmTrue ||
        callOrdinal(t, m, "PMWIN.727", systemPointerBase + sptrArrow) != pmFalse {
        t.Fatal("the new frame could not release a private pointer or released a system shape")
    }
}
