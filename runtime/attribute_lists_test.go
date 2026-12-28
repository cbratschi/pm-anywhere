package pm

import (
    "bytes"
    "testing"
)

// TestAttributeListUpdates verifies the packed OS/2 structures independently
// of the encoder. The guest sets an icon and metadata in separate calls,
// reads both in reverse order and deletes only the metadata.
func TestAttributeListUpdates(t *testing.T) {
    const (
        file        = "C:\\PAIR.BMP"
        name        = rasterPage
        op          = name + len(file) + 1
        request     = op + eaOpSize
        available   = 128 // Separate input and output list buffers on the guest page.
        output      = request + available
        firstRecord = dwordBytes
        errorField  = op + 2 * dwordBytes // EAOP2.oError
    )

    m := newAPIMachine(t)
    m.Drive.files[file] = []byte("pair")

    rc, handle, _ := m.Drive.open(file, openActionOpenIfExists, openAccessReadWrite)

    if rc != rcOK {
        t.Fatalf("open returned %d", rc)
    }

    //the FEA2LIST records use a one-byte name, a terminating NUL and binary values
    icon := []byte{17, 0, 0, 0, 0, 0, 0, 0, 0x80, 1, 3, 0, 'I', 0, 1, 0, 3}
    meta := []byte{15, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 'M', 0, 7}
    remove := []byte{14, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 'm', 0}

    m.putText(name, file, len(file) + 1)
    m.words(op, request, output, eaValid)
    m.write(output, icon)

    if rc := callOrdinal(t, m, "DOSCALLS.219", name, filQueryEASize, op, eaOpSize); rc != rcOK {
        t.Fatalf("writing the icon returned %d", rc)
    }

    m.write(output, meta)

    if rc := callOrdinal(t, m, "DOSCALLS.218", handle, filQueryEASize, op, eaOpSize); rc != rcOK {
        t.Fatalf("writing metadata returned %d", rc)
    }

    //pad GEA2LIST entries M and I to a DWORD boundary except at the end
    names := []byte{
        19, 0, 0, 0,
        8, 0, 0, 0, 1, 'm', 0, 0,
        0, 0, 0, 0, 1, 'i', 0,
    }
    expected := []byte{
        29, 0, 0, 0,
        12, 0, 0, 0, 0, 1, 1, 0, 'M', 0, 7, 0,
        0, 0, 0, 0, 0x80, 1, 3, 0, 'I', 0, 1, 0, 3,
    }

    m.write(request, names)
    m.words(output, eaListHeader)

    rc = callOrdinal(t, m, "DOSCALLS.223", name, filQueryEAsFromList, op, eaOpSize)

    if rc != rcBufferOverflow ||
        m.word(output) != len(expected) {
        t.Fatalf("short query returned %d, required %d bytes", rc, m.word(output))
    }

    rc = callOrdinal(t, m, "DOSCALLS.279", handle, filQueryEAsFromList, op, eaOpSize)

    if rc != rcOK ||
        !bytes.Equal(m.read(output, len(expected)), expected) {
        t.Fatalf("handle query returned %d, output %x", rc, m.read(output, len(expected)))
    }

    before := bytes.Clone(m.Drive.ea[file])

    //an unaligned next offset must not apply even the first valid value
    m.words(output + firstRecord, eaAlignmentMask)

    rc = callOrdinal(t, m, "DOSCALLS.219", name, filQueryEASize, op, eaOpSize)

    if rc != rcEAListInconsistent ||
        m.word(errorField) != firstRecord || !bytes.Equal(m.Drive.ea[file], before) {
        t.Fatalf("malformed EA update returned %d at offset %d", rc, m.word(errorField))
    }

    m.write(output, remove)

    rc = callOrdinal(t, m, "DOSCALLS.219", name, filQueryEASize, op, eaOpSize)

    if rc != rcOK ||
        !bytes.Equal(m.Drive.ea[file], icon) {
        t.Fatalf("deleting M changed I: rc=%d, attributes=%x", rc, m.Drive.ea[file])
    }

    //a request for a missing attribute retains its name with an empty value
    withoutMeta := []byte{
        29, 0, 0, 0,
        12, 0, 0, 0, 0, 1, 0, 0, 'm', 0, 0, 0,
        0, 0, 0, 0, 0x80, 1, 3, 0, 'I', 0, 1, 0, 3,
    }

    m.words(output, available)

    rc = callOrdinal(t, m, "DOSCALLS.223", name, filQueryEAsFromList, op, eaOpSize)

    if rc != rcOK ||
        !bytes.Equal(m.read(output, len(withoutMeta)), withoutMeta) {
        t.Fatalf("path query returned %d, output %x", rc, m.read(output, len(withoutMeta)))
    }
}
