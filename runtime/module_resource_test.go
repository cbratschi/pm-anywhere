package pm

import (
    "bytes"
    "image"
    "image/draw"
    "testing"

    "golang.org/x/image/bmp"
)

// The synthetic executable and guest DLL intentionally reuse every ID.
// The two colors identify the source through GPI and the button painter.
const (
    moduleResourceID = 17
    moduleBundle     = 2 // String and message 17 occupy slot 1 of bundle 2.
    moduleEXEColor   = 0x174a85
    moduleDLLColor   = 0xc43d25
    moduleDlgButton  = 371
    moduleEXEButton  = 372
    moduleUnknown    = firstDLLHandle + 1 // Exactly one DLL is linked.
)

// moduleResources builds an in-memory LX resource set with private copies
// of the same menu, text and accelerator templates in two guest modules.
func moduleResources(t *testing.T) *Machine {
    t.Helper()

    const (
        exeAddr = rasterPage + 256 // Separate read-only resource addresses.
        dllAddr = rasterPage + 512
    )

    m := newAPIMachine(t)
    module := &Image{}
    m.Image.libraries = []library{{name: "C:\\RES.DLL", handle: firstDLLHandle, image: module}}

    //RT_MENU has a ten-byte header and one MIS_TEXT item. The final
    //USHORT in each ACCEL record carries the marker command ID.
    exeText := []byte{0x52, 3, 0, 4, 'E', 'X', 'E', 0}
    dllText := []byte{0x52, 3, 0, 5, 'D', 'L', 'L', '2', 0}

    m.Image.resources = map[resourceID][]byte{
        {rtString, moduleBundle}:         exeText,
        {rtMessage, moduleBundle}:        exeText,
        {rtMenu, moduleResourceID}:       {20, 0, 0, 0, 0, 0, 10, 0, 1, 0, 1, 0, 0, 0, 15, 0, 'E', 'X', 'E', 0},
        {rtAccelTable, moduleResourceID}: {1, 0, 0x52, 3, 1, 0, 'X', 0, 15, 0},
    }
    module.resources = map[resourceID][]byte{
        {rtString, moduleBundle}:         dllText,
        {rtMessage, moduleBundle}:        dllText,
        {rtMenu, moduleResourceID}:       {20, 0, 0, 0, 0, 0, 10, 0, 1, 0, 1, 0, 0, 0, 16, 0, 'D', 'L', 'L', 0},
        {rtAccelTable, moduleResourceID}: {1, 0, 0x52, 3, 1, 0, 'Y', 0, 16, 0},
    }
    m.Image.resourceAddr = map[resourceID]int{{rtString, moduleBundle}: exeAddr}
    module.resourceAddr = map[resourceID]int{{rtString, moduleBundle}: dllAddr}

    m.write(exeAddr, exeText)
    m.write(dllAddr, dllText)

    return m
}

// TestModuleResourceAddress checks the addresses and lengths published by
// DOSCALLS and verifies that a failed query leaves the output untouched.
func TestModuleResourceAddress(t *testing.T) {
    const (
        out      = rasterPage
        size     = out + dwordBytes
        invalid  = wordMask + 1 // An ULONG outside the 16-bit resource ID range.
        sentinel = 0x12345678
    )

    m := moduleResources(t)
    dll := m.Image.libraries[0].image
    key := resourceID{rtString, moduleBundle}

    for _, c := range []struct {
        handle int
        image  *Image
    }{{nullHandle, m.Image}, {mainModule, m.Image}, {firstDLLHandle, dll}} {
        if callOrdinal(t, m, "DOSCALLS.352", c.handle, rtString, moduleBundle, out) != rcOK ||
            callOrdinal(t, m, "DOSCALLS.572", c.handle, rtString, moduleBundle, size) != rcOK ||
            m.word(out) != c.image.resourceAddr[key] ||
            !bytes.Equal(m.read(m.word(out), m.word(size)), c.image.resources[key]) {
            t.Fatalf("wrong resource object for HMODULE %d", c.handle)
        }
    }

    m.words(out, sentinel)

    for _, key := range []string{"DOSCALLS.352", "DOSCALLS.572"} {
        if callOrdinal(t, m, key, moduleUnknown, rtString, moduleBundle, out) != rcInvalidHandle ||
            callOrdinal(t, m, key, nullHandle, invalid, moduleBundle, out) != rcInvalidParameter ||
            callOrdinal(t, m, key, firstDLLHandle, rtString, invalid, out) != rcInvalidParameter ||
            m.word(out) != sentinel {
            t.Fatalf("%s accepted an invalid HMODULE, type or resource ID", key)
        }
    }
}

// TestModuleTextAndMenus verifies PM lookup including one truncated
// length-prefixed string and a missing module with a colliding EXE ID.
func TestModuleTextAndMenus(t *testing.T) {
    const (
        capacity = 8 // All test strings and their NUL fit without truncation.
        oneItem  = 1
    )

    m := moduleResources(t)
    exe := m.Image
    dll := m.Image.libraries[0].image

    for _, key := range []string{"PMWIN.781", "PMWIN.779"} {
        for _, c := range []struct {
            handle int
            want   string
        }{{firstDLLHandle, "DLL2"}, {mainModule, "EXE"}, {nullHandle, "EXE"}} {
            if callOrdinal(t, m, key, pmAnchor, c.handle, moduleResourceID, capacity, rasterPage) != len(c.want) ||
                m.text(rasterPage) != c.want {
                t.Fatalf("%s returned the wrong string for HMODULE %d", key, c.handle)
            }
        }
    }

    menu := callOrdinal(t, m, "PMWIN.778", m.clientHWND, firstDLLHandle, moduleResourceID)
    accel := callOrdinal(t, m, "PMWIN.776", pmAnchor, firstDLLHandle, moduleResourceID)

    if len(m.loadedMenus[menu]) != oneItem || m.loadedMenus[menu][0].Label != "DLL" ||
        m.owners[menu] != m.clientHWND || !bytes.Equal(m.tables[accel], dll.Resource(rtAccelTable, moduleResourceID)) ||
        m.Image != exe {
        t.Fatal("resource selection replaced the active image, owner, menu or accelerator")
    }

    const truncated = 4 // A byte count without the corresponding payload.

    dll.resources[resourceID{rtString, moduleBundle}] = dll.Resource(rtString, moduleBundle)[:truncated]

    if callOrdinal(t, m, "PMWIN.781", pmAnchor, firstDLLHandle, moduleResourceID, capacity, rasterPage) != 0 ||
        callOrdinal(t, m, "PMWIN.778", m.clientHWND, moduleUnknown, moduleResourceID) != nullHandle ||
        callOrdinal(t, m, "PMWIN.776", pmAnchor, moduleUnknown, moduleResourceID) != nullHandle {
        t.Fatal("a missing or malformed DLL resource resolved to the EXE")
    }
}

// moduleButtonBitmap encodes a flat, non-theme color that is easy to find
// in the final button face without relying on a specific caption alignment.
func moduleButtonBitmap(t *testing.T, ink int) []byte {
    t.Helper()

    const side = 6 // Synthetic artwork fits completely in the dialog button.

    bitmap := image.NewRGBA(image.Rect(0, 0, side, side))

    var data bytes.Buffer

    draw.Draw(bitmap, bitmap.Rect, image.NewUniform(rasterColor(ink)), image.Point{}, draw.Src)

    if err := bmp.Encode(&data, bitmap); err != nil {
        t.Fatal(err)
    }

    return data.Bytes()
}

// TestModuleDialogArtwork checks that a DLL template's BS_BITMAP keeps
// using its original resource module even when WinSetWindowText supplies
// the image ID after creation and a competing EXE image is already cached.
func TestModuleDialogArtwork(t *testing.T) {
    const (
        title      = "#17" // PM bitmap syntax for moduleResourceID.
        capacity   = len(title) + 1
        nativeSize = 0 // GpiLoadBitmap uses the resource dimensions.
    )

    m := moduleResources(t)
    dll := m.Image.libraries[0].image
    bitmapKey := resourceID{rtBitmap, moduleResourceID}
    dialogKey := resourceID{rtDialog, registryDialogID}
    child := dialogItem{ID: moduleDlgButton, Class: wcButton, Style: wsVisible | bsBitmap}

    m.Image.resources[bitmapKey] = moduleButtonBitmap(t, moduleEXEColor)
    m.Image.resources[dialogKey] = registryDialog(nil, wsVisible)
    dll.resources[bitmapKey] = moduleButtonBitmap(t, moduleDLLColor)
    dll.resources[dialogKey] = registryDialog([]dialogItem{child}, wsVisible)

    dialog := callOrdinal(t, m, "PMWIN.924", hwndDesktop, hwndDesktop, nullPointer, firstDLLHandle, registryDialogID)
    button := m.children[pair{dialog, moduleDlgButton}]

    if dialog == nullHandle || button == nullHandle {
        t.Fatal("WinLoadDlg did not use the supplied template module")
    }

    m.putText(rasterPage, title, capacity)

    dynamic := m.winCreateWindow(params{
        dialog, systemClassPrefix | wcButton, rasterPage, wsVisible | bsBitmap,
        0, 0, registryWidth, registryHeight, dialog, hwndTop, moduleEXEButton,
    })

    if dynamic == nullHandle || callOrdinal(t, m, "PMWIN.877", button, rasterPage) != pmTrue {
        t.Fatal("could not set up the bitmap controls")
    }

    for _, c := range []struct {
        module, hwnd, color int
    }{{firstDLLHandle, button, moduleDLLColor}, {nullHandle, dynamic, moduleEXEColor}} {
        h := callOrdinal(t, m, "PMGPI.399", dialog, c.module, moduleResourceID, nativeSize, nativeSize)
        ink := rasterColor(c.color)

        if m.bitmaps[h] == nil || m.bitmaps[h].At(0, 0) != ink {
            t.Fatalf("GpiLoadBitmap chose the wrong image for module %d", c.module)
        }

        view := ClientView{Width: registryWidth, Height: registryHeight}

        m.drawItem(&view, m.controls[c.hwnd].dialogItem)

        out := image.NewRGBA(view.deviceClient(logicalDPI))

        view.PaintAtDPI(out, logicalDPI)

        if !bytes.Contains(out.Pix, []byte{ink.R, ink.G, ink.B, ink.A}) {
            t.Fatalf("button HWND %d lost module %d's bitmap", c.hwnd, c.module)
        }
    }
}
