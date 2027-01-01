package pm

import (
    "image"
    "slices"
    "testing"
)

// TestDesktopClient uses an application class with no frame. A polling
// query, pending startup paint, hidden or owned helper and two simultaneous
// main windows must never make PM choose an arbitrary host surface.
func TestDesktopClient(t *testing.T) {
    const (
        idSlot     = 10                      // WinCreateWindow id argument.
        windowSlot = 0                       // Default PM processing for caption and input messages.
        className  = rasterPage + dwordBytes // Follow the inert guest callback.
        width      = 140                     // Window dimensions and offsets in guest pels.
        height     = 26
        left       = 23
        bottom     = 13
        mainID     = 0x3081 // Two ordinary identifiers, neither FID_CLIENT.
        otherID    = 0x3082
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    m.budget = interactiveCallLimit // Forward all window callbacks, including placement and paint.
    m.imports = []boundImport{{flatExport: &flatExport{name: "DesktopWindow", call: (*Machine).winDefWindowProc}}}

    m.write(className, []byte("TestDesktopClass\x00"))
    m.winRegisterClass(params{nullHandle, className, trapAddress(windowSlot)})

    create := params{
        hwndDesktop,
        className,
        className,
        wsVisible,
        left,
        bottom,
        width,
        height,
        hwndDesktop,
        hwndTop,
        mainID,
    }
    main := m.winCreateWindow(create)

    if _, result := m.selectMessage(messageFilter{}, true); result != pmTrue || m.DesktopClient() {
        t.Fatal("projected the window before its initial paint was delivered")
    }

    m.readMessageAt(0, true)
    m.selectMessage(messageFilter{}, false)

    if m.DesktopClient() {
        t.Fatal("a poll selected a top-level window")
    }

    create[idSlot] = otherID
    other := m.winCreateWindow(create)

    m.readMessageAt(0, true)
    m.selectMessage(messageFilter{}, true)

    if m.DesktopClient() {
        t.Fatal("ambiguous desktop roots selected by creation order")
    }

    m.winShowWindow(params{main, pmFalse})
    m.winSetOwner(params{other, main})
    m.selectMessage(messageFilter{}, true)

    if m.DesktopClient() {
        t.Fatal("a hidden main window or owned helper became the host surface")
    }

    m.winShowWindow(params{main, pmTrue})

    for len(m.queue) != 0 {
        m.readMessageAt(0, true)
    }

    m.selectMessage(messageFilter{}, true)

    window, screen, style := m.DesktopBounds()
    want := image.Rect(left, bottom, left + width, bottom + height)

    if main == nullHandle || m.clientHWND != main || m.Title() != "TestDesktopClass" ||
        window != want || screen != m.windowRect(hwndDesktop) || style != wsVisible ||
        m.winQueryActiveWindow(params{}) != main || m.winQueryWindow(params{main, qwParent}) != hwndDesktop ||
        m.winWindowFromID(params{hwndDesktop, mainID}) != main || m.popupWindow() != nullHandle ||
        slices.Contains(m.windowChildren(hwndDesktop), frame) || m.liveWindow(frame) {
        t.Fatal("host projection altered the application-owned hierarchy", window, screen, style)
    }

    if w, h := m.TakeClientSize(); w != width || h != height || m.Canvas() == nil {
        t.Fatal("missing initial surface", w, h)
    }

    if err := m.Resize(screen.Dx(), screen.Dy()); err != nil {
        t.Fatal(err)
    }

    placement, ok := m.Placement()
    x := float64(left) / float64(screen.Dx() - width)
    y := float64(screen.Dy() - bottom - height) / float64(screen.Dy() - height)

    if !ok || !placement.Visible || placement.Width != width || placement.Height != height ||
        placement.Left != x || placement.Top != y || m.windowRect(main) != want {
        t.Fatal("host layout changed the PM window", placement, want)
    }

    m.write(className, []byte("Renamed\x00"))
    m.winSetWindowText(params{main, className})

    if m.Title() != "Renamed" || m.Frames()[0].Title != m.Title() {
        t.Fatal("a window caption change did not reach the host")
    }

    m.winSetWindowPos(params{main, hwndTop, bottom, left, height, width, swpMove | swpSize})

    if w, h := m.TakeClientSize(); w != height || h != width {
        t.Fatal("guest resize failed", w, h)
    }

    m.winShowWindow(params{main, pmFalse})

    if _, _, style = m.DesktopBounds(); style & wsVisible != 0 || m.Canvas() != nil {
        t.Fatal("hidden root still painted")
    }

    m.winShowWindow(params{main, pmTrue})
    m.winSetWindowPos(params{main, hwndTop, left, bottom, maxSurfaceAxis + 1, height, swpSize})

    if w, h := m.TakeClientSize(); w != 0 || h != 0 || m.Canvas() != nil {
        t.Fatal("unbounded surface request", w, h)
    }

    m.winSetParent(params{main, hwndObject, pmFalse})

    if m.DesktopClient() || m.clientHWND != client {
        t.Fatal("reparenting retained an inactive desktop surface")
    }

    m.winSetParent(params{main, hwndDesktop, pmFalse})
    m.winSetWindowPos(params{main, hwndTop, left, bottom, width, height, swpSize})
    m.detectDesktopClient()

    if !m.DesktopClient() || m.winDestroyWindow(params{main}) != pmTrue ||
        m.DesktopClient() || m.clientHWND != client {
        t.Fatal("desktop projection survived destruction")
    }
}

// TestWindowCaptionCallback lets a subclass reject the original caption
// or pass a shorter one on to the default procedure through WNDPARAMS.
func TestWindowCaptionCallback(t *testing.T) {
    const (
        procedure = 0 // First synthetic LX import.
        text      = rasterPage
        prefix    = "Visible"
        caption   = prefix + " suffix"
        original  = "Original"
    )

    m := newCallbackMachine(t, nil)
    h := m.clientHWND
    stack := m.reg(sp)
    forward := false
    received := false

    //interceptCaption checks the complete incoming packet before shortening it
    interceptCaption := func(m *Machine, p params) int {
        packet := p[2]

        if p[0] != h || p[1] != wmSetWindowParams || m.word(packet) != wpmText ||
            m.word(packet + wndTextLength) != len(caption) || m.word(packet + wndTextAddress) != text {
            t.Fatal("incorrect WM_SETWINDOWPARAMS payload")
        }

        received = true

        if !forward {
            return pmFalse
        }

        m.words(packet + wndTextLength, len(prefix))

        return m.winDefWindowProc(p)
    }
    m.imports = []boundImport{{flatExport: &flatExport{name: "Caption", call: interceptCaption}}}
    m.procs[h] = trapAddress(procedure)
    m.titles[h] = original

    m.write(text, []byte(caption + "\x00"))

    if m.winSetWindowText(params{h, text}) != pmFalse || !received ||
        m.titles[h] != original || m.reg(sp) != stack {
        t.Fatal("rejected caption bypassed the subclass or leaked stack space")
    }

    forward = true

    if m.winSetWindowText(params{h, text}) != pmTrue || m.titles[h] != prefix || m.reg(sp) != stack {
        t.Fatal("default procedure ignored the subclass text length or leaked stack space")
    }
}
