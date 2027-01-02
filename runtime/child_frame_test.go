package pm

import (
    "image"
    "strings"
    "testing"
)

// TestCreateFrameControls covers the PMWIN.906 packed FRAMECDATA offsets,
// per-frame system controls and guest-editable accelerator text.
func TestCreateFrameControls(t *testing.T) {
    const (
        createControls = "PMWIN.906" // WinCreateFrameControls.
        data           = rasterPage
        title          = data + frameDataSize
        name           = "Document"
        flags          = fcfTitleBar | fcfSysMenu | fcfMinMax | fcfSizeBorder
        frameID        = 20 // Arbitrary application-supplied child ID.
    )

    m := newAPIMachine(t)
    handle := m.winCreateWindow(params{
        m.clientHWND, systemClassPrefix | wcFrame, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, m.clientHWND, hwndTop, frameID,
    })
    menu := pair{handle, fidSysMenu}

    m.write(title, []byte(name + "\x00"))
    m.words(data, frameDataSize - 1)

    if callOrdinal(t, m, createControls, handle, data, title) != pmFalse || m.children[menu] != nullHandle {
        t.Fatal("short FRAMECDATA created children")
    }

    m.words(data, frameDataSize)
    m.words(data + wordBytes, flags)

    if callOrdinal(t, m, createControls, m.clientHWND, data, title) != pmFalse ||
        callOrdinal(t, m, createControls, handle, data, title) != pmTrue {
        t.Fatal("WinCreateFrameControls did not validate WC_FRAME")
    }

    system := m.children[menu]
    bar := m.children[pair{handle, fidTitleBar}]
    items := m.loadedMenus[system]
    sub, index := findMenuItem(&items, scRestore, true)

    if index < 0 || !strings.HasSuffix((*sub)[index].Label, "\tAlt+F5") ||
        (*sub)[index].message() != wmSysCommand || m.sizes[system][0] != systemValue(svCxMinMaxButton) {
        t.Fatal("missing accelerator or system button dimensions")
    }

    if m.titles[handle] != name || m.titles[bar] != name || m.parents[system] != handle ||
        m.children[pair{handle, fidMinMax}] == nullHandle {
        t.Fatal("frame controls were attached to the wrong owner")
    }

    if callOrdinal(t, m, createControls, handle, data, nullPointer) != pmTrue || m.children[menu] != system {
        t.Fatal("repeated creation replaced the frame's live system menu")
    }
}

// TestChildFrameClose lets the guest client delay the close of an embedded
// frame until its worker has finished. The frame cannot destroy it earlier.
func TestChildFrameClose(t *testing.T) {
    const (
        createStd   = "PMWIN.908" // WinCreateStdWindow.
        firstImport = 0           // The test installs only the client procedure.
        result      = 0x2345      // Distinguish the client's MRESULT from a default reply.
    )

    m := newCallbackMachine(t, nil)
    frame := callOrdinal(
        t,
        m,
        createStd,
        m.clientHWND,
        wsVisible,
        nullPointer,
        systemClassPrefix | wcMLE,
        nullPointer,
        wsTabStop,
        nullHandle,
        nullHandle,
        rasterPage,
    )
    client := m.word(rasterPage)
    received := false
    observe := func(m *Machine, p params) int {
        if p[0] == client && p[1] == closeMsg {
            received = true

            return result
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "CloseObserver", call: observe}}}
    m.procs[client] = trapAddress(firstImport)

    reply := m.send(frame, closeMsg, unusedParam, unusedParam)

    if reply != result || !received || !m.liveWindow(frame) || !m.liveWindow(client) {
        t.Fatal("child close bypassed the guest client", reply, received)
    }
}

// TestStockFrameClient checks that predefined classes use the same PM
// control registry when they are a desktop frame's entire FID_CLIENT.
func TestStockFrameClient(t *testing.T) {
    const (
        createStd = "PMWIN.908" // WinCreateStdWindow.
        out       = rasterPage
    )

    m := newAPIMachine(t)
    handle := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, nullPointer,
        systemClassPrefix | wcMLE, nullPointer, wsTabStop, nullHandle, nullHandle, out)
    client := m.word(out)

    if handle != m.frameHWND || client != m.clientHWND || m.systemClasses[client] != wcMLE ||
        m.parents[client] != handle || m.children[pair{handle, fidClient}] != client {
        t.Fatal("predefined client was not bound to the desktop frame")
    }

    if view := m.Canvas(); view == nil || len(view.Fields) != 1 || !view.Fields[0].Multiline {
        t.Fatal("desktop client does not expose its stock text editor")
    }
}

// TestEmbeddedFrameGeometry checks client trim and native-size caption
// controls at three densities. A sibling with the same ID must keep its
// own system menu, client, original bounds and accelerator state.
func TestEmbeddedFrameGeometry(t *testing.T) {
    const (
        createStd   = "PMWIN.908" // WinCreateStdWindow.
        flags       = rasterPage
        out         = flags + dwordBytes
        rect        = out + dwordBytes
        swp         = rect + rectBytes
        clientCount = 1   // Default frame layout returns one SWP for FID_CLIENT.
        frameID     = 30  // Deliberately reused by both child windows.
        width       = 400 // The parent has room for both independent window placements.
        height      = 240
        left        = 7 // Odd coordinates exercise fractional device rounding.
        bottom      = 13
        outerWidth  = 214
        outerHeight = 137
        halfAgain   = logicalDPI + logicalDPI / 2 // 150% display scale.
        double      = 2 * logicalDPI
    )

    m := newAPIMachine(t)
    parent, root := m.clientHWND, m.frameHWND
    m.sizes[parent] = pair{width, height}

    m.words(flags, fcfTitleBar | fcfSysMenu | fcfMinMax | fcfSizeBorder)

    createChild := func() int {
        return callOrdinal(t, m, createStd, parent, wsVisible, flags, systemClassPrefix | wcMLE,
            nullPointer, wsTabStop, nullHandle, frameID, out)
    }
    first := createChild()
    firstClient := m.word(out)
    second := createChild()
    client := m.word(out)
    system := m.children[pair{second, fidSysMenu}]

    if m.clientHWND != parent || m.frameHWND != root || m.previous != nil ||
        m.windowID(first) != frameID || m.windowID(second) != frameID ||
        m.parents[client] != second || m.parents[firstClient] != first || client == firstClient ||
        system == nullHandle || system == m.children[pair{first, fidSysMenu}] {
        t.Fatal("nested frames replaced the desktop or shared controls")
    }

    m.setWindowPosition(params{second, hwndTop, left, bottom, outerWidth, outerHeight, swpMove | swpSize})
    m.putGPIRect(rect, image.Rect(0, 0, outerWidth, outerHeight))

    if m.winCalcFrameRect(params{second, rect, pmTrue}) != pmTrue {
        t.Fatal("WinCalcFrameRect rejected an embedded frame")
    }

    bounds := m.gpiRect(rect)
    expected := image.Rect(
        systemValue(svCxSizeBorder),
        systemValue(svCySizeBorder),
        outerWidth - systemValue(svCxSizeBorder),
        outerHeight - systemValue(svCySizeBorder) - systemValue(svCyTitleBar),
    )

    if bounds != expected || m.sizes[client] != (pair{bounds.Dx(), bounds.Dy()}) ||
        m.origins[client] != (pair{bounds.Min.X, bounds.Min.Y}) {
        t.Fatal("client did not follow frame trim", bounds, m.sizes[client], m.origins[client])
    }

    if m.send(second, queryFrameCtlCount, 0, 0) != clientCount ||
        m.send(second, formatFrame, swp, rect) != clientCount || m.gpiRect(rect) != expected {
        t.Fatal("WM_FORMATFRAME disagreed with WinCalcFrameRect")
    }

    position := swpRequest(m.read(swp, swpBytes))

    if position[0] != client || position[2] != expected.Min.X || position[3] != expected.Min.Y ||
        position[4] != expected.Dx() || position[5] != expected.Dy() {
        t.Fatal("invalid client SWP", position)
    }

    view := m.Canvas()

    if len(view.Fields) != 1 || view.Fields[0].Handle != client {
        t.Fatal("occluded editor was exposed above the active child")
    }

    for _, dpi := range []int{logicalDPI, halfAgain, double} {
        if layer := view.ControlLayer(dpi); layer == nil || layer.Bounds().Dx() != width * dpi / logicalDPI {
            t.Fatal("missing child frame layer", dpi)
        }
    }

    if m.winGetMaxPosition(params{second, swp}) != pmTrue {
        t.Fatal("WinGetMaxPosition rejected a child frame")
    }

    position = swpRequest(m.read(swp, swpBytes))

    if position[0] != second || position[4] != width || position[5] != height {
        t.Fatal("maximization was not bounded by the parent", position)
    }

    m.send(second, wmSysCommand, scMaximize, cmdSrcMenu)

    if m.sizes[second] != m.sizes[parent] || m.origins[second] != (pair{}) {
        t.Fatal("child maximized outside the parent")
    }

    if m.winGetMinPosition(params{second, swp}) != pmTrue {
        t.Fatal("WinGetMinPosition rejected a child frame")
    }

    position = swpRequest(m.read(swp, swpBytes))

    m.send(second, wmSysCommand, scMinimize, cmdSrcMenu)

    if m.visibleClientChild(client) || m.origins[second] != (pair{position[2], position[3]}) ||
        m.sizes[second] != (pair{position[4], position[5]}) {
        t.Fatal("minimized frame or input disagreed with WinGetMinPosition")
    }

    m.send(second, wmSysCommand, scRestore, cmdSrcMenu)

    if m.sizes[second] != (pair{outerWidth, outerHeight}) || m.origins[second] != (pair{left, bottom}) {
        t.Fatal("minimize and maximize lost the original placement")
    }

    point := image.Pt(left + outerWidth / 2, bottom + outerHeight / 2)

    if m.relativeWindow(parent, qwTop) != second || m.relativeWindow(parent, qwBottom) != first ||
        m.windowAt(parent, point, true) != client {
        t.Fatal("initial child Z order did not match hit testing")
    }

    m.setWindowPosition(params{first, hwndTop, 0, 0, 0, 0, swpZOrder})

    if m.relativeWindow(first, qwNext) != second || m.relativeWindow(second, qwPrev) != first ||
        m.windowAt(parent, point, true) != firstClient || m.windowShown(second) {
        t.Fatal("raising a child did not update input and enumeration")
    }

    newest := createChild()

    m.destroyWindow(newest)

    if m.winWindowFromID(params{parent, frameID}) != first {
        t.Fatal("destroying the last same-ID frame hid its remaining siblings")
    }

    m.setWindowPosition(params{second, hwndTop, 0, 0, 0, 0, swpZOrder})
    m.destroyWindow(first)

    if m.liveWindow(firstClient) || m.controls[firstClient] != nil ||
        m.children[pair{parent, frameID}] != second || !m.liveWindow(system) {
        t.Fatal("destroying one sibling damaged the other")
    }

    m.destroyWindow(second)

    if m.liveWindow(client) || m.liveWindow(system) || m.loadedMenus[system] != nil || m.focus == client {
        t.Fatal("frame children survived their parent")
    }
}
