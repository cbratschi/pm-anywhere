package pm

import (
    "bytes"
    "testing"
)

// nestedMenuData constructs a flat MT with one cascade and a separator.
// The nested MT uses CP437 for an opaque command such as a box-drawing label.
// The same B5 byte is an accented capital in the CP850 parent.
func nestedMenuData() []byte {
    return []byte{
        42, 0, 0, 0, 0x52, 3, 4, 0, 2, 0,
        17, 0, 0, 0, 11, 0, 0xb5, 0,
        18, 0, 0, 0, 0xb5, 1, 4, 0, 1, 0,
        1, 0, 0, 0x20, 23, 0, 0xb5, 0,
        4, 0, 0, 0, 0, 0,
    }
}

// TestCreateMenu compares a guest memory template and an RT_MENU. Reusing
// the caller's storage must not mutate either live copy.
func TestCreateMenu(t *testing.T) {
    const (
        create    = "PMWIN.907" // WinCreateMenu.
        load      = "PMWIN.778" // WinLoadMenu.
        offset    = 1           // Exercise an unaligned packed template header.
        address   = rasterPage + offset
        resource  = 51 // Same MT supplied as a resource.
        commands  = 2  // Parent heading and separator.
        cascade   = 11 // MTI IDs in nestedMenuData.
        commandID = 23
        oneItem   = 1 // One nested checked command.
    )

    m := newAPIMachine(t)
    frame := m.frameHWND
    data := nestedMenuData()
    m.Image.resources = map[resourceID][]byte{{rtMenu, resource}: data}

    m.write(address, data)

    bar := callOrdinal(t, m, create, frame, address)
    popup := callOrdinal(t, m, load, hwndObject, nullHandle, resource)

    m.write(address, bytes.Repeat([]byte{0}, len(data)))

    if bar == nullHandle || popup == nullHandle || popup == bar ||
        m.frameActionBar(frame) != bar || m.winWindowFromID(params{frame, fidMenu}) != bar ||
        m.winWindowFromID(params{hwndObject, fidMenu}) != popup ||
        m.winIsWindowVisible(params{popup}) != pmFalse {
        t.Fatal("template menus did not acquire independent frame and object parents")
    }

    for handle, parent := range map[int]int{bar: frame, popup: hwndObject} {
        menu := m.loadedMenus[handle]

        if m.parents[handle] != parent || m.owners[handle] != parent ||
            m.systemClasses[handle] != wcMenu || m.winQueryWindowUShort(params{handle, qwsID}) != fidMenu {
            t.Fatal("wrong WC_MENU identity", handle)
        }

        if len(menu) != commands || menu[0].ID != cascade || menu[0].Label != "Á" ||
            menu[1].style != misSeparator || len(menu[0].Children) != oneItem {
            t.Fatal("wrong parent menu", menu)
        }

        nested := menu[0].Children[0]

        if nested.ID != commandID || nested.Label != "╡" || nested.attributes != miaChecked {
            t.Fatal("nested MT lost its code page or attributes", nested)
        }
    }

    if m.winDestroyWindow(params{bar}) != pmTrue || len(m.Menu) != 0 ||
        m.winWindowFromID(params{frame, fidMenu}) != nullHandle || !m.liveWindow(popup) {
        t.Fatal("destroying a bar left a heading or affected the independent popup")
    }
}

// TestCreateMenuRejected checks the caller does not lose a live menu or a
// handle on a truncated MT, bad count, missing NUL or an invalid parent.
func TestCreateMenuRejected(t *testing.T) {
    const (
        address         = rasterPage
        invalidParent   = 0x7ffffffe // Outside the allocated window table.
        countOffset     = menuHeaderBytes - wordBytes
        childLength     = 18        // After the first MTI and its label.
        childTerminator = 35        // Last byte before the outer separator.
        versionAt       = wordBytes // Version 1 would require a larger header.
    )

    m := newAPIMachine(t)
    owner := m.clientHWND
    serial := m.serial
    data := nestedMenuData()

    m.write(address, data)

    checkGPIError(t, m, m.winCreateMenu(params{invalidParent, address}), nullHandle, pmerrInvalidHWND)

    last := rasterPage + page - dwordBytes

    m.words(last, len(data))

    for _, bad := range []int{nullPointer, bitmapTestInvalid, last} {
        if m.winCreateMenu(params{owner, bad}) != nullHandle {
            t.Fatal("unreadable template was accepted", bad)
        }
    }

    for _, at := range []int{countOffset, childLength, childTerminator, versionAt} {
        bad := bytes.Clone(data)

        bad[at]++ // Increment the count or extent, or remove the terminator.

        m.write(address, bad)

        if m.winCreateMenu(params{owner, address}) != nullHandle {
            t.Fatal("corrupt template was accepted", at)
        }
    }

    for size := range len(data) {
        bad := bytes.Clone(data)

        le.PutUint32(bad, uint32(size))

        m.write(address, bad)

        if m.winCreateMenu(params{owner, address}) != nullHandle {
            t.Fatal("truncated template was accepted", size)
        }
    }

    if len(m.loadedMenus) != 0 || m.serial != serial {
        t.Fatal("a malformed template consumed a menu handle")
    }
}

// TestCreateMenuOwner checks an empty resource with an extended header,
// PRESPARAMS and a parent in a suspended frame.
func TestCreateMenuOwner(t *testing.T) {
    const (
        address    = rasterPage
        oneByte    = 1  // Malformed length of the empty PRESPARAMS payload.
        sizeOffset = 12 // MENUTEMPLATE.offPresParams in the fixture.
    )

    m := newAPIMachine(t)
    owner := m.Presentation
    data := []byte{16, 0, 0, 0, 0x52, 3, 12, 0, 0, 0, 12, 0, 0, 0, 0, 0}

    m.write(address, data)
    m.pushFrame()

    active := m.Presentation
    handle := m.winCreateMenu(params{owner.clientHWND, address})

    if handle == nullHandle || m.Presentation != active || active.liveWindow(handle) ||
        !owner.liveWindow(handle) || owner.windowID(handle) != fidMenu ||
        m.winWindowFromID(params{owner.clientHWND, fidMenu}) != handle || m.next() == handle {
        t.Fatal("template handle leaked out of the receiving presentation")
    }

    m.words(address + sizeOffset, oneByte)

    if m.winCreateMenu(params{owner.clientHWND, address}) != nullHandle ||
        m.winDestroyWindow(params{handle}) != pmTrue ||
        m.winWindowFromID(params{owner.clientHWND, fidMenu}) != nullHandle {
        t.Fatal("invalid parameter extent or stale child in suspended owner")
    }
}

// TestCreateMenuVersion checks the version 1 resource layout from the Warp
// PM Programming Reference, volume 2, chapter 31. A submenu can use another
// version and code page. Version bits must never increase the guest read.
func TestCreateMenuVersion(t *testing.T) {
    const (
        versionAt  = wordBytes
        badVersion = 2 // The reference defines only versions 0 and 1.
        oneItem    = 1 // Each level contains one MTI.
    )

    data := []byte{
        38, 0, 1, 0, 0x52, 3, 12, 0, 1, 0, 0, 0,
        17, 0, 0, 0, 11, 0, 0xb5, 0,
        18, 0, 0, 0, 0xb5, 1, 4, 0, 1, 0,
        1, 0, 0, 0, 23, 0, 0xb5, 0,
    }
    m := newAPIMachine(t)
    address := rasterPage + page - len(data)

    m.write(address, data)

    handle := m.winCreateMenu(params{hwndObject, address})
    items := m.loadedMenus[handle]

    if handle == nullHandle || len(items) != oneItem || items[0].Label != "Á" ||
        len(items[0].Children) != oneItem || items[0].Children[0].Label != "╡" {
        t.Fatal("versioned menu did not preserve its nested MT", items)
    }

    data[versionAt] = badVersion

    m.write(address, data)

    if m.winCreateMenu(params{hwndObject, address}) != nullHandle {
        t.Fatal("invalid menu version accepted")
    }
}

// TestCreateMenuReplacement covers loading a new bar before destroying the
// outgoing one. Restoring a manual frame must not add the menu height twice.
func TestCreateMenuReplacement(t *testing.T) {
    const (
        address  = rasterPage
        resource = 17                            // Replacement RT_MENU in the test image.
        labelAt  = menuHeaderBytes + 3 * wordBytes // Style, attributes and idItem.
    )

    m := newAPIMachine(t)
    m.manualFrame = true
    frame := m.frameHWND
    original := nestedMenuData()
    next := bytes.Clone(original)
    next[labelAt] = 'X'
    m.Image.resources = map[resourceID][]byte{{rtMenu, resource}: next}

    m.write(address, original)

    first := m.winCreateMenu(params{frame, address})
    second := m.winLoadMenu(params{frame, nullHandle, resource})

    if first == nullHandle || second == nullHandle || first == second ||
        m.winDestroyWindow(params{first}) != pmTrue || m.MenuHandle() != second ||
        m.frameActionBar(frame) != second || m.winWindowFromID(params{frame, fidMenu}) != second ||
        len(m.Menu) == 0 || m.Menu[0].Label != "X" {
        t.Fatal("releasing the old menu also discarded its replacement")
    }

    request := m.windowPosition(frame)

    if got := (pair{request[4], request[5]}); got != m.positionSize(frame) {
        t.Fatal("saving a manual frame added trim", got, m.positionSize(frame))
    }
}

// TestCreateMenuReparent checks active headings against the child index
// when a frame temporarily moves its menu to the object window.
func TestCreateMenuReparent(t *testing.T) {
    m := newAPIMachine(t)
    frame := m.frameHWND

    m.write(rasterPage, nestedMenuData())

    first := m.winCreateMenu(params{frame, rasterPage})
    second := m.winCreateMenu(params{frame, rasterPage})

    if first == nullHandle || second == nullHandle ||
        m.winSetParent(params{second, hwndObject, pmFalse}) != pmTrue ||
        m.frameActionBar(frame) != first || m.MenuHandle() != first ||
        m.winWindowFromID(params{frame, fidMenu}) != first {
        t.Fatal("the remaining menu was not restored")
    }

    if m.winDestroyWindow(params{first}) != pmTrue ||
        m.MenuHandle() != nullHandle || len(m.Menu) != 0 ||
        m.winSetParent(params{second, frame, pmFalse}) != pmTrue ||
        m.frameActionBar(frame) != second || len(m.Menu) == 0 {
        t.Fatal("detached menu survived destruction or could not be reattached")
    }
}
