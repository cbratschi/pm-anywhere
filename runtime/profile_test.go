package pm

import (
    "bytes"
    "testing"
)

// Nonoverlapping guest buffers hold the profile arguments and output ULONG.
const (
    prfTestSlot   = 64 // Bytes per string, enough for two small enumerated names.
    prfTestPath   = rasterPage
    prfTestApp    = prfTestPath + prfTestSlot
    prfTestKey    = prfTestApp + prfTestSlot
    prfTestInput  = prfTestKey + prfTestSlot
    prfTestOutput = prfTestInput + prfTestSlot
    prfTestSize   = prfTestOutput + prfTestSlot
)

// profileMachine prepares a case-sensitive application and key on a fresh drive.
func profileMachine(t *testing.T) *Machine {
    t.Helper()

    m := newAPIMachine(t)

    m.putText(prfTestApp, "Editor", prfTestSlot)
    m.putText(prfTestKey, "Color", prfTestSlot)

    return m
}

// TestProfilePaths uses the packed PRFPROFILE fields from PMSHL.H and checks
// sizing, bounded copies and validation before either destination changes.
func TestProfilePaths(t *testing.T) {
    const (
        packet     = prfTestPath
        systemSize = packet + 8 // Offset of cchSysName in the x86 record.
        user       = "C:\\OS2\\OS2.INI"
        system     = "C:\\OS2\\OS2SYS.INI"
        sizeOnly   = 0
        prefix     = "C:\\"
        short      = len(prefix) + singleUnit
        guard      = "unchanged"
    )

    m := profileMachine(t)

    m.words(packet, sizeOnly, nullPointer, sizeOnly, nullPointer)

    if callOrdinal(t, m, "PMSHAPI.107", pmAnchor, packet) != pmTrue ||
        m.word(packet) != len(user) + singleUnit || m.word(systemSize) != len(system) + singleUnit {
        t.Fatal("profile path sizes must include both terminators")
    }

    m.putText(prfTestOutput, guard, prfTestSlot)
    m.words(packet, prfTestSlot, prfTestInput, short, prfTestOutput)

    if m.prfQueryProfile(params{pmAnchor, packet}) != pmTrue ||
        m.text(prfTestInput) != user || m.text(prfTestOutput) != prefix ||
        m.text(prfTestOutput + short) != guard[short:] || m.word(systemSize) != len(system) + singleUnit {
        t.Fatal("short system profile buffer damaged the caller's data or lost the required size")
    }

    m.putText(prfTestInput, guard, prfTestSlot)
    m.words(packet, prfTestSlot, prfTestInput, prfTestSlot, nullPointer)

    if m.prfQueryProfile(params{pmAnchor, packet}) != pmFalse || m.text(prfTestInput) != guard {
        t.Fatal("invalid system buffer allowed a partial write")
    }
}

// TestProfileHandles checks handle lifetime, path aliases and isolation.
// The fixture contains embedded NUL and non-ASCII bytes.
func TestProfileHandles(t *testing.T) {
    m := profileMachine(t)
    open := func(path string) int {
        m.putText(prfTestPath, path, prfTestSlot)

        return callOrdinal(t, m, "PMSHAPI.102", nullHandle, prfTestPath)
    }

    first := open("prefs.ini")
    other := open("second.ini")
    alias := open("C:\\PREFS.INI")
    data := []byte{0xff, 0, 0x82, 0x41}

    if first == nullHandle || other == nullHandle || alias == nullHandle || first == alias {
        t.Fatal("missing independent profile handles")
    }

    m.write(prfTestInput, data)

    if m.prfWriteProfileData(params{first, prfTestApp, prfTestKey, prfTestInput, len(data)}) != pmTrue ||
        m.prfCloseProfile(params{first}) != pmTrue || m.prfCloseProfile(params{first}) != pmFalse {
        t.Fatal("write or handle retirement failed")
    }

    for _, handle := range []int{other, first, hiniProfile} {
        if m.prfQueryProfileSize(params{handle, prfTestApp, prfTestKey, prfTestSize}) != pmFalse {
            t.Fatal("private setting leaked into an unrelated or retired handle")
        }
    }

    if m.prfQueryProfileSize(params{alias, prfTestApp, prfTestKey, prfTestSize}) != pmTrue ||
        m.word(prfTestSize) != len(data) ||
        m.prfQueryProfileData(params{alias, prfTestApp, prfTestKey, prfTestOutput, prfTestSize}) != pmTrue ||
        !bytes.Equal(m.read(prfTestOutput, len(data)), data) {
        t.Fatal("binary value changed between handles")
    }

    if m.prfCloseProfile(params{alias}) != pmTrue {
        t.Fatal("failed to close the second handle")
    }

    reopened := open("prefs.ini")

    if reopened == nullHandle ||
        m.prfQueryProfileSize(params{reopened, prfTestApp, prfTestKey, prfTestSize}) != pmTrue {
        t.Fatal("profile missing after reopen")
    }
}

// TestProfileDefaults distinguishes a missing key, an empty string and a
// signed numeric prefix. HINI_PROFILE combines user and system values.
func TestProfileDefaults(t *testing.T) {
    const (
        fallback  = 91  // Distinct from both stored values and a nonnumeric zero.
        system    = 102 // PM1 topic 998 uses the numeric prefix of 102abc.
        user      = -42
        emptySize = 1 // Just the stored ASCIIZ terminator.
    )

    m := profileMachine(t)
    read := func(h int) int {
        return int(int32(m.prfQueryProfileInt(params{h, prfTestApp, prfTestKey, fallback})))
    }
    write := func(h int, value string) {
        t.Helper()

        m.putText(prfTestInput, value, prfTestSlot)

        if m.prfWriteProfileString(params{h, prfTestApp, prfTestKey, prfTestInput}) != pmTrue {
            t.Fatal("profile string write failed")
        }
    }

    write(hiniSystemProfile, "102abc")

    if read(hiniProfile) != system || read(hiniUserProfile) != fallback {
        t.Fatal("incorrect user and system lookup")
    }

    write(hiniProfile, "-42")

    if read(hiniProfile) != user || read(hiniSystemProfile) != system || read(hiniUserProfile) != user {
        t.Fatal("writing through HINI_PROFILE did not update only the user profile")
    }

    m.putText(prfTestKey, "color", prfTestSlot)

    if read(hiniProfile) != fallback {
        t.Fatal("profile key lookup ignored case")
    }

    write(hiniUserProfile, "")

    if m.prfQueryProfileSize(params{hiniUserProfile, prfTestApp, prfTestKey, prfTestSize}) != pmTrue ||
        m.word(prfTestSize) != emptySize {
        t.Fatal("empty string treated as deletion")
    }

    if m.prfWriteProfileString(params{hiniProfile, prfTestApp, nullPointer, nullPointer}) != pmTrue ||
        read(hiniProfile) != fallback {
        t.Fatal("application deletion left a key behind")
    }

    m.putText(prfTestKey, "Color", prfTestSlot)

    if read(hiniProfile) != system || m.prfCloseProfile(params{hiniSystemProfile}) != pmFalse {
        t.Fatal("system profile lost its value or handle")
    }
}

// TestProfileBuffers distinguishes the complete enumeration storage size
// from the count without the final list NUL. A failed scalar read preserves
// the caller's previous contents, including any fallback text.
func TestProfileBuffers(t *testing.T) {
    const (
        missing = 0 // PrfQueryProfileString fails without a key or fallback.
        apps    = "Editor\x00\x00"
        keys    = "Color\x00\x00"
        short   = 3 // Too short for either list or the stored value.
        initial = "untouched"
    )

    m := profileMachine(t)

    m.putText(prfTestInput, "blue", prfTestSlot)
    m.putText(prfTestOutput, initial, prfTestSlot)

    request := params{hiniProfile, prfTestApp, prfTestKey, nullPointer, prfTestOutput, prfTestSlot}

    if m.prfQueryProfileString(request) != missing ||
        m.text(prfTestOutput) != initial {
        t.Fatal("missing key with a null default overwrote the caller's buffer")
    }

    if m.prfWriteProfileString(params{hiniProfile, prfTestApp, prfTestKey, prfTestInput}) != pmTrue {
        t.Fatal("cannot write profile data")
    }

    m.words(prfTestSize, short)

    if m.prfQueryProfileData(params{hiniProfile, prfTestApp, prfTestKey, prfTestOutput, prfTestSize}) != pmFalse ||
        m.text(prfTestOutput) != initial {
        t.Fatal("partial binary read")
    }

    for app, expected := range map[int]string{nullPointer: apps, prfTestApp: keys} {
        if m.prfQueryProfileSize(params{hiniProfile, app, nullPointer, prfTestSize}) != pmTrue ||
            m.word(prfTestSize) != len(expected) {
            t.Fatal("incorrect enumeration storage size")
        }

        query := params{hiniProfile, app, nullPointer, nullPointer, prfTestOutput, len(expected)}
        result := m.prfQueryProfileString(query)

        if result != len(expected) - singleUnit || string(m.read(prfTestOutput, len(expected))) != expected {
            t.Fatal("incomplete string enumeration")
        }

        if m.prfQueryProfileData(params{hiniProfile, app, nullPointer, prfTestOutput, prfTestSize}) != pmTrue ||
            m.word(prfTestSize) != len(expected) - singleUnit {
            t.Fatal("incorrect binary enumeration byte count")
        }
    }
}
