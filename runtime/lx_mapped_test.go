package pm

import (
    "os"
    "testing"

    "pmanywhere/internal/hostfile"
    "pmanywhere/program"
)

// TestMappedNativeLX places an x86 procedure at a physical file offset
// beyond the guest image region. The mapped file is not itself executable.
// Only the relocated text page is available to the emulated processor.
func TestMappedNativeLX(t *testing.T) {
    if !hostfile.Native {
        return
    }

    useTestEngine(t)

    const (
        dataOffset = imageLimit + page // A file offset, not a guest address.
        marker     = 0x6a3d            // Value returned by MOV EAX, imm32 and RET.
    )

    header, code := returningLX("BIG", false, dataOffset, marker)
    source, err := os.CreateTemp(t.TempDir(), "large-*.exe")

    if err != nil {
        t.Fatal(err)
    }

    defer source.Close()

    if _, err := source.WriteAt(header, 0); err != nil {
        t.Fatal(err)
    }

    if _, err := source.WriteAt(code, dataOffset); err != nil {
        t.Fatal(err)
    }

    var views hostfile.Scope

    defer views.Close()

    raw, _, err := views.Read(source)

    if err != nil {
        t.Fatal(err)
    }

    name, image, err := program.Decode("LARGE.EXE", raw, "")

    if err != nil || len(image) != dataOffset + len(code) {
        t.Fatalf("raw selection returned %d bytes, %v", len(image), err)
    }

    if _, err := program.ArchiveInputs(raw, ""); err != nil {
        t.Fatal(err)
    }

    drive, err := NewSystemDrive()

    if err != nil {
        t.Fatal(err)
    }

    defer drive.Close()

    key, err := drive.PutReader(name, source, len(image))

    if err != nil || drive.large[key] == nil {
        t.Fatal("large EXE not disk-backed", err)
    }

    if err := source.Truncate(0); err != nil {
        t.Fatal(err)
    }

    if _, err := Load(image); err != nil {
        t.Fatal("source truncation affected the load", err)
    }

    if err := views.Close(); err != nil {
        t.Fatal(err)
    }

    m, err := drive.StartProgram(name, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    entry := m.Image.entry

    if err := drive.resize(key, 0); err != rcOK {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.reg(ax) != marker || m.guestBuffer(entry, len(code), writeAccess) {
        t.Fatal("mapped LX did not retain a private RX text object")
    }
}

// returningLX supplies a synthetic EXE or DLL whose first code page is at
// offset. The detached x86 MOV EAX, imm32 and RET return the given result.
func returningLX(name string, dll bool, offset int, result uint32) ([]byte, []byte) {
    const (
        textNumber    = 1              // First page and first object in the synthetic LX.
        count         = 1              // One valid physical page.
        firstPage     = 3 * dwordBytes // o32_pagemap follows the object flags.
        pageCount     = firstPage + dwordBytes
        fixupOffsets  = count + 1 // Start and end offsets for an empty fixup stream.
        moveImmediate = 0xb8      // x86 MOV EAX, imm32.
    )

    header := addressTestLX(name, dll)
    object := le.Uint32(header[lxObjectTable:])
    pageTable := len(header)
    fixups := pageTable + lxPageEntryBytes
    code := append(le.AppendUint32([]byte{moveImmediate}, result), nearReturn)
    header = append(header, make([]byte, lxPageEntryBytes + fixupOffsets * dwordBytes)...)

    le.PutUint32(header[lxEntryObject:], textNumber)
    le.PutUint32(header[lxPageCount:], count)
    le.PutUint32(header[lxPageTable:], uint32(pageTable))
    le.PutUint32(header[lxFixupPages:], uint32(fixups))
    le.PutUint32(header[lxDataPages:], uint32(offset))
    le.PutUint32(header[object + firstPage:], textNumber)
    le.PutUint32(header[object + pageCount:], count)
    le.PutUint16(header[pageTable + dwordBytes:], uint16(len(code)))

    return header, code
}
