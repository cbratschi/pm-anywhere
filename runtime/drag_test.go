package pm

import "testing"

// TestDragDescriptors checks transfer array bounds, synchronous message
// results, string ownership and the packed 32-bit drag information layout.
func TestDragDescriptors(t *testing.T) {
    const (
        item = rasterPage
        name = rasterPage + 64
    )

    m := newAPIMachine(t)
    info := callOrdinal(t, m, "PMDRAG.34", 2)
    transfer := callOrdinal(t, m, "PMDRAG.35", 2)

    if m.word(info) != 92 || m.word(info + 16) != 2 ||
        m.word(transfer) != 28 || m.word(transfer + 28) != 28 {
        t.Fatal("wrong item or transfer array layout")
    }

    m.putText(name, "Bitmap", 64)

    label := callOrdinal(t, m, "PMDRAG.33", name)

    m.words(item, m.clientHWND, 22, label)

    if callOrdinal(t, m, "PMDRAG.57", info, item, 36, 1) != 1 ||
        callOrdinal(t, m, "PMDRAG.46", info, 1) != info + 56 ||
        callOrdinal(t, m, "PMDRAG.46", info, 2) != 0 || m.word(info + 64) != label {
        t.Fatal("wrong inline item pointer")
    }

    if callOrdinal(t, m, "PMDRAG.37", label) != 1 ||
        callOrdinal(t, m, "PMDRAG.37", label) != 0 {
        t.Fatal("string handle was released twice")
    }

    if callOrdinal(t, m, "PMDRAG.42", m.clientHWND, 0x329, transfer + 28, 7) != 1 ||
        callOrdinal(t, m, "PMDRAG.42", m.clientHWND, 0x329, transfer + 56, 8) != 0 ||
        len(m.queue) != 1 || m.queue[0].event != (event{m.clientHWND, 0x329, transfer + 28, 7}) {
        t.Fatal("asynchronous render request was lost or accepted an invalid pointer")
    }

    const position = 42

    m.scrollbars[m.clientHWND] = scrollbar{position: position}

    if callOrdinal(t, m, "PMDRAG.54", m.clientHWND, sbmQueryPos, 0, 0) != position {
        t.Fatal("synchronous transfer did not return the target result")
    }

    if callOrdinal(t, m, "PMDRAG.40", transfer + 28) != 0 ||
        callOrdinal(t, m, "PMDRAG.40", transfer) != 1 ||
        callOrdinal(t, m, "PMDRAG.39", info) != 1 || len(m.alloc) != 0 {
        t.Fatal("invalid transfer lifetime")
    }
}

// TestWorkplaceObjects checks stable handles, aliases, folder destinations,
// read-only snapshots and data preservation across virtual file operations.
func TestWorkplaceObjects(t *testing.T) {
    const name = rasterPage

    m := newAPIMachine(t)

    if _, err := m.Drive.Put("PICTURES\\TEST.BMP", []byte("example")); err != nil {
        t.Fatal(err)
    }

    if err := m.Drive.Mount("D", map[string][]byte{"READ.BMP": {5}}); err != nil {
        t.Fatal(err)
    }

    query := func(path string) int {
        m.putText(name, path, 128)

        return callOrdinal(t, m, "PMWP.252", name)
    }

    source := query("C:\\PICTURES\\TEST.BMP")
    desktop := query("<WP_DESKTOP>")

    m.putText(name, "OBJECTID=<MY_TEST>;TITLE=Example;", 128)

    if source == 0 || desktop == 0 ||
        callOrdinal(t, m, "PMWP.250", source, name) != 1 || query("<MY_TEST>") != source {
        t.Fatal("could not resolve an object ID")
    }

    clone := callOrdinal(t, m, "PMWP.288", source, desktop)

    if clone == 0 || clone == source || query("C:\\DESKTOP\\TEST.BMP") != clone ||
        string(m.Drive.files["C:\\DESKTOP\\TEST.BMP"]) != "example" {
        t.Fatal("virtual copy did not preserve data")
    }

    if callOrdinal(t, m, "PMWP.287", source, desktop) != 0 ||
        callOrdinal(t, m, "PMWP.251", clone) != 1 ||
        callOrdinal(t, m, "PMWP.287", source, desktop) != source ||
        query("C:\\PICTURES\\TEST.BMP") != 0 || query("<MY_TEST>") != source {
        t.Fatal("collision or move handling lost the original handle")
    }

    mounted := query("D:\\READ.BMP")

    if mounted == 0 || callOrdinal(t, m, "PMWP.251", mounted) != 0 ||
        callOrdinal(t, m, "PMWP.287", mounted, desktop) != 0 ||
        query("D:\\READ.BMP") != mounted {
        t.Fatal("read-only snapshot was changed")
    }
}
