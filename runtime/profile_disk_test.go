package pm

import (
    "bytes"
    "encoding/hex"
    "math"
    "slices"
    "testing"
)

// TestProfileWireLayout independently spells out a 93-byte INI database.
// The application and key include a NUL. The 17-byte value does not.
// Fields follow the annotated OS/2 profile example linked in profile_disk.go.
func TestProfileWireLayout(t *testing.T) {
    const (
        header  = "ffffffff140000005d0000000000000000000000"
        app     = "000000002e000000000000000600060028000000"
        name    = "546573743100"
        pair    = "00000000000000000600060046000000110011004c000000"
        key     = "427974657300"
        payload = "0080ff000102030405060708090a0b0c0d"
    )

    data, err := hex.DecodeString(header + app + name + pair + key + payload)

    if err != nil {
        t.Fatal(err)
    }

    values, ok := decodeProfile(data)
    want := []byte{0, 128, 255, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}

    if !ok || !bytes.Equal(values[profileName{"Test1", "Bytes"}], want) {
        t.Fatalf("lost binary value in %v", values)
    }

    restored, ok := encodeProfile(values)

    if !ok || !bytes.Equal(restored, data) {
        t.Fatalf("serialized bytes %x, want %x", restored, data)
    }
}

// TestProfileValueInspection checks the same file across successive guest
// writes. An empty section or a damaged file must not signal installation.
func TestProfileValueInspection(t *testing.T) {
    const (
        path = "C:\\APP.INI"
        key  = "Created"
    )

    m := profileMachine(t)

    if m.Drive.HasProfileValue(path, key) || m.Drive.HasPath(path) {
        t.Fatal("inspection created a profile")
    }

    for _, row := range []struct {
        data string
        want bool
    }{
        {key, false},
        {bootProfile(profileValues{}), false},
        {bootProfile(profileValues{{"Sample", key}: {}}), false},
        {bootProfile(profileValues{{"Other", "Label"}: []byte(key)}), false},
        {bootProfile(profileValues{{"Sample", key}: []byte("today")}), true},
        {bootProfile(profileValues{}), false},
    } {
        if _, err := m.Drive.Put(path, []byte(row.data)); err != nil {
            t.Fatal(err)
        }

        if m.Drive.HasProfileValue(path, key) != row.want {
            t.Fatalf("wrong profile value result for %x", row.data)
        }
    }
}

// TestProfileDamage checks cycles, truncated names, overlapping ranges,
// length mismatches and text input. Failed opens must preserve all bytes.
func TestProfileDamage(t *testing.T) {
    const (
        path = "C:\\BROKEN.INI"
        name = len("Test") + singleUnit // Application name plus trailing NUL.
        app  = iniHeader
        key  = app + iniAppRecord + name
    )

    m := profileMachine(t)
    valid := []byte(bootProfile(profileValues{{"Test", "Item"}: []byte("entry")}))

    m.putText(prfTestPath, path, prfTestSlot)

    reject := func(input []byte) {
        t.Helper()

        if _, err := m.Drive.Put(path, input); err != nil {
            t.Fatal(err)
        }

        if m.prfOpenProfile(params{pmAnchor, prfTestPath}) != nullHandle || !bytes.Equal(m.Drive.files[path], input) {
            t.Fatal("opened or replaced a damaged profile")
        }
    }

    reject([]byte("[Text]\r\nItem=1\r\n"))
    reject(valid[:len(valid) - singleUnit])

    for offset, link := range map[int]uint32{
        app:                               app,
        key:                               uint32(key),
        app + iniAppName + iniSpanOffset:  math.MaxUint32,
        key + iniKeyValue + iniSpanOffset: uint32(key),
    } {
        data := slices.Clone(valid)

        le.PutUint32(data[offset:], link)
        reject(data)
    }

    broken := slices.Clone(valid)

    broken[key + iniKeyValue + wordBytes]++

    reject(broken)
}

// TestProfileDriveSharing reads the same private and predefined handles
// in two guests sharing files, then restores the drive in a new session.
func TestProfileDriveSharing(t *testing.T) {
    const (
        path     = "C:\\PREFS.INI"
        original = "before"
        changed  = "after"
    )

    first := profileMachine(t)
    second := profileMachine(t)

    if err := first.Drive.installSystemFiles(); err != nil {
        t.Fatal(err)
    }

    for _, key := range []string{userProfilePath, systemProfilePath} {
        if _, ok := decodeProfile(first.Drive.files[key]); !ok {
            t.Fatalf("invalid boot profile %s", key)
        }
    }

    fonts, _ := first.loadProfile(userProfilePath)

    if string(fonts[profileName{"PM_SystemFonts", "Menus"}]) != "9.WarpSans\x00" {
        t.Fatal("configured menu font missing from OS2.INI")
    }

    second.Drive = first.Drive.processDrive()

    first.putText(prfTestPath, path, prfTestSlot)
    second.putText(prfTestPath, path, prfTestSlot)

    private := first.prfOpenProfile(params{pmAnchor, prfTestPath})
    alias := second.prfOpenProfile(params{pmAnchor, prfTestPath})

    if private == nullHandle || alias == nullHandle {
        t.Fatal("private profile open failed")
    }

    profiles := [][2]int{
        {private, alias},
        {hiniUserProfile, hiniUserProfile},
        {hiniSystemProfile, hiniSystemProfile},
    }

    for _, handles := range profiles {
        for _, text := range []string{original, changed} {
            first.putText(prfTestInput, text, prfTestSlot)

            write := params{handles[0], prfTestApp, prfTestKey, prfTestInput}
            read := params{handles[1], prfTestApp, prfTestKey, nullPointer, prfTestOutput, prfTestSlot}

            if first.prfWriteProfileString(write) != pmTrue ||
                second.prfQueryProfileString(read) != len(text) + singleUnit ||
                second.text(prfTestOutput) != text {
                t.Fatalf("stale profile value on handles %v", handles)
            }
        }
    }

    image, err := first.Drive.SnapshotVolume("C")

    if err != nil {
        t.Fatal(err)
    }

    restored := profileMachine(t)

    if err := restored.Drive.RestoreWorkspace(image); err != nil {
        t.Fatal(err)
    }

    for _, file := range []string{path, userProfilePath, systemProfilePath} {
        values, rc := restored.loadProfile(file)

        if rc != rcOK || string(values[profileName{"Editor", "Color"}]) != changed + "\x00" {
            t.Fatalf("profile %s did not survive the restart", file)
        }
    }
}
