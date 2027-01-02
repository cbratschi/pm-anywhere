package pm

import (
    "bytes"
    "cmp"
    "maps"
    "math"
    "slices"
    "strconv"
    "strings"
)

// The binary OS/2 INI database uses absolute little-endian file offsets.
// Both record types start with the next link. Each span descriptor holds
// two copies of a USHORT byte count followed by a ULONG file offset.
// See https://old-file-viewer.bobpritchett.com/docs/os2-ini-format.
const (
    iniSignature  = 0xffffffff
    iniEnd        = 0          // A null link terminates either chain.
    iniFirst      = dwordBytes // First application in the header, first key in an application.
    iniSize       = iniFirst + dwordBytes
    iniHeader     = 20
    iniAppName    = 12
    iniAppRecord  = 20
    iniKeyName    = 8
    iniKeyValue   = 16
    iniKeyRecord  = 24
    iniSpanOffset = 2 * wordBytes
    iniMaxBytes   = maxProfileStorage + maxProfileEntries * (iniAppRecord + iniKeyRecord + 2 * singleUnit) + iniHeader
)

// defaultUserProfile seeds the desktop fonts and control panel from the
// same settings as WinQuerySysValue. See IBM GG24-4201, section 4.3.4,
// and the Warp PM Programming Reference, volume 2, appendix G.
func defaultUserProfile() profileValues {
    const (
        fonts   = "PM_SystemFonts"
        panel   = "PM_ControlPanel"
        regular = "9.WarpSans\x00" // 12 pels at the guest's logical 96 dpi.
        caption = "9.WarpSans Bold\x00"
    )

    values := profileValues{
        {workplaceLocations, desktopObjectID}: le.AppendUint32(nil, desktopObjectHandle),
        {fonts, "DefaultFont"}:                []byte(regular),
        {fonts, "IconText"}:                   []byte(regular),
        {fonts, "Menus"}:                      []byte(regular),
        {fonts, "WindowText"}:                 []byte(regular),
        {fonts, "WindowTitles"}:               []byte(caption),
    }

    for key, index := range map[string]int{
        "Beep":             svAlarm,
        "CursorBlinkRate":  svCursorRate,
        "DoubleClickSpeed": svDblClkTime,
        "cxDoubleClick":    svCxDblClk,
        "cyDoubleClick":    svCyDblClk,
        "cxMotionStart":    svCxMotion,
        "cyMotionStart":    svCyMotion,
    } {
        values[profileName{panel, key}] = []byte(strconv.Itoa(pmDefaults[index]) + "\x00")
    }

    return values
}

// defaultSystemProfile seeds logical spooler settings from the INISYS.RC
// example in IBM GG24-4201, figure 67. Port records describe configuration
// only. No host device, print queue or driver is installed.
func defaultSystemProfile() profileValues {
    const (
        spooler  = "PM_SPOOLER"
        port     = "PM_SPOOLER_PORT"
        parallel = ";\x00"             // Default parallel port with no extra parameters.
        serial   = "9600;0;8;1;1;\x00" // Baud, parity, data bits, stop bits and handshake.
    )

    return profileValues{
        {spooler, "DIR"}:   []byte("C:\\SPOOL;\x00"),
        {spooler, "SPOOL"}: []byte("1;\x00"),
        {port, "LPT1"}:     []byte(parallel),
        {port, "LPT2"}:     []byte(parallel),
        {port, "LPT3"}:     []byte(parallel),
        {port, "COM1"}:     []byte(serial),
        {port, "COM2"}:     []byte(serial),
        {port, "COM3"}:     []byte(serial),
        {port, "COM4"}:     []byte(serial),
    }
}

// bootProfile constructs immutable startup file contents from project
// defaults. Invalid built-in definitions are programming errors.
func bootProfile(values profileValues) string {
    data, ok := encodeProfile(values)

    if !ok {
        panic("invalid built-in OS/2 profile")
    }

    return string(data)
}

// profileReader tracks occupied bytes across the two linked lists. Reject
// cycles, aliasing, and overlapping payloads before allowing any update.
type profileReader struct {
    data []byte
    used []bool
}

// take claims a nonoverlapping region of the profile. An invalid offset
// includes a negative int after converting an out-of-range unsigned link.
func (r *profileReader) take(offset, size int) ([]byte, bool) {
    if offset < iniHeader || offset > len(r.data) - size {
        return nil, false
    }

    for i := offset; i < offset + size; i++ {
        if r.used[i] {
            return nil, false
        }

        r.used[i] = true
    }

    return r.data[offset : offset + size], true
}

// span reads an opaque byte sequence with duplicated size fields.
func (r *profileReader) span(field []byte) ([]byte, bool) {
    size := le.Uint16(field)

    if size != le.Uint16(field[wordBytes:]) {
        return nil, false
    }

    return r.take(int(le.Uint32(field[iniSpanOffset:])), int(size))
}

// name preserves case and the original guest encoding without the final NUL.
func (r *profileReader) name(field []byte) (string, bool) {
    data, ok := r.span(field)

    if !ok || len(data) <= singleUnit || bytes.IndexByte(data, stringTerminator) != len(data) - singleUnit {
        return "", false
    }

    return string(data[:len(data) - singleUnit]), true
}

// decodeProfile validates both record chains. Payloads refer to the source
// until a write replaces the entire file. Guest code receives a copy.
func decodeProfile(data []byte) (profileValues, bool) {
    if len(data) < iniHeader || len(data) > iniMaxBytes ||
        le.Uint32(data) != iniSignature || int(le.Uint32(data[iniSize:])) != len(data) {
        return nil, false
    }

    r := profileReader{data: data, used: make([]bool, len(data))}
    values := make(profileValues)
    seen := make(map[string]bool)
    remaining := maxProfileStorage

    for app := int(le.Uint32(data[iniFirst:])); app != iniEnd; {
        record, ok := r.take(app, iniAppRecord)

        if !ok || len(seen) >= maxProfileEntries {
            return nil, false
        }

        name, ok := r.name(record[iniAppName:])

        if !ok || seen[name] {
            return nil, false
        }

        seen[name] = true
        app = int(le.Uint32(record))
        key := int(le.Uint32(record[iniFirst:]))

        if key == iniEnd {
            //preserve empty application records during unrelated writes
            values[profileName{app: name}] = nil
            remaining -= len(name)
        }

        for key != iniEnd {
            pair, ok := r.take(key, iniKeyRecord)

            if !ok || len(values) >= maxProfileEntries {
                return nil, false
            }

            item, valid := r.name(pair[iniKeyName:])
            value, ok := r.span(pair[iniKeyValue:])
            entry := profileName{app: name, key: item}
            _, exists := values[entry]

            if !valid || !ok || exists {
                return nil, false
            }

            remaining -= len(name) + len(item) + len(value)
            values[entry] = value
            key = int(le.Uint32(pair))
        }
    }

    return values, remaining >= 0 && len(values) <= maxProfileEntries
}

// putProfileSpan records a byte span in the header of an application or key.
func putProfileSpan(field []byte, start, size int) {
    le.PutUint16(field, uint16(size))
    le.PutUint16(field[wordBytes:], uint16(size))
    le.PutUint32(field[iniSpanOffset:], uint32(start))
}

// encodeProfile packs the database in stable application and key order.
// Name lengths include the NUL. Values can contain arbitrary binary bytes.
func encodeProfile(values profileValues) ([]byte, bool) {
    if len(values) > maxProfileEntries {
        return nil, false
    }

    entries := slices.SortedFunc(maps.Keys(values), func(a, b profileName) int {
        return cmp.Or(cmp.Compare(a.app, b.app), cmp.Compare(a.key, b.key))
    })
    data := make([]byte, iniHeader)
    last := ""
    appLink, keyLink := iniFirst, iniEnd
    remaining := maxProfileStorage

    le.PutUint32(data, iniSignature)

    for _, entry := range entries {
        value := values[entry]
        remaining -= len(entry.app) + len(entry.key) + len(value)

        if remaining < 0 || entry.app == "" || strings.IndexByte(entry.app, stringTerminator) >= 0 ||
            strings.IndexByte(entry.key, stringTerminator) >= 0 || len(entry.app) >= math.MaxUint16 ||
            len(entry.key) >= math.MaxUint16 || len(value) > math.MaxUint16 {
            return nil, false
        }

        if entry.app != last {
            app := len(data)

            le.PutUint32(data[appLink:], uint32(app))

            data = append(data, make([]byte, iniAppRecord)...)

            putProfileSpan(data[app + iniAppName:], len(data), len(entry.app) + singleUnit)

            data = append(data, entry.app...)
            data = append(data, stringTerminator)
            last = entry.app
            appLink, keyLink = app, app + iniFirst
        }

        if entry.key == "" {
            continue
        }

        pair := len(data)

        le.PutUint32(data[keyLink:], uint32(pair))

        data = append(data, make([]byte, iniKeyRecord)...)

        putProfileSpan(data[pair + iniKeyName:], len(data), len(entry.key) + singleUnit)

        data = append(data, entry.key...)
        data = append(data, stringTerminator)

        putProfileSpan(data[pair + iniKeyValue:], len(data), len(value))

        data = append(data, value...)
        keyLink = pair
    }

    le.PutUint32(data[iniSize:], uint32(len(data)))

    return data, true
}

// HasProfileValue checks a virtual C: profile for a nonempty value under
// the named key in any application section. A missing, unreadable or
// malformed profile supplies no evidence. No profile handle is opened.
func (d *Drive) HasProfileValue(path, key string) bool {
    name := d.VolumeFile(path)

    if name == "" || key == "" || d.fileSize(name) > iniMaxBytes {
        return false
    }

    data, err := d.CopyFile(name)

    if err != nil {
        return false
    }

    values, valid := decodeProfile(data)

    if !valid {
        return false
    }

    for field, value := range values {
        if field.key == key && len(value) > 0 {
            return true
        }
    }

    return false
}

// loadProfile reads the current guest bytes on each request so another
// process sharing the virtual drive can update an already-open profile.
func (m *Machine) loadProfile(path string) (profileValues, int) {
    if m.Drive == nil || m.Drive.dirs[path] {
        return nil, pmerrOpeningINIFile
    }

    data, found := m.Drive.files[path]

    if !found {
        return make(profileValues), rcOK
    }

    if m.Drive.fileSize(path) > iniMaxBytes {
        return nil, pmerrOpeningINIFile
    }

    values, ok := decodeProfile(data)

    if !ok {
        return nil, pmerrOpeningINIFile
    }

    return values, rcOK
}

// saveProfile prepares a complete replacement before updating the guest
// file. Existing attributes and creation times survive a profile write.
func (m *Machine) saveProfile(path string, values profileValues) int {
    d := m.Drive

    if d == nil || !d.writableFile(path) || d.metadata[path].attributes & fileReadOnly != 0 {
        return pmerrOpeningINIFile
    }

    for f := range d.openFiles() {
        if f.key == path {
            return pmerrOpeningINIFile
        }
    }

    data, ok := encodeProfile(values)

    if !ok || !d.fits(path, len(data)) {
        return pmerrMemoryAlloc
    }

    if !d.dirs[parentDir(path)] {
        if path != m.process.profiles.profilePath(hiniUserProfile) &&
            path != m.process.profiles.profilePath(hiniSystemProfile) {
            return pmerrOpeningINIFile
        }

        if _, err := d.Put(path, data); err != nil {
            return pmerrOpeningINIFile
        }

        return rcOK
    }

    if _, found := d.files[path]; !found {
        d.metadata[path] = newFileMetadata(fileArchived)
    }

    d.dropBacking(path)

    d.files[path] = data

    d.touchFile(path, true)

    return rcOK
}
