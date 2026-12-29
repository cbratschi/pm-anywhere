package pm

import (
    "bytes"
    "maps"

    "golang.org/x/text/collate"
    "golang.org/x/text/language"
)

// compareStrings translates the requested single-byte code page and country
// before returning one of the OS/2 WCS values.
func (m *Machine) compareStrings(p params) int {
    if p[3] == 0 || p[4] == 0 || p[5] != 0 {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    cp := p[1]

    if cp == 0 {
        cp = 850
    }

    table := singleBytePages[cp]
    locale := makeGuestLocale(countryLocales[p[2]])

    if table == nil || countryLocales[p[2]] == "" {
        return 0
    }

    left, right := m.text(p[3]), m.text(p[4])

    if cp != 850 {
        first, _ := singleBytePages[850].NewEncoder().Bytes([]byte(left))
        second, _ := singleBytePages[850].NewEncoder().Bytes([]byte(right))
        left, _ = table.NewDecoder().String(string(first))
        right, _ = table.NewDecoder().String(string(second))
    }

    if m.windows.collation == nil || m.windows.country != locale.country {
        tag := language.English

        if locale.german {
            tag = language.German
        }

        m.windows.collation = collate.New(tag)
        m.windows.country = locale.country
    }

    switch m.windows.collation.CompareString(left, right) {
        case -1:
            return 2

        case 1:
            return 3
    }

    return 1
}

// loadMessage reads a length-prefixed RT_MESSAGE entry from the selected
// executable or one of its prelinked guest DLLs. Malformed tables fail locally.
func (m *Machine) loadMessage(p params) int {
    if p[4] == 0 || int32(p[3]) <= 0 || m.Image == nil {
        return 0
    }

    image := m.Image

    if p[1] > 1 {
        if p[1] - 2 >= len(image.libraries) {
            return 0
        }

        image = image.libraries[p[1] - 2].image
    }

    data := image.Resource(rtMessage, p[2] / 16 + 1)

    if len(data) < 2 {
        return 0
    }

    data = data[2:]

    for index := 0; index <= p[2] % 16; index++ {
        if len(data) == 0 || int(data[0]) + 1 > len(data) {
            return 0
        }

        size := int(data[0])

        if index == p[2] % 16 {
            text := bytes.TrimRight(data[1:1 + size], "\x00")

            return m.putText(p[4], decode(text), p[3])
        }

        data = data[1 + size:]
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
