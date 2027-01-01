package pm

import (
    "strings"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"

    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/os2text"
)

// pathEncoding converts between Unicode storage keys and OS/2 filenames.
// A code page may contain a lowercase letter without its Unicode uppercase
// form. Keep the byte spelling that resolves to the very same key.
type pathEncoding struct {
    table  *charmap.Charmap
    folded map[rune]rune
}

// pathPages contains the two prepared OEM encodings. The host filesystem
// and other guests do not change when one process switches code pages.
var pathPages = map[int]pathEncoding{
    guestCodePage: newPathEncoding(os2text.Page850),
    pcCodePage:    newPathEncoding(charmap.CodePage437),
}

// newPathEncoding indexes reversible case mappings absent from the native
// encoder. For example, CP437 contains small pi but no capital pi.
func newPathEncoding(table *charmap.Charmap) pathEncoding {
    folded := make(map[rune]rune)

    for i := 0; i <= byteMask; i++ {
        r := table.DecodeByte(byte(i))
        key := drivequota.PathKey(string(r))
        upper, size := utf8.DecodeRuneInString(key)

        if _, present := table.EncodeRune(upper); !present && size == len(key) {
            folded[upper] = r
        }
    }

    return pathEncoding{table: table, folded: folded}
}

// spelling returns a byte-addressable spelling of a canonical path.
// A name with no exact representation stays on the volume, outside the
// process view. Never substitute a question mark, which is a wildcard.
func (c pathEncoding) spelling(name string) (string, bool) {
    remap := false

    for _, r := range name {
        if r < utf8.RuneSelf {
            continue
        }

        if _, ok := c.table.EncodeRune(r); !ok {
            if _, found := c.folded[r]; !found {
                return "", false
            }

            remap = true
        }
    }

    if remap {
        name = strings.Map(c.foldRune, name)
    }

    return name, true
}

// foldRune restores a representable letter only for a missing uppercase form.
func (c pathEncoding) foldRune(r rune) rune {
    if lower, ok := c.folded[r]; ok {
        return lower
    }

    return r
}

// encode returns the exact guest bytes without the terminating NUL.
func (c pathEncoding) encode(name string) ([]byte, bool) {
    text, ok := c.spelling(name)

    if !ok {
        return nil, false
    }

    encoded, err := c.table.NewEncoder().Bytes([]byte(text))

    return encoded, err == nil
}

// guestPathFits validates program paths before the first process starts.
// Unlike data files, these paths must also fit the initial CP850 PIB.
func guestPathFits(name string) bool {
    _, err := os2text.Page850.NewEncoder().String(name)

    return err == nil
}

// fileEncoding selects the DOS filename encoding independently of the
// PM message queue, keyboard and VIO display.
func (m *Machine) fileEncoding() pathEncoding {
    return pathPages[m.processCodePage()]
}

// pathText reads a bounded ASCIIZ path with the process code page.
func (m *Machine) pathText(address int) string {
    return m.pathTextLimit(address, maxGuestText)
}

// pathTextLimit preserves the capacity of inline fields such as szFullFile.
func (m *Machine) pathTextLimit(address, limit int) string {
    return m.fileEncoding().decode(m.stringBytes(address, limit))
}

// decode reads a counted guest file name in the active DOS encoding.
func (c pathEncoding) decode(data []byte) string {
    text, _ := c.table.NewDecoder().Bytes(data)

    return string(text)
}

// selectablePath checks that WinFileDlg can return the canonical name.
func (m *Machine) selectablePath(name string) bool {
    _, ok := m.fileEncoding().spelling(name)

    return ok
}

// GuestDocuments returns the virtual paths available to a guest picker.
// The host continues to use Documents for Unicode imports and exports.
func (m *Machine) GuestDocuments() []string {
    names := m.Documents()
    result := names[:0]

    for _, name := range names {
        if m.selectablePath(name) {
            result = append(result, name)
        }
    }

    return result
}

// writePath writes a complete ASCIIZ filename. Return the encoded byte
// count without its terminator, even for a short destination. A conversion
// error or a short destination leaves the caller's buffer untouched.
func (m *Machine) writePath(address, capacity int, name string) (int, int) {
    encoded, ok := m.fileEncoding().encode(name)

    if !ok {
        return 0, rcInvalidName
    }

    if len(encoded) >= capacity {
        return len(encoded), rcBufferOverflow
    }

    m.write(address, append(encoded, stringTerminator))

    return len(encoded), rcOK
}
