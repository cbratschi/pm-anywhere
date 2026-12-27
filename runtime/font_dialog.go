package pm

import (
    "slices"
    "strconv"
    "strings"

    "pmanywhere/internal/pmfont"
)

// fontPicker holds the caller's FONTDLG address while the standard screen
// font dialog is open. The guest may alias pszFamilyname with FATTRS.szFacename.
type fontPicker struct {
    *Machine
    address int
}

// fontDialog runs the standard modal screen picker on the shared PM controls.
// A canceled dialog returns a handle but leaves the input font unchanged.
func (m *Machine) fontDialog(address int) int {
    if address == 0 || m.word(address) < 168 {
        return 0
    }

    flags := m.word(address + 36)
    capacity := m.word(address + 164) & wordMask

    if m.word(address + 28) == 0 || capacity < 2 || flags & 0xc00 == 0xc00 {
        m.words(address + 72, 0, 5)

        return 0
    }

    if m.yieldUI == nil || flags & 0x42 != 0 || m.word(address + 24) != 0 {
        m.words(address + 72, 0, 3)

        return 0
    }

    m.pushFrame()

    picker := fontPicker{Machine: m, address: address}
    m.modal = &modalDialog{result: 2, system: picker.message}

    picker.create(flags)

    handle := m.clientHWND
    result := m.processDialog(handle, m.modal)

    m.words(address + 72, result, 0)

    return handle
}

// create selects the initial screen family, size and emphasis and lays out
// the standard DID_NAME, DID_STYLE, DID_SIZE and sample controls.
func (p *fontPicker) create(flags int) {
    title := p.text(p.word(p.address + 12))
    sample := p.text(p.word(p.address + 16))

    if title == "" {
        title = "Font"
    }

    if sample == "" {
        sample = "AaBbCc 123"
    }

    for _, h := range []int{p.frameHWND, p.clientHWND} {
        p.titles[h] = title
        p.sizes[h] = pair{416, 204}
    }

    p.parents[p.frameHWND] = 1
    p.parents[p.clientHWND] = p.frameHWND

    name := p.textLimit(p.word(p.address + 28), min(32, p.word(p.address + 164) & wordMask))
    style := p.word(p.address + 52)
    points := p.word(p.address + 32) >> 16

    if flags & 0x80 != 0 {
        font := p.fontAttributes(p.address + 96, 12)
        name = font.Name
        style = p.word(p.address + 96) >> 16

        if points == 0 {
            points = (font.Size() * 72 + 48) / 96
        }
    }

    if points < 1 || points > 144 {
        points = 9
    }

    families := fontFamilies(name, flags)
    styles := []string{"Regular", "Italic", "Bold", "Bold Italic"}
    sizes := strings.Fields("6 7 8 9 10 11 12 14 16 18 20 22 24 28 32 36 48 72")
    selected := style & fattrSelItalic | (style & fattrSelBold) >> 4

    p.addSystemControl(313, 5, 0, "Name", 12, 174, 178, 18)
    p.addSystemControl(314, 5, 0, "Style", 204, 174, 116, 18)
    p.addSystemControl(315, 5, 0, "Size", 334, 174, 70, 18)
    p.combo(301, 12, 178, families[0], families)
    p.combo(302, 204, 116, styles[selected], styles)
    p.combo(305, 334, 70, strconv.Itoa(points), sizes)

    underline := p.addSystemControl(308, 3, 2, "Underscore", 12, 116, 152, 22)
    strike := p.addSystemControl(309, 3, 2, "Strikeout", 204, 116, 152, 22)
    p.checks[underline] = style >> 1 & 1
    p.checks[strike] = style >> 4 & 1

    p.addSystemControl(306, 5, 0, sample, 12, 48, 392, 58)
    p.addSystemControl(1, 3, 0x400, "~OK", 114, 10, 88, 26)
    p.addSystemControl(2, 3, 0, "~Cancel", 214, 10, 88, 26)
    p.preview()
}

// fontFamilies keeps an existing logical face first and applies the fixed
// or proportional width filter to both that face and the screen catalog.
func fontFamilies(name string, flags int) []string {
    var choices []string

    for _, f := range append([]pmfont.Face{logicalFace(name, 12)}, screenFonts()...) {
        if f.Name == "" || flags & 0x400 != 0 && !f.Mono ||
            flags & 0x800 != 0 && f.Mono || slices.Contains(choices, f.Name) {
            continue
        }

        choices = append(choices, f.Name)
    }

    return choices
}

// addSystemControl installs a child using the same coordinates and PM
// identifiers as a dialog resource and returns its session-local HWND.
func (p *Presentation) addSystemControl(
    id, class, style int,
    label string,
    x, y, w, h int,
) int {
    handle := p.next()
    item := dialogItem{
        ID:     id,
        Class:  class,
        Handle: handle,
        Style:  wsVisible | style,
        X:      x,
        Y:      y,
        W:      w,
        H:      h,
    }

    p.parents[handle] = p.clientHWND
    p.children[pair{p.clientHWND, id}] = handle
    p.origins[handle] = pair{x, y}
    p.sizes[handle] = pair{w, h}
    p.titles[handle] = label
    p.dialogItems = append(p.dialogItems, item)

    return handle
}

// combo adds a selection list. Only the point size accepts typed numbers.
func (p *fontPicker) combo(id, x, width int, text string, choices []string) {
    style, limit := 0, 0

    if id == 305 {
        style, limit = 1, 3
    }

    handle := p.addSystemControl(id, 2, style, text, x, 150, width, 22)
    p.controls[handle] = &standardControl{
        dialogItem: p.dialogItems[len(p.dialogItems) - 1],
        owner:      p.clientHWND,
        selection:  slices.Index(choices, text),
        items:      choices,
        handles:    make([]int, len(choices)),
        limit:      limit,
    }
}

// child returns a picker control handle by its standard dialog ID.
func (p *fontPicker) child(id int) int {
    return p.children[pair{p.clientHWND, id}]
}

// preview updates the sample and returns the point size and selection flags.
// Invalid input disables the default button until the user corrects it.
func (p *fontPicker) preview() (int, int) {
    points, err := strconv.Atoi(p.titles[p.child(305)])

    if err != nil || points < 1 || points > 144 {
        p.Disabled[p.child(1)] = true

        return 0, 0
    }

    p.Disabled[p.child(1)] = false

    index := p.controls[p.child(302)].selection
    style := index & 1 | (index & 2) << 4 | p.checks[p.child(308)] << 1 | p.checks[p.child(309)] << 4
    face := logicalFace(p.titles[p.child(301)], (points * 96 + 36) / 72)
    face.Bold = style & fattrSelBold != 0
    face.Italic = style & fattrSelItalic != 0
    face.Underscore = style & fattrSelUnderscore != 0
    p.fonts[pair{p.child(306), 0}] = face

    return points, style
}

// message handles field changes and dismissal without calling a guest
// procedure. Only DID_OK commits the selected font and its screen metrics.
func (p *fontPicker) message(msg event) {
    switch msg[1] {
        case wmControl:
            p.preview()

        case closeMsg:
            p.modal.done = true

        case command:
            switch msg[2] & wordMask {
                case 1:
                    points, style := p.preview()

                    if points == 0 {
                        return
                    }

                    p.commit(points, style)

                    p.modal.result = 1
                    p.modal.done = true

                case 2:
                    p.modal.done = true
            }
    }
}

// commit writes the packed FONTDLG output, including a reusable FATTRS
// match number. The caller owns the family buffer and its byte limit.
func (p *fontPicker) commit(points, style int) {
    b := p.address
    face := p.fonts[pair{p.child(306), 0}]
    metrics := face.Metrics()
    weight := 5

    if face.Bold {
        weight = 7
    }

    p.words(b + 32, points << 16)
    p.words(b + 40, p.word(b + 40) &^ 8 | 4)
    p.words(b + 52, style)
    p.words(b + 80, face.Size(), metrics.XHeight, max(0, metrics.Height() - face.Size()))
    p.words(b + 96, 56 | style << 16, p.matchedFonts.match(face))
    p.putText(b + 104, face.Name, 32)
    p.words(b + 136, 850 << 16, metrics.Height(), metrics.Average, 0)
    p.words(b + 152, points * 10 | weight << 16, p.word(b + 156) & 0xffff0000 | 5)
    p.putText(p.word(b + 28), face.Name, p.word(b + 164) & wordMask)
}
