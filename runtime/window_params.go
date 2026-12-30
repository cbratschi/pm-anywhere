package pm

import (
    "bytes"
    "maps"

    "golang.org/x/text/collate"
    "golang.org/x/text/language"
)

// PMWIN.H comparison results and WinCompareStrings default selectors.
const (
    wcsError = 0 // WCS_ERROR
    wcsEQ    = 1 // WCS_EQ
    wcsLT    = 2 // WCS_LT
    wcsGT    = 3 // WCS_GT

    currentPMCodePage = 0 // Use the caller's active PM code page.
    defaultPMCountry  = 0 // Select the virtual system's country.
)

// pmCollation selects the WinCompareStrings ordering for a supported
// country. List insertion uses the same collator with the system default.
func (m *Machine) pmCollation(country int) *collate.Collator {
    if m.windows.collation != nil && m.windows.country == country {
        return m.windows.collation
    }

    name := m.countryName(country)

    if name == "" {
        return nil
    }

    tag := language.English

    if makeGuestLocale(name).german {
        tag = language.German
    }

    m.windows.collation = collate.New(tag)
    m.windows.country = country

    return m.windows.collation
}

// pmStringAt reads a bounded, terminated PM string in the supplied code page.
// Neither malformed memory nor an unterminated buffer can produce a partial key.
func (m *Machine) pmStringAt(address, codePage int) (string, bool) {
    raw, terminated, ok := m.unicodeUnits(address, maxGuestText + singleUnit, singleUnit)

    if !ok || !terminated {
        return "", false
    }

    return dialogCaption(raw[:len(raw) - singleUnit], codePage), true
}

// compareStrings translates both strings in the requested code page and
// returns the OS/2 WCS result for the requested country's collating order.
func (m *Machine) compareStrings(p params) int {
    if p[3] == nullPointer || p[4] == nullPointer || p[5] != unusedParam {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    cp := p[1]

    if cp == currentPMCodePage {
        cp = m.queueEncoding()
    }

    order := m.pmCollation(p[2])

    if singleBytePages[cp] == nil || order == nil {
        return wcsError
    }

    left, leftOK := m.pmStringAt(p[3], cp)
    right, rightOK := m.pmStringAt(p[4], cp)

    if !leftOK || !rightOK {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    result := order.CompareString(left, right)

    switch {
        case result < 0:
            return wcsLT

        case result > 0:
            return wcsGT
    }

    return wcsEQ
}

// loadTextResource reads the RT_STRING and RT_MESSAGE bundles described
// by DosGetResource. Each bundle starts with a code page and contains
// length-prefixed strings. Truncated data cannot reach the caller's buffer.
func (m *Machine) loadTextResource(p params, kind int) int {
    const (
        bundle      = 16 // IBM Control Program reference, DosGetResource.
        firstBundle = 1
        lengthBytes = 1 // UCHAR preceding each string.
        terminator  = 1 // Space for the trailing NUL in the output buffer.
    )

    module := m.dialogModule(p[1])
    id, size, out := p[2], p[3], p[4]

    if out == nullPointer || int32(size) <= 0 || id < 0 {
        return 0
    }

    if module == nil {
        return m.pmFailure(pmerrResourceNotFound)
    }

    data := module.Resource(kind, id / bundle + firstBundle)

    if len(data) < wordBytes {
        return m.pmFailure(pmerrResourceNotFound)
    }

    data = data[wordBytes:]

    for index := 0; index <= id % bundle; index++ {
        if len(data) < lengthBytes || int(data[0]) > len(data) - lengthBytes {
            return m.pmFailure(pmerrResourceNotFound)
        }

        next := lengthBytes + int(data[0])

        if index == id % bundle {
            text := bytes.TrimRight(data[lengthBytes:next], "\x00")

            if !m.guestBuffer(out, min(size, len(text) + terminator), writeAccess) {
                return 0
            }

            return m.putText(out, decode(text), size)
        }

        data = data[next:]
    }

    return 0
}

// systemColor resolves guest overrides without changing the host theme or
// any other virtual desktop. Ordinary GPI colors retain their standard values.
func (p *Presentation) systemColor(index int) int {
    if rgb, found := p.windows.colors[index]; found {
        return rgb
    }

    return pmColor(index)
}

// setSystemColors validates the entire indexed or consecutive RGB table
// before announcing a change to the guest's top-level windows.
func (m *Machine) setSystemColors(p params) int {
    if p[0] != 1 || p[1] &^ 5 != 0 || p[4] > 82 || p[4] != 0 && p[5] == 0 ||
        p[2] == 1 && p[4] % 2 != 0 || p[2] != 1 && p[2] != 2 && p[4] != 0 {
        return 0
    }

    colors := make(map[int]int)

    if p[1] & 1 == 0 {
        maps.Copy(colors, m.windows.colors)
    }

    index := int(int32(p[3]))

    for i := 0; i < p[4]; i++ {
        if p[2] == 1 {
            index = int(int32(m.word(p[5] + 4 * i)))

            i++
        }

        if index < -50 || index > -10 {
            return 0
        }

        colors[index] = m.word(p[5] + 4 * i) & rgbMask

        index++
    }

    m.windows.colors = colors

    m.broadcast(params{1, 0x2b})

    return 1
}

// ppForegroundColor and related PM presentation parameters apply to a
// window and its descendants until a more local setting replaces them.
const (
    ppForegroundColor        = 1  // PP_FOREGROUNDCOLOR, a packed LONG RGB.
    ppForegroundColorIndex   = 2  // PP_FOREGROUNDCOLORINDEX
    ppBackgroundColor        = 3  // PP_BACKGROUNDCOLOR, a packed LONG RGB.
    ppBackgroundColorIndex   = 4  // PP_BACKGROUNDCOLORINDEX
    ppFontNameSize           = 15 // PP_FONTNAMESIZE
    ppButtonBackgroundColor  = 58 // PP_BUTTONBACKGROUNDCOLOR
    ppButtonBorderLightColor = 59 // PP_BUTTONBORDERLIGHTCOLOR
    ppButtonBorderDarkColor  = 60 // PP_BUTTONBORDERDARKCOLOR
)

// buttonParameterColor looks up an RGB button parameter. A local general background
// also takes precedence over the dedicated color inherited from the owner.
func (p *Presentation) buttonParameterColor(hwnd, parameter, fallback int) int {
    for depth := 0; hwnd != nullHandle && depth < maxWindowDepth; depth++ {
        if data := p.windows.parameters[pair{hwnd, parameter}]; len(data) == dwordBytes {
            return int(le.Uint32(data)) & rgbMask
        }

        if parameter == ppButtonBackgroundColor {
            if rgb, ok := p.localColor(hwnd, ppBackgroundColor, ppBackgroundColorIndex); ok {
                return rgb
            }
        }

        hwnd = p.parents[hwnd]
    }

    return fallback
}

// localColor resolves a single window's packed RGB or signed system index.
func (p *Presentation) localColor(hwnd, direct, indexed int) (int, bool) {
    if data := p.windows.parameters[pair{hwnd, direct}]; len(data) == dwordBytes {
        return int(le.Uint32(data)) & rgbMask, true
    }

    if data := p.windows.parameters[pair{hwnd, indexed}]; len(data) == dwordBytes {
        return p.systemColor(int(int32(le.Uint32(data)))), true
    }

    return 0, false
}

// presentationColor looks up a color pair in WinQueryPresParam order.
// A local index beats an inherited RGB. An explicit black is a valid value.
func (p *Presentation) presentationColor(hwnd, direct, indexed int) (int, bool) {
    for depth := 0; hwnd != nullHandle && depth < maxWindowDepth; depth++ {
        if rgb, ok := p.localColor(hwnd, direct, indexed); ok {
            return rgb, true
        }

        hwnd = p.parents[hwnd]
    }

    return 0, false
}

// winQueryPresParam retrieves the first matching presentation parameter with optional
// inheritance.
func (m *Machine) winQueryPresParam(p params) int {
    return m.queryParameter(p)
}

// Bound both resource and API presentation parameters in the same window table.
const (
    maxParameterBytes = page // Limit a single caller-supplied value to one guest page.
    maxParameters     = 2048 // Bound the number of retained window and parameter pairs.
)

// acceptsParameter checks the byte count and remaining window table capacity.
func (p *Presentation) acceptsParameter(key pair, size int) bool {
    values := p.windows.parameters

    return size > 0 && size <= maxParameterBytes &&
        (len(values) < maxParameters || values[key] != nil)
}

// storeParameter retains validated, immutable bytes and updates the window
// font. Only API changes after creation need to notify a window procedure.
func (p *Presentation) storeParameter(key pair, data []byte) {
    values := p.windows.parameters

    if values == nil {
        values = make(map[pair][]byte)
        p.windows.parameters = values
    }

    values[key] = data

    if key[1] == ppFontNameSize {
        p.setWindowFont(key[0], decode(bytes.TrimRight(data, "\x00")))
    }
}

// winSetPresParam updates a binary parameter and notifies the owner of changes.
func (m *Machine) winSetPresParam(p params) int {
    key := pair{p[0], p[1]}

    if p[3] == nullPointer || !m.acceptsParameter(key, p[2]) {
        return pmFalse
    }

    data := m.read(p[3], p[2])

    if bytes.Equal(m.windows.parameters[key], data) {
        return pmTrue
    }

    m.storeParameter(key, data)
    m.notifyParameter(p[0], p[1])

    return pmTrue
}

// winRemovePresParam removes a local override and notifies the window procedure.
func (m *Machine) winRemovePresParam(p params) int {
    key := pair{p[0], p[1]}
    values := m.windows.parameters

    _, font := m.fonts[pair{p[0], defaultSetID}]

    if values[key] == nil && !(p[1] == ppFontNameSize && font) {
        return pmFalse
    }

    delete(values, key)

    if p[1] == ppFontNameSize {
        delete(m.fonts, pair{p[0], defaultSetID})
    }

    m.notifyParameter(p[0], p[1])

    return pmTrue
}

// notifyParameter queues a presentation change only for a live window with space in
// its message queue.
func (m *Machine) notifyParameter(hwnd, id int) {
    if c := m.controls[hwnd]; c.ownerList() && m.procs[hwnd] == nullPointer {
        m.measureListItem(c, litNone)
    }

    if m.procs[hwnd] != nullPointer && !m.destroying[hwnd] && len(m.queue) < maxQueuedMessages {
        m.post(event{hwnd, wmPresParamChanged, id, 0})
    }
}

// queryParameter tries both requested IDs at each ancestor. QPF_NOINHERIT
// restricts the search to one window. Color indices can be returned as RGB.
func (m *Machine) queryParameter(p params) int {
    for hwnd, depth := p[0], 0; hwnd != 0 && depth < 64; hwnd, depth = m.parents[hwnd], depth + 1 {
        for i, id := range p[1:3] {
            data := m.windows.parameters[pair{hwnd, id}]

            if data == nil || id == 0 {
                continue
            }

            if p[3] != 0 {
                m.words(p[3], id)
            }

            if p[4] == 0 || p[5] == 0 {
                return len(data)
            }

            if len(data) == 4 && p[6] & (2 << i) != 0 {
                rgb := m.systemColor(int(int32(le.Uint32(data))))
                data = make([]byte, 4)

                le.PutUint32(data, uint32(rgb))
            }

            count := min(len(data), p[4])

            m.write(p[5], data[:count])

            return count
        }

        if p[6] & 1 != 0 {
            break
        }
    }

    if p[1] == 15 || p[2] == 15 {
        return m.queryWindowFont(p)
    }

    return 0
}
