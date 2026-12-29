package pm

import (
    "bytes"
    "maps"
    "slices"
)

// placementKey identifies a PM user profile entry. Both names are case sensitive.
type placementKey struct {
    application string
    key         string
}

// windowPlacement stores the PM coordinates used by WinSetWindowPos and the
// local presentation parameters. A restored window may have a different HWND.
type windowPlacement struct {
    origin     pair
    size       pair
    attributes map[int][]byte
}

// placementEntry reads both guest strings and locates the owning presentation.
// WM_SAVEAPPLICATION can still store the placement during window teardown.
func (m *Machine) placementEntry(p params) (placementKey, *Presentation) {
    if p[0] == nullPointer || p[1] == nullPointer {
        m.pmFailure(pmerrInvalidStringParm)

        return placementKey{}, nil
    }

    view := m.messageFrame(p[2])

    if !view.ownsWindow(p[2]) {
        m.pmFailure(pmerrInvalidHWND)

        return placementKey{}, nil
    }

    return placementKey{m.text(p[0]), m.text(p[1])}, view
}

// winStoreWindowPos saves geometry and local PM parameters for this virtual
// drive. The record survives destruction of the original window. No host
// profile or on-disk INI file is read or written.
func (m *Machine) winStoreWindowPos(p params) int {
    key, view := m.placementEntry(p)

    if view == nil || m.Drive == nil {
        return pmFalse
    }

    hwnd := p[2]
    record := windowPlacement{
        origin:     view.origins[hwnd],
        size:       view.sizes[hwnd],
        attributes: make(map[int][]byte),
    }

    if hwnd == view.frameHWND && view.standardDialogFrame() {
        //fixed dialogs accept outer dimensions when restoring their frame
        record.size, _ = view.frameBounds()
    }

    for entry, data := range view.windows.parameters {
        if entry[0] == hwnd {
            record.attributes[entry[1]] = bytes.Clone(data)
        }
    }

    //each placement consumes one slot plus one per presentation parameter
    records := m.Drive.placements
    used := 1 + len(record.attributes)

    for name, saved := range records {
        if name != key {
            used += 1 + len(saved.attributes)
        }
    }

    //the saved table has the same budget as the live parameter table
    if used > maxParameters {
        return pmFalse
    }

    if records == nil {
        records = make(map[placementKey]windowPlacement)
        m.Drive.placements = records
    }

    records[key] = record

    return pmTrue
}

// winRestoreWindowPos restores a saved pair of profile names to a live window.
// A missing record leaves the current coordinates and parameters untouched.
func (m *Machine) winRestoreWindowPos(p params) int {
    key, view := m.placementEntry(p)

    if view == nil || m.Drive == nil {
        return pmFalse
    }

    hwnd := p[2]

    if view.destroying[hwnd] {
        return m.pmFailure(pmerrInvalidHWND)
    }

    saved, ok := m.Drive.placements[key]

    if !ok {
        return pmFalse
    }

    position := params{
        hwnd, nullHandle,
        saved.origin[0], saved.origin[1],
        saved.size[0], saved.size[1],
        swpMove | swpSize,
    }

    return m.applyWindowPosition(position, saved.attributes)
}

// restoreWindowParameters checks capacity before changing any parameters.
// Notify the owner once per changed value in a stable order.
func (m *Machine) restoreWindowParameters(hwnd int, attributes map[int][]byte) bool {
    values := m.windows.parameters
    count := len(values)

    for id := range attributes {
        if values[pair{hwnd, id}] == nil {
            count++
        }
    }

    if count > maxParameters {
        return false
    }

    for _, id := range slices.Sorted(maps.Keys(attributes)) {
        key := pair{hwnd, id}
        data := attributes[id]

        if !bytes.Equal(values[key], data) {
            m.storeParameter(key, bytes.Clone(data))
            m.notifyParameter(hwnd, id)
        }
    }

    return true
}
