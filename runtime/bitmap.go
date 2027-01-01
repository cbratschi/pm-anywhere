package pm

import (
    "bytes"
    "image"
    "image/color"
    "image/draw"
    "slices"
    "time"

    "golang.org/x/image/bmp"
    xdraw "golang.org/x/image/draw"
)

// FileRequest returns "open" or "save" while WinFileDlg awaits an asynchronous
// host picker. An empty string means that no reply is expected.
func (m *Machine) FileRequest() string {
    return m.fileRequest
}

// ReplyFile resumes the original WinFileDlg with a virtual path or an empty
// string for Cancel. A stale response leaves the guest untouched.
func (m *Machine) ReplyFile(path string) error {
    if m.fileRequest == "" {
        return nil
    }

    m.fileRequest = ""
    m.fileReply = path

    return m.Run()
}

// pick keeps the guest's execution limit independent of time spent in a host picker.
func (m *Machine) pick(save bool) string {
    choose := m.Choose

    if save && m.ChooseSave != nil {
        choose = m.ChooseSave
    }

    if choose == nil {
        if !m.AsyncFiles || m.yieldUI == nil {
            return ""
        }

        m.fileRequest = "open"

        if save {
            m.fileRequest = "save"
        }

        if !m.yieldUI(nil) {
            panic(exited{})
        }

        path := m.fileReply
        m.fileReply = ""
        m.fileRequest = ""

        return path
    }

    start := time.Now()
    name := choose()
    m.deadline = m.deadline.Add(time.Since(start))

    return name
}

// bitmap creates an uncompressed GPI bitmap. When CBM_INIT is present,
// the transfer header describes the source pixels independently of the
// requested storage format. Invalid dimensions fail before allocating.
func (m *Machine) bitmap(header, pixels, info int) int {
    target, ok := m.bitmapScanFormat(header)

    if !ok || target.height < 1 || target.height > maxSurfaceAxis ||
        target.width * target.height > maxControlPixels ||
        !m.canStoreBitmap(target.width, target.height) {
        return 0
    }

    source := target

    if pixels != 0 {
        source, ok = m.bitmapScanFormat(info)

        if !ok || source.width != target.width || source.height != target.height ||
            source.stride * source.height > maxFile {
            return 0
        }
    }

    im := m.decodeScans(source, pixels, info)

    if source.depth != target.depth && target.depth <= 16 {
        im = convertBitmap(im, target)
    }

    id := m.next()
    m.bitmaps[id] = im
    m.bitmapDepths[id] = target.depth

    return id
}

// convertBitmap quantizes an initialized image into a lower depth using
// the same color rules as GpiQueryBitmapBits.
func convertBitmap(src image.Image, target scanFormat) image.Image {
    bounds := src.Bounds()

    if target.depth == 16 {
        dst := image.NewRGBA(bounds)

        for y := range target.height {
            for x := range target.width {
                rgb := packedRGB(src.At(x, y))
                pixel := color.RGBA{
                    R: expandFive(uint16(rgb >> 19)),
                    G: expandFive(uint16(rgb >> 11)),
                    B: expandFive(uint16(rgb >> 3)),
                    A: 255,
                }

                dst.SetRGBA(x, y, pixel)
            }
        }

        return dst
    }

    table, indexed := scanColors(src, target.depth)

    if indexed != nil {
        return indexed
    }

    palette := make(color.Palette, len(table))

    for i, rgb := range table {
        palette[i] = rasterColor(rgb)
    }

    dst := image.NewPaletted(bounds, palette)

    for y := range target.height {
        for x := range target.width {
            rgb := packedRGB(src.At(x, y))

            dst.SetColorIndex(x, y, byte(scanIndex(rgb, target.depth, table)))
        }
    }

    return dst
}

// bitmapDepth returns the guest's declared depth, including indexed
// formats whose host surface has been converted to writable RGBA pixels.
func (p *Presentation) bitmapDepth(handle int) int {
    if depth := p.bitmapDepths[handle]; depth != 0 {
        return depth
    }

    return 24
}

// canStoreBitmap limits aggregate decoded storage across all guest frames.
func (p *Presentation) canStoreBitmap(width, height int) bool {
    if width < 1 || height < 1 ||
        width > maxSurfaceAxis || height > maxSurfaceAxis ||
        len(p.bitmaps) >= maxBitmaps {
        return false
    }

    pixels := width * height

    for _, im := range p.bitmaps {
        s := im.Bounds().Size()
        pixels += s.X * s.Y
    }

    return pixels <= 8000000
}

// storeImage validates a BMP before decoding it, then assigns a GPI handle.
// Both the bitmap count and total decoded pixel count are bounded.
func (m *Machine) storeImage(raw []byte) int {
    indexed, bits, hasPalette := indexedResource(raw)
    compressed := len(raw) >= 38 && string(raw[:2]) == "BM" &&
        le.Uint32(raw[14:]) >= 24 && le.Uint16(raw[26:]) == 1 &&
        le.Uint16(raw[28:]) == 24 && le.Uint32(raw[30:]) == 4

    var width, height int

    if compressed {
        width, height = int(le.Uint32(raw[18:])), int(le.Uint32(raw[22:]))
    } else if hasPalette {
        width, height = indexed.width, indexed.height
    } else {
        cfg, err := bmp.DecodeConfig(bytes.NewReader(raw))

        if err != nil {
            return 0
        }

        width, height = cfg.Width, cfg.Height
    }

    if !m.canStoreBitmap(width, height) {
        return 0
    }

    var im image.Image

    if compressed {
        offset := int(le.Uint32(raw[10:]))

        if offset < 38 || offset > len(raw) || le.Uint32(raw[14:]) > uint32(offset - 14) {
            return 0
        }

        im = decodeRLE24(raw[offset:], width, height)
    } else if hasPalette {
        im = indexed.resourceScans(raw, bits)
    } else {
        im, _ = bmp.Decode(bytes.NewReader(raw))
    }

    if im == nil {
        return 0
    }

    id := m.next()
    m.bitmaps[id] = im

    if hasPalette {
        m.bitmapDepths[id] = indexed.depth
    } else if len(raw) >= 30 {
        m.bitmapDepths[id] = int(le.Uint16(raw[28:]))
    }

    return id
}

// treePlus, treeMinus, comboDown and checkBoxes name internal PM artwork.
// The guest receives separate handles for its copies of each system bitmap.
const (
    treePlus   = systemBitmapBase + sbmpTreePlus
    treeMinus  = systemBitmapBase + sbmpTreeMinus
    comboDown  = systemBitmapBase + sbmpComboDown
    comboCell  = 8 // SBMP_COMBODOWN cell width and height in logical pels.
    checkBoxes = systemBitmapBase + sbmpCheckBoxes
)

// treeBitmapSize includes the blank rows above the glyph and columns on its left.
const treeBitmapSize = 16

// treeFrame holds the four edges and horizontal stroke shared by the two
// monochrome tree bitmaps. Coordinates start at the lower left of the cell.
var treeFrame = [...]image.Rectangle{
    image.Rect(4, 0, 15, 1),
    image.Rect(4, 12, 15, 13),
    image.Rect(3, 1, 4, 12),
    image.Rect(15, 1, 16, 12),

    image.Rect(6, 6, 13, 7),
}

// treePlusStem is the only stroke that distinguishes the two signs.
var treePlusStem = image.Rect(9, 3, 10, 10)

// drawTreeBitmap paints a PM tree sign with the caller's foreground and
// background colors. It returns zero for an empty source or destination.
func (m *Machine) drawTreeBitmap(p params) int {
    if p[3] == 0 {
        return 0
    }

    source := image.Rect(0, 0, treeBitmapSize, treeBitmapSize)

    if p[2] != 0 {
        source = source.Intersect(m.gpiRect(p[2]))

        if source.Empty() {
            return 0
        }
    }

    var dest image.Rectangle

    if p[6] & dbmStretch != 0 {
        dest = m.gpiRect(p[3])

        if dest.Empty() || dest.Dx() > maxSurfaceAxis || dest.Dy() > maxSurfaceAxis {
            return 0
        }
    } else {
        origin := m.gpiPoint(p[3])
        dest = source.Sub(source.Min).Add(image.Pt(origin[0], origin[1]))
    }

    ink, paper := int(int32(p[4])), int(int32(p[5]))

    if p[6] & dbmInvert != 0 {
        //inverting the one-bit source exchanges its two logical colors
        ink, paper = paper, ink
    }

    //the blank part of the cell also covers lines drawn by the application
    m.paintDevice(p[0], dest, paper, false)

    for _, stroke := range treeFrame {
        m.paintTreeStroke(p[0], source, dest, stroke, ink)
    }

    if p[1] == treePlus {
        m.paintTreeStroke(p[0], source, dest, treePlusStem, ink)
    }

    return 1
}

// paintTreeStroke clips one stroke to the source bitmap and maps both edges
// to the destination before the presentation space applies its device clip.
func (m *Machine) paintTreeStroke(h int, source, dest, stroke image.Rectangle, ink int) {
    part := stroke.Intersect(source)

    if part.Empty() {
        return
    }

    part = part.Sub(source.Min)
    bounds := image.Rect(
        part.Min.X * dest.Dx() / source.Dx(),
        part.Min.Y * dest.Dy() / source.Dy(),
        part.Max.X * dest.Dx() / source.Dx(),
        part.Max.Y * dest.Dy() / source.Dy(),
    )

    m.paintDevice(h, bounds.Add(dest.Min), ink, false)
}

// drawComboDown retains the same vector triangle as a stock drop-down.
// A clipped bitmap keeps its full source bounds. DBM_INVERT complements
// only the source ink, preserving the transparent corners of the glyph.
func (m *Machine) drawComboDown(p params, target int) int {
    cell := image.Rect(0, 0, comboCell, comboCell)
    plan, ok := m.screenBitmapPlan(p, target, cell)

    if !ok {
        return pmFalse
    }

    if len(plan.parts) == 0 {
        return pmTrue
    }

    glyph := systemArrow(comboCell / 2, comboCell / 2, true, false, false)

    if p[6] & dbmInvert != 0 {
        glyph.RGB ^= rgbMask
    }

    //map the full triangle before intersecting with the visible portion
    bounds := plan.mapGlyph(glyph.visibleBounds())
    parts := markClips(plan.parts[:0], bounds, plan.parts)

    if len(parts) > maxWindowMarks - len(m.marks[target]) ||
        len(parts) > maxSessionMarks - m.markCount {
        return pmFalse
    }

    if plan.area.Size() != plan.dest.Size() {
        //keep the original sample phase when a crop cuts through a scan line
        var rows arrowMask

        for row := range rows {
            rows[row] = plan.mapGlyph(glyph.arrowBand(row)).Sub(bounds.Min)
        }

        glyph.arrowRows = &rows
    }

    glyph.X, glyph.Y = bounds.Min.X, bounds.Min.Y
    glyph.W, glyph.H = bounds.Dx(), bounds.Dy()

    for _, part := range parts {
        mark := glyph

        if part != bounds {
            mark.clip = part
        }

        m.marks[target] = append(m.marks[target], mark)

        m.markCount++
        m.paintSerial++
    }

    return pmTrue
}

// bitmapSampleEdge returns the first destination pel whose center samples
// the source at or beyond edge. Double the coordinates to keep half-pel
// ties exact. A crop can move the full glyph left or above the origin.
func bitmapSampleEdge(edge, source, dest int) int {
    if edge < 0 {
        return -((-edge * 2 * dest + source) / (2 * source))
    }

    return (edge * 2 * dest + source - 1) / (2 * source)
}

// mapGlyph projects logical glyph bounds through a WinDrawBitmap request.
// Source and destination use top-left pels. A partial source changes the
// destination origin, not the scale of the uncropped glyph.
func (plan screenBitmap) mapGlyph(r image.Rectangle) image.Rectangle {
    src, dst := plan.area.Size(), plan.dest.Size()
    r = r.Sub(plan.area.Min)

    return image.Rect(
        bitmapSampleEdge(r.Min.X, src.X, dst.X),
        bitmapSampleEdge(r.Min.Y, src.Y, dst.Y),
        bitmapSampleEdge(r.Max.X, src.X, dst.X),
        bitmapSampleEdge(r.Max.Y, src.Y, dst.Y),
    ).Add(plan.dest.Min)
}

// bitmapSource resolves retained pointer artwork when a memory bitmap
// becomes a pixel source. Compose onto a copy so transparent pels keep
// their backing color and a later transfer cannot alter the retained icon.
func (m *Machine) bitmapSource(id int) image.Image {
    base := m.bitmaps[id]
    plane, ok := m.planes[id]

    if !ok || base == nil {
        return base
    }

    art := m.Image.PointerIcon(plane)

    if art == nil {
        return base
    }

    bounds := base.Bounds()
    pixels := image.NewRGBA(bounds)

    draw.Draw(pixels, bounds, base, bounds.Min, draw.Src)
    xdraw.NearestNeighbor.Scale(pixels, bounds, art, art.Bounds(), draw.Over, nil)

    return pixels
}

// drawBitmap converts OS/2 bottom-left coordinates to host top-left pixels.
// Resolve the destination HWND independently of its borrowed PS, and
// scale the source only when the destination dimensions change.
func (m *Machine) drawBitmap(p params) int {
    target, bitmapID := m.drawingWindow(p[0]), p[1]

    if m.modal != nil && target != m.clientHWND && !m.isDescendant(target, m.clientHWND) {
        //a background worker can preview an effect on a disabled owner
        for owner := m.ModalOwner(); owner != nil; owner = owner.ModalOwner() {
            if target == owner.clientHWND || owner.isDescendant(target, owner.clientHWND) {
                active := m.Presentation
                m.Presentation = owner

                defer func() {
                    m.Presentation = active
                }()

                break
            }
        }
    }

    if _, original := m.bitmaps[bitmapID].(systemGlyph); original {
        //keep scalable artwork only until GPI writes to this copy
        bitmapID = m.services.bitmapCopies[bitmapID]
        p[1] = bitmapID
    }

    if bitmapID == treePlus || bitmapID == treeMinus {
        return m.drawTreeBitmap(p)
    }

    if bitmapID == comboDown {
        return m.drawComboDown(p, target)
    }

    im := m.bitmapSource(bitmapID)

    if im == nil || im.Bounds().Empty() {
        return pmFalse
    }

    if target != m.clientHWND || m.hasClientPanes() {
        return m.blitChild(p, im)
    }

    return m.blitClient(p, im)
}

// WinDrawBitmap flags describe the raster operation and the destination
// pointer layout. A POINTL is sufficient unless DBM_STRETCH is set.
const (
    dbmInvert  = 0x0001 // DBM_INVERT uses ROP_NOTSRCCOPY.
    dbmStretch = 0x0004 // DBM_STRETCH supplies a destination RECTL.
)

// screenBitmap keeps the original sampling rectangles beside the visible
// parts of one WinDrawBitmap operation. All three use top-left coordinates.
type screenBitmap struct {
    area  image.Rectangle
    dest  image.Rectangle
    parts []image.Rectangle
}

// screenBitmapPlan validates the optional bitmap subrectangle, decodes
// the target in device pels and applies the destination PS clip. A nil
// source pointer means the entire bitmap, regardless of the window class.
func (m *Machine) screenBitmapPlan(p params, target int, bounds image.Rectangle) (screenBitmap, bool) {
    var plan screenBitmap

    plan.area = bounds

    if p[2] != nullPointer {
        if !m.guestBuffer(p[2], rectBytes, readAccess) {
            return plan, false
        }

        crop := m.gpiRect(p[2])

        if crop.Empty() || !crop.In(bounds.Sub(bounds.Min)) {
            return plan, false
        }

        plan.area = bitmapRows(crop, bounds.Dy()).Add(bounds.Min)
    }

    var to image.Rectangle

    if p[6] & dbmStretch != 0 {
        if !m.guestBuffer(p[3], rectBytes, readAccess) {
            return plan, false
        }

        to = m.gpiRect(p[3])
    } else {
        if !m.guestBuffer(p[3], pointBytes, readAccess) {
            return plan, false
        }

        point := m.gpiPoint(p[3])
        to = plan.area.Sub(plan.area.Min).Add(image.Pt(point[0], point[1]))
    }

    if to.Empty() || to.Dx() > maxSurfaceAxis || to.Dy() > maxSurfaceAxis ||
        to.Dx() * to.Dy() > maxSurfacePixels {
        return plan, false
    }

    height := m.sizes[target][1]
    plan.dest = bitmapRows(to, height)
    plan.parts = m.transferAreas(p[0], to.Intersect(m.clientRect(target)))

    for i, r := range plan.parts {
        plan.parts[i] = bitmapRows(r, height)
    }

    return plan, true
}

// blitClient preserves the native size and stretch request for a direct
// client image. A partial repaint instead composes a new, bounded snapshot
// so a clip hole cannot erase the prior picture or mutate a published one.
func (m *Machine) blitClient(p params, src image.Image) int {
    plan, ok := m.screenBitmapPlan(p, m.clientHWND, src.Bounds())

    if !ok {
        return pmFalse
    }

    return m.composeClient(plan, src, p[6] & dbmStretch != 0)
}

// composeClient publishes the clipped bitmap or reset bands without
// modifying a previous host snapshot. The plan is in top-left pixels.
func (m *Machine) composeClient(plan screenBitmap, src image.Image, stretch bool) int {
    if len(plan.parts) == 0 {
        return pmTrue
    }

    var prior image.Rectangle

    if d := m.Drawing; d != nil && m.bandTarget == nullHandle {
        prior = image.Rect(d.X, d.Y, d.X + d.W, d.Y + d.H)
    }

    box := plan.dest

    if len(plan.parts) == 1 && plan.parts[0] == box && prior.In(box) {
        if plan.area != src.Bounds() {
            crop := image.NewRGBA(image.Rectangle{Max: plan.area.Size()})

            draw.Draw(crop, crop.Rect, src, plan.area.Min, draw.Src)

            src = crop
        }
    } else {
        box = regionBounds(plan.parts).Union(prior).Intersect(m.clientRect(m.clientHWND))

        if box.Empty() || box.Dx() > maxSurfaceAxis || box.Dy() > maxSurfaceAxis ||
            box.Dx() * box.Dy() > maxSurfacePixels {
            return pmFalse
        }

        canvas := image.NewRGBA(image.Rectangle{Max: box.Size()})

        if !prior.Empty() {
            old := m.Drawing.Image

            xdraw.NearestNeighbor.Scale(canvas, prior.Sub(box.Min), old, old.Bounds(), draw.Src, nil)
        }

        for _, part := range plan.parts {
            copyBitmapPart(canvas, plan.dest.Sub(box.Min), src, plan.area, part.Sub(box.Min))
        }

        src = canvas
    }

    m.setClientDrawing(&Drawing{
        Image:   src,
        X:       box.Min.X,
        Y:       box.Min.Y,
        W:       box.Dx(),
        H:       box.Dy(),
        Stretch: stretch,
    })

    return pmTrue
}

// windowPicture returns the bitmap plane that a device draws above
// ordinary GPI marks. A child stores a complete local plane even when
// its top-left position in the host client changes.
func (p *Presentation) windowPicture(window int) *Drawing {
    if window == p.clientHWND && p.bandTarget == nullHandle {
        return p.Drawing
    }

    if p.modal != nil {
        return p.modal.pictures[window]
    }

    if p.bandTarget == window {
        return p.DisplayDrawing()
    }

    return nil
}

// setClientDrawing replaces the full client image and detaches any retained
// child bitmap. Later moves of that child cannot reposition the new image.
func (p *Presentation) setClientDrawing(d *Drawing) {
    p.bandSurface, p.bandTarget = nil, 0
    p.Drawing = d
}

// childDrawingOrigin converts the child's PM origin to the top-left corner
// of its image in client pixels. Detached or cyclic chains keep their last
// position until the child belongs to this client again.
func (p *Presentation) childDrawingOrigin(target int, d *Drawing) (int, int) {
    x, y := 0, 0

    for range 64 {
        if target == 0 || p.destroying[target] {
            break
        }

        origin := p.origins[target]
        x += origin[0]
        y += origin[1]
        target = p.parents[target]

        if target == p.clientHWND {
            return x, p.sizes[target][1] - y - d.H
        }
    }

    return d.X, d.Y
}

// placeChildDrawings applies the last guest layout before a host sees an
// execution slice. A move can change an ancestor or the client height without
// repainting the image. Keep earlier snapshots and reuse both pixel buffers.
func (m *Machine) placeChildDrawings() {
    for p := m.Presentation; p != nil; p = p.ModalOwner() {
        if p.bandTarget == 0 || p.Drawing == nil {
            continue
        }

        current := p.Drawing
        x, y := p.childDrawingOrigin(p.bandTarget, current)

        if x == current.X && y == current.Y {
            continue
        }

        next := *current
        next.X, next.Y = x, y
        p.Drawing = &next

        p.paintSerial++

        if p.overlay.source != current {
            continue
        }

        p.overlay.source = &next

        if p.overlay.result != nil {
            marked := *p.overlay.result
            marked.X, marked.Y = x, y
            p.overlay.result = &marked
        }
    }
}

// bitmapRows maps a half-open PM device rectangle to the top-left image
// coordinates of the same pels. The conversion is its own inverse.
func bitmapRows(r image.Rectangle, height int) image.Rectangle {
    return image.Rectangle{
        Min: image.Pt(r.Min.X, height - r.Max.Y),
        Max: image.Pt(r.Max.X, height - r.Min.Y),
    }
}

// copyBitmapPart copies one visible part of a WinDrawBitmap request. The
// complete source and destination remain fixed across clip boundaries.
func copyBitmapPart(dst *image.RGBA, dest image.Rectangle, src image.Image, area, part image.Rectangle) {
    if dest.Size() == area.Size() {
        draw.Draw(dst, part, src, area.Min.Add(part.Min.Sub(dest.Min)), draw.Src)

        return
    }

    pixels := dst.SubImage(part).(*image.RGBA)

    xdraw.NearestNeighbor.Scale(pixels, dest, src, area, draw.Src, nil)
}

// blitChild composites button images, bitmap bands and DBM_STRETCH requests
// in a child PS.
// Source and destination rectangles have bottom-left origins. A retained
// surface remains valid after the guest deletes the source bitmap.
func (m *Machine) blitChild(p params, src image.Image) int {
    target := m.drawingWindow(p[0])
    extent := m.sizes[target]
    w, h := extent[0], extent[1]

    if w < 1 || h < 1 ||
        w > maxSurfaceAxis || h > maxSurfaceAxis ||
        w * h > maxControlPixels {
        return pmFalse
    }

    plan, ok := m.screenBitmapPlan(p, target, src.Bounds())

    if !ok {
        return pmFalse
    }

    if len(plan.parts) == 0 {
        return pmTrue
    }

    bounds := image.Rect(0, 0, w, h)
    area, dest, parts := plan.area, plan.dest, plan.parts

    if button := m.buttonPaint; button != nil && button.handle == target {
        //keep BN_PAINT fills and bitmap copies in the order the owner requested
        button.flush(m.marks[target])

        for _, part := range parts {
            copyBitmapPart(button.face, dest, src, area, part)
            button.recordCopy(part)
        }

        return pmTrue
    }

    //an ordinary child owns its retained pixels independently of the
    //document and the modal window's transparent bitmap planes
    if m.userButton(target) || m.paletteControl(target) || target == m.documentPane() ||
        !m.isDescendant(target, m.clientHWND) || m.modal == nil && !m.manualFrame {
        if !m.canPublishRaster(target, rasterPlan{images: parts}) {
            return pmFalse
        }

        for _, part := range parts {
            patch := image.NewRGBA(part)

            copyBitmapPart(patch, dest, src, area, part)
            m.appendImage(target, patch, false)
        }

        return pmTrue
    }

    return m.composeBand(target, bounds, plan, src)
}

// composeBand merges bitmap or reset spans into an image-backed child.
// A previously published surface is copied before accepting another band.
func (m *Machine) composeBand(target int, bounds image.Rectangle, plan screenBitmap, src image.Image) int {
    w, h := bounds.Dx(), bounds.Dy()

    if m.bandSurface == nil || m.bandSurface.Bounds() != bounds || m.bandTarget != target {
        prior := m.Drawing

        if m.modal != nil {
            prior = m.modal.pictures[target]

            if prior == nil && !m.modal.canRetain(w * h) {
                return pmFalse
            }
        } else if m.bandTarget != target {
            prior = nil
        }

        canvas := image.NewRGBA(bounds)

        if prior != nil && prior.Image.Bounds() == bounds {
            draw.Draw(canvas, bounds, prior.Image, image.Point{}, draw.Src)
        }

        m.bandSurface = canvas
        m.bandTarget = target
    }

    for _, part := range plan.parts {
        copyBitmapPart(m.bandSurface, plan.dest, src, plan.area, part)
    }

    picture := &Drawing{
        Image: m.bandSurface,
        W:     w,
        H:     h,
    }
    picture.X, picture.Y = m.childDrawingOrigin(target, picture)

    if m.modal == nil {
        m.Drawing = picture

        return pmTrue
    }

    if m.modal.pictures == nil {
        m.modal.pictures = make(map[int]*Drawing)
    }

    m.modal.pictures[target] = picture
    m.modal.picture = nil

    return pmTrue
}

// canRetain limits the combined memory of independent child bitmap planes.
func (d *modalDialog) canRetain(pixels int) bool {
    for _, prior := range d.pictures {
        pixels += prior.W * prior.H
    }

    return len(d.pictures) < maxPictures && pixels <= maxPicturePixels
}

// childPicture composites visible siblings over a transparent background.
// Both hosts reuse the same image until a guest bitmap changes. A single
// child is already immutable at the host boundary and needs no extra copy.
func (d *modalDialog) childPicture(size pair) *Drawing {
    if d.picture != nil || len(d.pictures) == 0 {
        return d.picture
    }

    var area image.Rectangle

    client := image.Rect(0, 0, size[0], size[1])
    handles := make([]int, 0, len(d.pictures))

    for handle, p := range d.pictures {
        r := image.Rect(p.X, p.Y, p.X + p.W, p.Y + p.H)

        if len(d.pictures) == 1 && r.In(client) {
            return p
        }

        area = area.Union(r.Intersect(client))
        handles = append(handles, handle)
    }

    if area.Empty() || area.Dx() > maxSurfaceAxis || area.Dy() > maxSurfaceAxis ||
        area.Dx() * area.Dy() > 8000000 {
        return nil
    }

    slices.Sort(handles)

    composite := image.NewRGBA(image.Rectangle{Max: area.Size()})

    for _, handle := range handles {
        p := d.pictures[handle]
        r := image.Rect(p.X, p.Y, p.X + p.W, p.Y + p.H).Sub(area.Min)

        draw.Draw(composite, r, p.Image, p.Image.Bounds().Min, draw.Over)
    }

    d.picture = &Drawing{
        Image: composite,
        X:     area.Min.X,
        Y:     area.Min.Y,
        W:     area.Dx(),
        H:     area.Dy(),
    }

    return d.picture
}

// decodeRLE24 decodes bottom-up OS/2 BCA_RLE24 packets into a bitmap of
// the validated dimensions. Malformed or incomplete streams return nil.
func decodeRLE24(data []byte, width, height int) image.Image {
    dst := image.NewRGBA(image.Rect(0, 0, width, height))
    x, y := 0, height - 1

    draw.Draw(dst, dst.Rect, image.Black, image.Point{}, draw.Src)

    for len(data) >= 2 {
        count := int(data[0])
        literal := count == 0

        if literal {
            code := data[1]
            data = data[2:]

            switch code {
                case 0:
                    x = 0

                    y--

                    continue

                case 1:
                    return dst

                case 2:
                    if len(data) < 2 {
                        return nil
                    }

                    x += int(data[0])
                    y -= int(data[1])
                    data = data[2:]

                    if x > width || y < 0 {
                        return nil
                    }

                    continue
            }

            count = int(code)
        } else {
            data = data[1:]
        }

        size := 3

        if literal {
            //absolute runs end on a word boundary
            size = count * 3 + count % 2
        }

        if len(data) < size || y < 0 || count > width - x {
            return nil
        }

        for i := range count {
            offset := 0

            if literal {
                offset = i * 3
            }

            bgr := data[offset:]

            dst.SetRGBA(x + i, y, color.RGBA{R: bgr[2], G: bgr[1], B: bgr[0], A: 255})
        }

        data = data[size:]
        x += count
    }

    return nil
}
