package pm

import (
    "image"
    "testing"
)

// TestFrameActionBar checks a menu assembled after frame creation. Its
// provisional origin must no longer clip the client after WM_UPDATEFRAME.
func TestFrameActionBar(t *testing.T) {
    const (
        createStd    = "PMWIN.908" // WinCreateStdWindow.
        sendMsg      = "PMWIN.920" // WinSendMsg.
        controls     = rasterPage
        records      = controls + dwordBytes
        count        = 2 // FID_MENU followed by FID_CLIENT.
        rect         = records + count * swpBytes
        width        = 277 // Odd logical extents force a real resize after attachment.
        height       = 213
        popupID      = 0x514 // Independent guest menu sharing the same parent.
        visibleParts = 1     // A full-width popup cuts a single strip off the bottom.
    )

    m := newAPIMachine(t)

    m.words(controls, fcfDlgBorder | fcfTitleBar)

    frame := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, controls,
        systemClassPrefix | wcMLE, nullPointer, wsClipSiblings)
    client := m.clientHWND
    menuHeight := systemValue(svCyMenu)
    bar := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible | msActionBar,
        0, 0, width, menuHeight, frame, hwndTop, fidMenu,
    })
    flags := m.windowClipFlags(client)

    if parts, ok := m.windowMask(client, hwndTop, flags); !ok || parts == nil {
        t.Fatal("the provisional menu did not cover part of the client")
    }

    if callOrdinal(t, m, sendMsg, frame, updateFrame, fcfMenu, unusedParam) != pmTrue {
        t.Fatal("WC_FRAME ignored WM_UPDATEFRAME")
    }

    if parts, ok := m.windowMask(client, hwndTop, flags); !ok || parts != nil {
        t.Fatal("the provisional menu still clips the first paint", parts)
    }

    m.resize(width, height)

    top := height + systemValue(svCyBorder)
    expected := image.Rect(0, top, width, top + menuHeight)

    if m.windowRect(bar) != expected || !m.windowShown(bar) ||
        m.visibleExtent(bar) != image.Rect(0, 0, width, menuHeight) {
        t.Fatal("the menu was outside the frame or inside the client", m.windowRect(bar))
    }

    if callOrdinal(t, m, sendMsg, frame, queryFrameCtlCount) != count ||
        callOrdinal(t, m, sendMsg, frame, formatFrame, records, rect) != count {
        t.Fatal("the action bar and client did not both receive SWPs")
    }

    if callOrdinal(t, m, sendMsg, frame, formatFrame, nullPointer, rect) != unhandledMessage ||
        callOrdinal(t, m, sendMsg, frame, formatFrame, records, rasterPage + page) != unhandledMessage {
        t.Fatal("the frame accepted an invalid SWP or RECTL destination")
    }

    first := swpRequest(m.read(records, swpBytes))
    last := swpRequest(m.read(records + swpBytes, swpBytes))

    if first[0] != bar || first[3] != top || first[4] != width || first[5] != menuHeight ||
        last[0] != client || last[4] != width || last[5] != height || m.gpiRect(rect) != m.clientRect(client) {
        t.Fatal("unexpected frame control order or bounds", first, last, m.gpiRect(rect))
    }

    popup := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible,
        0, 0, width, menuHeight, frame, hwndTop, popupID,
    })

    callOrdinal(t, m, sendMsg, frame, updateFrame, fcfMenu, unusedParam)

    parts, ok := m.windowMask(client, hwndTop, flags)

    if !ok || m.origins[popup] != (pair{}) || len(parts) != visibleParts || parts[0] != image.Rect(0, menuHeight, width, height) {
        t.Fatal("ordinary WC_MENU siblings lost their original position or clip", parts)
    }
}

// TestFrameActionBarOverride gives FID_CLIENT the first opportunity to handle
// the two layout messages. Either nonzero reply must stop default processing.
func TestFrameActionBarOverride(t *testing.T) {
    const (
        observer    = 0 // Only guest callback.
        records     = rasterPage
        rect        = records + 2 * swpBytes // Space for the action bar and client.
        sentinel    = 0x2eed91             // Detect a second write by the default formatter.
        customCount = 1                    // The synthetic client requests only one SWP.
    )

    m := newCallbackMachine(t, nil)
    frame, client := m.frameHWND, m.clientHWND
    m.children[pair{frame, fidClient}] = client
    m.parents[client] = frame
    bar := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible | msActionBar,
        0, 0, defaultClientWidth, systemValue(svCyMenu), frame, hwndTop, fidMenu,
    })
    observe := func(m *Machine, p params) int {
        switch p[1] {
            case updateFrame:
                return pmTrue

            case formatFrame:
                m.words(p[2], sentinel)

                return customCount
        }

        return unhandledMessage
    }
    m.imports = []boundImport{{flatExport: &flatExport{name: "FrameLayout", call: observe}}}
    m.procs[client] = trapAddress(observer)

    if m.send(frame, updateFrame, fcfMenu, unusedParam) != pmTrue ||
        m.origins[bar] != (pair{}) || m.pendingLayout {
        t.Fatal("client handling WM_UPDATEFRAME did not prevent default layout")
    }

    if m.send(frame, formatFrame, records, rect) != customCount || m.word(records) != sentinel {
        t.Fatal("client handling WM_FORMATFRAME lost its custom SWP")
    }
}

// TestFrameActionBarChild checks a menu added to a live embedded frame.
// It must consume only that frame's trim and leave the outer menu untouched.
func TestFrameActionBarChild(t *testing.T) {
    const (
        flags  = rasterPage
        out    = flags + dwordBytes
        id     = 0x325 // Application-assigned child frame ID.
        width  = 237   // Embedded outer dimensions in logical PM pels.
        height = 153
    )

    m := newAPIMachine(t)
    m.sizes[m.clientHWND] = pair{width, height}
    menu := m.menuHWND

    m.words(flags, fcfBorder | fcfTitleBar)

    frame := m.winCreateStdWindow(params{
        m.clientHWND, wsVisible, flags, systemClassPrefix | wcMLE,
        nullPointer, wsClipSiblings, nullHandle, id, out,
    })
    client := m.word(out)
    bar := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible | msActionBar,
        0, 0, width, systemValue(svCyMenu), frame, hwndTop, fidMenu,
    })

    if m.send(frame, updateFrame, fcfMenu, unusedParam) != pmTrue {
        t.Fatal("embedded WC_FRAME ignored the action bar")
    }

    edge := systemValue(svCyBorder)
    top := height - edge - systemValue(svCyTitleBar)
    expected := image.Rect(edge, top - systemValue(svCyMenu), width - edge, top)
    area := m.windowRect(client)

    if m.menuHWND != menu || m.frameFlags & fcfMenu != 0 || m.windowRect(bar) != expected ||
        area.Max.Y + edge != expected.Min.Y || area.Min.X != expected.Min.X || area.Max.X != expected.Max.X {
        t.Fatal("the embedded menu displaced the outer frame or its own client", m.windowRect(bar), area)
    }
}

// TestFrameActionBarScrollbars covers a subclass retaining the standard frame
// formatter. Its menu and two frame scrollbars must not overlap the client.
func TestFrameActionBarScrollbars(t *testing.T) {
    const (
        procedure = 0 // The subclass delegates directly to the PM class procedure.
        flags     = fcfMenu | fcfVertScroll | fcfHorzScroll
        width     = 317 // Frame interior in logical pels.
        height    = 259
    )

    m := newCallbackMachine(t, nil)
    frame, client := m.frameHWND, m.clientHWND
    m.children[pair{frame, fidClient}] = client
    m.parents[client] = frame
    m.systemClasses[frame] = wcFrame
    m.frameFlags = flags
    m.imports = []boundImport{{flatExport: frameWindowProc}}
    m.procs[frame] = trapAddress(procedure)

    m.createFrameControls(frame, flags)

    bar := m.winCreateWindow(params{
        frame, systemClassPrefix | wcMenu, nullPointer, wsVisible | msActionBar,
        0, 0, width, systemValue(svCyMenu), frame, hwndTop, fidMenu,
    })
    side := systemValue(svCxVScroll)
    bottom := systemValue(svCyHScroll)

    for _, size := range []pair{{width, height}, {height, width}} {
        m.resize(size[0], size[1])
        m.formatControls()

        area := m.windowRect(client)
        vertical, horizontal := m.windowRect(m.verticalControl()), m.windowRect(m.horizontalControl())

        if area.Max.X != size[0] - side || area.Max.Y != size[1] || area.Min.Y != bottom ||
            vertical.Min.X != area.Max.X || vertical.Max.Y != area.Max.Y ||
            horizontal.Max.Y != area.Min.Y || horizontal.Max.X != area.Max.X ||
            m.origins[bar][1] != size[1] + systemValue(svCyBorder) {
            t.Fatal("overlapping frame controls", size, area, vertical, horizontal, m.windowRect(bar))
        }
    }
}
