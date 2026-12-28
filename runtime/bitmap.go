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
    core := len(raw) >= 26 && string(raw[:2]) == "BM" && le.Uint32(raw[14:]) == 12 && le.Uint16(raw[24:]) == 4

    compressed := len(raw) >= 38 && string(raw[:2]) == "BM" &&
        le.Uint32(raw[14:]) >= 24 && le.Uint16(raw[26:]) == 1 &&
        le.Uint16(raw[28:]) == 24 && le.Uint32(raw[30:]) == 4

    var width, height int

    if compressed {
        width, height = int(le.Uint32(raw[18:])), int(le.Uint32(raw[22:]))
    } else if len(raw) >= 78 && string(raw[:2]) == "BM" &&
        le.Uint32(raw[14:]) == 64 && le.Uint16(raw[28:]) == 4 {
        core = true
        width, height = int(le.Uint32(raw[18:])), int(le.Uint32(raw[22:]))
    } else if core {
        width, height = int(le.Uint16(raw[18:])), int(le.Uint16(raw[20:]))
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
    } else if core {
        im = resourceBitmap(raw)
    } else {
        im, _ = bmp.Decode(bytes.NewReader(raw))
    }

    if im == nil {
        return 0
    }

    id := m.next()
    m.bitmaps[id] = im

    if core {
        m.bitmapDepths[id] = 4
    } else if len(raw) >= 30 {
        m.bitmapDepths[id] = int(le.Uint16(raw[28:]))
    }

    return id
}

// treePlus, treeMinus, comboDown and checkBoxes name the PM system bitmaps outside
// the guest resource range. The combo glyph is centered in an eight-pixel cell.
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

// drawTreeBitmap paints a PM tree sign with the caller's foreground and
// background colors. It returns zero for an empty source or destination.
func (m *Machine) drawTreeBitmap(p params) int {
    if p[3] == 0 {
        return 0
    }

    const (
        invert  = 1
        stretch = 4
    )

    source := image.Rect(0, 0, treeBitmapSize, treeBitmapSize)

    if p[2] != 0 {
        source = source.Intersect(m.gpiRect(p[2]))

        if source.Empty() {
            return 0
        }
    }

    var dest image.Rectangle

    if p[6] & stretch != 0 {
        dest = m.gpiRect(p[3])

        if dest.Empty() || dest.Dx() > maxSurfaceAxis || dest.Dy() > maxSurfaceAxis {
            return 0
        }
    } else {
        origin := m.gpiPoint(p[3])
        dest = source.Sub(source.Min).Add(image.Pt(origin[0], origin[1]))
    }

    ink, paper := int(int32(p[4])), int(int32(p[5]))

    if p[6] & invert != 0 {
        ink, paper = paper, ink
    }

    //the blank part of the cell also covers lines drawn by the application
    m.paintDevice(p[0], dest, paper, false)

    for _, stroke := range treeFrame {
        m.paintTreeStroke(p[0], source, dest, stroke, ink)
    }

    if p[1] == treePlus {
        m.paintTreeStroke(p[0], source, dest, image.Rect(9, 3, 10, 10), ink)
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

// drawComboDown retains the system bitmap as the same triangle used by PM
// dropdown lists and scrollbars. Only a clipped glyph needs rasterization
// at the guest resolution before it can enter the display list.
func (m *Machine) drawComboDown(target, dest int) {
    size := m.sizes[target]
    point := m.gpiPoint(dest)
    center := image.Pt(point[0] + comboCell / 2, point[1] + comboCell / 2)
    glyph := systemArrow(center.X, size[1] - center.Y, true, false, false)
    area := image.Rect(glyph.X, glyph.Y, glyph.X + glyph.W, glyph.Y + glyph.H)
    client := image.Rect(0, 0, size[0], size[1])

    if !area.In(client) {
        clip := area.Intersect(client)

        if !clip.Empty() {
            rect := image.Rect(clip.Min.X, size[1] - clip.Max.Y, clip.Max.X, size[1] - clip.Min.Y)
            pixels := m.windowPixels(target, rect)
            path := controlPath{rgb: glyph.RGB, points: glyph.Triangle()}

            path.paint(pixels, logicalDPI)
            m.retainPixels(target, rect, pixels)
        }

        return
    }

    if len(m.marks[target]) < maxWindowMarks && m.markCount < maxSessionMarks {
        m.marks[target] = append(m.marks[target], glyph)

        m.markCount++
        m.paintSerial++
    }
}

// drawBitmap converts OS/2 bottom-left coordinates to host top-left pixels.
// The desktop scales the source only when the destination size changes.
func (m *Machine) drawBitmap(p params) int {
    target, bitmapID, sourceRect, dest, flags := p[0], p[1], p[2], p[3], p[6]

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

    if bitmapID == treePlus || bitmapID == treeMinus {
        return m.drawTreeBitmap(p)
    }

    if bitmapID == comboDown && dest != nullPointer {
        m.drawComboDown(target, dest)

        return pmTrue
    }

    im := m.bitmaps[bitmapID]

    if im == nil {
        return 0
    }

    if target != m.clientHWND && (m.paletteControl(target) ||
        (m.modal != nil || m.manualFrame && sourceRect != nullPointer) && m.isDescendant(target, m.clientHWND)) {
        return m.blitChild(p, im)
    }

    if target == m.clientHWND {
        signed := func(ptr int) int { return int(int32(m.word(ptr))) }
        x, y := signed(dest), signed(dest + 4)
        s := im.Bounds().Size()
        w, h := s.X, s.Y

        if flags & 4 != 0 {
            w = signed(dest + 8) - x
            h = signed(dest + 12) - y
        }

        check(
            w > 0 && h > 0 &&
                w <= maxSurfaceAxis && h <= maxSurfaceAxis &&
                w * h <= maxSurfacePixels,
            "invalid bitmap destination",
        )
        check(sourceRect == 0, "source clipping is not implemented")

        m.setClientDrawing(&Drawing{
            Image:   im,
            X:       x,
            Y:       m.sizes[m.clientHWND][1] - y - h,
            W:       w,
            H:       h,
            Stretch: flags & 4 != 0,
        })
    }

    return 1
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

// blitChild composites bitmap bands and DBM_STRETCH requests in a child PS.
// Source and destination rectangles have bottom-left origins. A retained
// surface remains valid after the guest deletes the source bitmap.
func (m *Machine) blitChild(p params, src image.Image) int {
    target := p[0]
    extent := m.sizes[target]
    w, h := extent[0], extent[1]

    if w < 1 || h < 1 ||
        w > maxSurfaceAxis || h > maxSurfaceAxis ||
        w * h > maxControlPixels || p[3] == 0 {
        return 0
    }

    area := src.Bounds()

    if p[2] != 0 {
        r := m.gpiRect(p[2])

        if r.Empty() {
            return 0
        }

        area = image.Rect(
            area.Min.X + r.Min.X,
            area.Max.Y - r.Max.Y,
            area.Min.X + r.Max.X,
            area.Max.Y - r.Min.Y,
        )
    }

    point := m.gpiPoint(p[3])
    dest := image.Rect(point[0], h - point[1] - area.Dy(), point[0] + area.Dx(), h - point[1])

    if p[6] & 4 != 0 {
        r := m.gpiRect(p[3])

        if r.Empty() || r.Dx() > maxSurfaceAxis || r.Dy() > maxSurfaceAxis {
            return 0
        }

        dest = image.Rect(r.Min.X, h - r.Max.Y, r.Max.X, h - r.Min.Y)
    }

    bounds := image.Rect(0, 0, w, h)

    if dest.Intersect(bounds).Empty() {
        return 1
    }

    if m.paletteControl(target) || target == m.documentPane() {
        if !area.In(src.Bounds()) {
            return pmFalse
        }

        //an auxiliary control must never replace the document's bitmap bands
        patch := image.NewRGBA(dest.Intersect(bounds))

        xdraw.NearestNeighbor.Scale(patch, dest, src, area, draw.Src, nil)
        m.retainImage(target, patch)

        return pmTrue
    }

    if m.bandSurface == nil || m.bandSurface.Bounds() != bounds || m.bandTarget != target {
        prior := m.Drawing

        if m.modal != nil {
            prior = m.modal.pictures[target]

            if prior == nil && !m.modal.canRetain(w * h) {
                return 0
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

    if dest.Size() == area.Size() {
        draw.Draw(m.bandSurface, dest, src, area.Min, draw.Src)
    } else {
        if !area.In(src.Bounds()) {
            return 0
        }

        xdraw.NearestNeighbor.Scale(m.bandSurface, dest, src, area, draw.Src, nil)
    }

    picture := &Drawing{
        Image: m.bandSurface,
        W:     w,
        H:     h,
    }
    picture.X, picture.Y = m.childDrawingOrigin(target, picture)

    if m.modal == nil {
        m.Drawing = picture

        return 1
    }

    if m.modal.pictures == nil {
        m.modal.pictures = make(map[int]*Drawing)
    }

    m.modal.pictures[target] = picture
    m.modal.picture = nil

    return 1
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
