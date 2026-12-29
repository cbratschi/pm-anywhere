package pm

import (
    "slices"
    "strconv"
    "strings"

    "pmanywhere/internal/pmfont"
)

// FONTDLG and its embedded FATTRS use packed 32-bit OS/2 layouts. The size,
// byte offsets and field capacities are independent of host pointer width.
const (
    fontDialogBytes    = 168
    fontTitleOffset    = 12
    fontPreviewOffset  = 16
    fontProcOffset     = 24
    fontFamilyOffset   = 28
    fontPointsOffset   = 32
    fontFlagsOffset    = 36
    fontStateOffset    = 40
    fontStyleOffset    = 52
    fontResultOffset   = 72
    fontMetricsOffset  = 80
    fontAttrsOffset    = 96
    fontAttrsBytes     = 56
    fontNameOffset     = fontAttrsOffset + 2 * dwordBytes // Packed length and style, then lMatch.
    fontNameBytes      = 32
    fontCodePageOffset = fontNameOffset + fontNameBytes // Registry and code page follow szFacename.
    fontNominalOffset  = fontAttrsOffset + fontAttrsBytes
    fontWidthOffset    = fontNominalOffset + dwordBytes
    fontCapacityOffset = 164
)

// Screen font selection flags, dialog result codes and standard control IDs
// are defined by the OS/2 common dialog API.
const (
    fntsCenter              = 0x01
    fntsCustom              = 0x02
    fntsModeless            = 0x40
    fntsInitFromFAttrs      = 0x80
    fntsFixedWidthOnly      = 0x400
    fntsProportionalOnly    = 0x800
    fntfScreenFontSelected  = 4
    fntfPrinterFontSelected = 8
    fntsSuccessful          = 0
    fntsErrInvalidDialog    = 3
    fntsErrInvalidParm      = 5
    didName                 = 301
    didStyle                = 302
    didSize                 = 305
    didSample               = 306
    didUnderscore           = 308
    didStrikeout            = 309
    didNamePrefix           = 313
    didStylePrefix          = 314
    didSizePrefix           = 315
)

// The virtual screen uses 96 logical pixels per inch. The input range
// limits the em to two inches, independent of the current host scale.
const (
    pointsPerInch = 72
    maximumPoints = 2 * pointsPerInch
    normalPoints  = 9 // PM's default screen size.
    invalidPoints = 0
)

// fontPicker holds the caller's FONTDLG while the standard screen font
// dialog is open. Only its selected outline is loaded into the presentation.
type fontPicker struct {
    *Machine
    address  int
    families map[string][]pmfont.PickerFace
    current  string             // Family whose styles are currently displayed.
    selected *pmfont.PickerFace // Cached to avoid reopening a file on size changes.
}

// fontDialog runs the standard modal screen picker on the shared PM controls.
// A canceled dialog returns a handle but leaves the input font unchanged.
func (m *Machine) fontDialog(address int) int {
    const minCapacity = 2 // One CP850 character and the terminator.

    if address == nullPointer || m.word(address) < fontDialogBytes {
        return nullHandle
    }

    flags := m.word(address + fontFlagsOffset)
    capacity := m.word(address + fontCapacityOffset) & wordMask
    widthFlags := fntsFixedWidthOnly | fntsProportionalOnly

    if m.word(address + fontFamilyOffset) == nullPointer || capacity < minCapacity ||
        flags & widthFlags == widthFlags {
        m.words(address + fontResultOffset, nullHandle, fntsErrInvalidParm)

        return nullHandle
    }

    if m.yieldUI == nil || flags & (fntsModeless | fntsCustom) != 0 ||
        m.word(address + fontProcOffset) != nullPointer {
        m.words(address + fontResultOffset, nullHandle, fntsErrInvalidDialog)

        return nullHandle
    }

    picker := fontPicker{Machine: m, address: address}

    picker.create(flags)

    handle := m.clientHWND
    result := m.processDialog(handle, m.modal)

    m.words(address + fontResultOffset, result, fntsSuccessful)

    return handle
}

// create reads the requested family and style before installing the modal
// frame. The family buffer and FATTRS.szFacename can share the same address.
func (p *fontPicker) create(flags int) {
    const (
        width        = 454 // Logical PM pixels, wide enough for names and face variants.
        height       = 236
        margin       = 12
        familyWidth  = 198
        styleWidth   = 138
        sizeWidth    = width - 4 * margin - familyWidth - styleWidth
        styleX       = 2 * margin + familyWidth
        sizeX        = styleX + styleWidth + margin
        labelHeight  = 18
        labelY       = height - margin - labelHeight
        optionsY     = 148
        optionHeight = 22
        sampleY      = 48
        sampleHeight = optionsY - sampleY - margin
        buttonWidth  = 88
        buttonHeight = 26
        buttonY      = 10
        cancelX      = (width + margin) / 2
        okX          = width - cancelX - buttonWidth
    )

    title := p.text(p.word(p.address + fontTitleOffset))
    sample := p.text(p.word(p.address + fontPreviewOffset))

    if title == "" {
        title = p.dialogLabel("Font", "Schriftart")
    }

    if sample == "" {
        sample = "AaBbCc 123"
    }

    family := p.word(p.address + fontFamilyOffset)
    capacity := p.word(p.address + fontCapacityOffset) & wordMask
    name := p.textLimit(family, min(fontNameBytes, capacity))
    style := p.word(p.address + fontStyleOffset)
    points := p.word(p.address + fontPointsOffset) >> wordBits

    if flags & fntsInitFromFAttrs != 0 {
        font := p.fontAttributes(p.address + fontAttrsOffset, pmfont.Default.Size())
        name = font.Name
        style = p.word(p.address + fontAttrsOffset) >> wordBits

        if points == invalidPoints {
            points = (font.Size() * pointsPerInch + logicalDPI / 2) / logicalDPI
        }
    }

    if points <= invalidPoints || points > maximumPoints {
        points = normalPoints
    }

    families, initial := p.fontFamilies(name, flags)
    sizes := strings.Fields("6 7 8 9 10 11 12 14 16 18 20 22 24 28 32 36 48 72")

    p.startSystemDialog(title, width, height, didCancel, p.message)

    p.modal.font = p

    styleLabel := p.dialogLabel("Style", "Schriftschnitt")
    sizeLabel := p.dialogLabel("Size", "Grösse")
    underscore := p.dialogLabel("Underscore", "Unterstrichen")
    strikeout := p.dialogLabel("Strikeout", "Durchgestrichen")
    cancel := p.dialogLabel("~Cancel", "~Abbrechen")

    p.addSystemControl(didNamePrefix, wcStatic, ssText, "Name", margin, labelY, familyWidth, labelHeight)
    p.addSystemControl(didStylePrefix, wcStatic, ssText, styleLabel, styleX, labelY, styleWidth, labelHeight)
    p.addSystemControl(didSizePrefix, wcStatic, ssText, sizeLabel, sizeX, labelY, sizeWidth, labelHeight)
    p.combo(didName, margin, familyWidth, initial, families)
    p.combo(didStyle, styleX, styleWidth, "", nil)
    p.combo(didSize, sizeX, sizeWidth, strconv.Itoa(points), sizes)
    p.selectFamily(initial, style)

    underline := p.addSystemControl(
        didUnderscore,
        wcButton,
        bsAutoCheckbox,
        underscore,
        margin,
        optionsY,
        familyWidth,
        optionHeight,
    )
    strike := p.addSystemControl(
        didStrikeout,
        wcButton,
        bsAutoCheckbox,
        strikeout,
        styleX,
        optionsY,
        styleWidth,
        optionHeight,
    )

    if style & fattrSelUnderscore != 0 {
        p.checks[underline] = pmTrue
    }

    if style & fattrSelStrikeout != 0 {
        p.checks[strike] = pmTrue
    }

    p.addSystemControl(didSample, wcStatic, ssText, sample, margin, sampleY, width - 2 * margin, sampleHeight)
    p.addSystemControl(didOK, wcButton, bsDefault, "~OK", okX, buttonY, buttonWidth, buttonHeight)
    p.addSystemControl(didCancel, wcButton, bsPushButton, cancel, cancelX, buttonY, buttonWidth, buttonHeight)
    p.preview()
}

// fontFamilies filters the physical catalog by the requested pitch. Logical
// PM names select their resolved family without changing the guest's general
// font enumeration or making the local system catalog available to it.
func (p *fontPicker) fontFamilies(name string, flags int) ([]string, string) {
    var names []string
    var initial string

    p.families = make(map[string][]pmfont.PickerFace)

    for _, item := range pmfont.PickerFaces() {
        if flags & fntsFixedWidthOnly != 0 && !item.Fixed ||
            flags & fntsProportionalOnly != 0 && item.Fixed {
            continue
        }

        if len(p.families[item.Family]) == 0 {
            names = append(names, item.Family)
        }

        p.families[item.Family] = append(p.families[item.Family], item)

        if strings.EqualFold(item.Family, name) {
            initial = item.Family
        }
    }

    if initial == "" {
        face := logicalFace(name, pmfont.Default.Size())
        source := face.Metrics().Source

        for _, family := range names {
            if source == family || strings.HasPrefix(source, family + " ") && len(family) > len(initial) {
                initial = family
            }
        }
    }

    if initial == "" && len(names) != 0 {
        initial = names[0]
    }

    return names, initial
}

// selectFamily replaces the style list with the actual subfamilies in the
// selected font file. Prefer a regular cut over a light or condensed variant.
func (p *fontPicker) selectFamily(name string, flags int) {
    control := p.controls[p.child(didStyle)]
    entries := p.families[name]
    bold := flags & fattrSelBold != 0
    italic := flags & fattrSelItalic != 0

    p.current = name
    control.items = nil
    control.handles = make([]int, len(entries))
    control.selection = litNone

    if len(entries) == 0 {
        p.titles[control.Handle] = ""

        return
    }

    for index, item := range entries {
        control.items = append(control.items, item.Style)

        if item.Bold == bold && item.Italic == italic &&
            (control.selection == litNone || item.Style == "Regular") {
            control.selection = index
        }
    }

    if control.selection == litNone {
        control.selection = max(0, slices.Index(control.items, "Regular"))
    }

    p.titles[control.Handle] = control.items[control.selection]
}

// addSystemControl installs a child using the same coordinates and PM
// identifiers as a dialog resource and returns its session-local HWND.
func (p *Presentation) addSystemControl(
    id, class, style int,
    label string,
    x, y, w, h int,
) int {
    if class != wcStatic {
        style |= wsTabStop
    }

    handle := p.next()
    p.parents[handle] = p.clientHWND

    if class == wcListBox {
        h = p.listBoxHeight(handle, style, h)
    }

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

    p.children[pair{p.clientHWND, id}] = handle
    p.origins[handle] = pair{x, y}
    p.sizes[handle] = pair{w, h}
    p.titles[handle] = label
    p.dialogItems = append(p.dialogItems, item)

    //like a DLGTEMPLATE, a stock dialog declares each child behind the previous one
    p.stackWindow(handle, hwndBottom)
    p.registerControl(item, p.clientHWND)

    return handle
}

// combo adds a selection list. Only the point size accepts typed numbers.
func (p *fontPicker) combo(id, x, width int, text string, choices []string) {
    const (
        y            = 182 // Logical baseline of the combo boxes above the option row.
        height       = 22
        pointDigits  = 3 // Maximum accepted point size is 144.
        defaultLimit = 0 // Use the standard PM text capacity.
    )

    style, limit := cbsDropdownList, defaultLimit

    if id == didSize {
        style, limit = cbsDropdown, pointDigits
    }

    handle := p.addSystemControl(id, wcComboBox, style, text, x, y, width, height)
    c := p.controls[handle]
    c.selection = slices.Index(choices, text)
    c.items = choices
    c.handles = make([]int, len(choices))
    c.limit = limit
}

// child returns a picker control handle by its standard dialog ID.
func (p *fontPicker) child(id int) int {
    return p.children[pair{p.clientHWND, id}]
}

// preview measures the same physical outline that DID_OK returns to the
// caller. Reuse the loaded file when changing size or decoration only.
func (p *fontPicker) preview() (int, int) {
    const noStyle = 0 // No selectable FATTRS style for an invalid sample.

    name := p.titles[p.child(didName)]
    sample := pair{p.child(didSample), defaultSetID}
    face := p.fonts[sample]

    if name != p.current {
        p.selectFamily(name, p.styleFlags(face))
    }

    points, err := strconv.Atoi(p.titles[p.child(didSize)])
    index := p.controls[p.child(didStyle)].selection
    variants := p.families[name]

    p.Disabled[p.child(didOK)] = true

    if err != nil || points <= invalidPoints || points > maximumPoints ||
        index < 0 || index >= len(variants) {
        return invalidPoints, noStyle
    }

    selected := &variants[index]
    em := (points * logicalDPI + pointsPerInch / 2) / pointsPerInch

    if selected != p.selected {
        var ok bool

        face, ok = selected.Face(em)

        if !ok {
            return invalidPoints, noStyle
        }

        p.selected = selected
    }

    face.Em = em
    face.Underscore = p.checks[p.child(didUnderscore)] != pmFalse
    p.fonts[sample] = face
    p.Disabled[p.child(didOK)] = false

    return points, p.styleFlags(face)
}

// styleFlags combines the physical cut and the two independent PM decorations.
func (p *fontPicker) styleFlags(face pmfont.Face) int {
    var style int

    if face.Bold {
        style |= fattrSelBold
    }

    if face.Italic {
        style |= fattrSelItalic
    }

    if face.Underscore {
        style |= fattrSelUnderscore
    }

    if p.checks[p.child(didStrikeout)] != pmFalse {
        style |= fattrSelStrikeout
    }

    return style
}

// drawFontSample centers the physical face inside a recessed white field.
// Decorations follow the displayed baseline. Oversized text stays within
// the preview while the returned FATTRS retains the requested point size.
func (p *Presentation) drawFontSample(
    v *ClientView,
    item dialogItem,
    text string,
    face pmfont.Face,
    x, y int,
) {
    const (
        padding     = 5 // Keep glyphs clear of the recess, in logical pixels.
        paper       = 0xffffff
        ink         = 0x000000
        minSampleEm = 6 // Smallest logical character box in the PM renderer.
    )

    v.fillControl(x, y, item.W, item.H, paper)
    v.controlEdge(x, y, item.W, item.H, scrollShadow, scrollHighlight)

    width, height := item.W - 2 * padding, item.H - 2 * padding
    metrics := face.Metrics()

    if metrics.Height() > height {
        face.Em = max(minSampleEm, face.Size() * height / metrics.Height())
        metrics = face.Metrics()
    }

    length := min(width, metrics.Width(text))
    left := x + (item.W - length) / 2
    top := y + (item.H - metrics.Height()) / 2
    baseline := top + metrics.Ascent
    thickness := metrics.UnderlineSize()

    v.Runs = append(v.Runs, TextRun{
        Window:    item.Handle,
        X:         left,
        Y:         top,
        Text:      text,
        Color:     clrBlack,
        Font:      face,
        clipWidth: width,
    })

    if face.Underscore {
        v.fillControl(left, baseline + metrics.Underline(), length, thickness, ink)
    }

    if p.checks[p.children[pair{p.clientHWND, didStrikeout}]] != pmFalse {
        v.fillControl(left, baseline - metrics.XHeight / 2, length, thickness, ink)
    }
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
                case didOK:
                    points, style := p.preview()

                    if points == invalidPoints {
                        return
                    }

                    p.commit(points, style)

                    p.modal.result = didOK
                    p.modal.done = true

                case didCancel:
                    p.modal.done = true
            }
    }
}

// commit writes the packed FONTDLG output, including a reusable FATTRS
// match number. The caller owns the family buffer and its byte limit.
func (p *fontPicker) commit(points, style int) {
    const (
        normalWeight   = 5   // FWEIGHT_NORMAL
        boldWeight     = 7   // FWEIGHT_BOLD
        normalWidth    = 5   // FWIDTH_NORMAL
        fontCodePage   = 850 // OS/2 multilingual screen code page.
        fontTypeAndUse = 0   // FATTRS.fsType and fsFontUse have no extra flags.
        decipoints     = 10  // FONTDLG.sNominalPointSize uses tenths of a point.
    )

    b := p.address
    face := p.fonts[pair{p.child(didSample), defaultSetID}]
    metrics := face.Metrics()
    weight := normalWeight

    if face.Bold {
        weight = boldWeight
    }

    p.words(b + fontPointsOffset, points << wordBits)
    p.words(
        b + fontStateOffset,
        p.word(b + fontStateOffset) &^ fntfPrinterFontSelected | fntfScreenFontSelected,
    )
    p.words(b + fontStyleOffset, style)
    p.words(b + fontMetricsOffset, face.Size(), metrics.XHeight, max(0, metrics.Height() - face.Size()))
    p.words(b + fontAttrsOffset, fontAttrsBytes | style << wordBits, p.matchedFonts.match(face))
    p.putText(b + fontNameOffset, face.Name, fontNameBytes)
    p.words(
        b + fontCodePageOffset,
        fontCodePage << wordBits,
        metrics.Height(),
        metrics.Average,
        fontTypeAndUse,
    )
    p.words(
        b + fontNominalOffset,
        points * decipoints | weight << wordBits,
        p.word(b + fontWidthOffset) &^ wordMask | normalWidth,
    )
    p.putText(p.word(b + fontFamilyOffset), face.Name, p.word(b + fontCapacityOffset) & wordMask)
}
