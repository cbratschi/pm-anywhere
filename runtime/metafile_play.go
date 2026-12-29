package pm

import (
    "maps"

    "pmanywhere/internal/pmfont"
)

// PMF_* indexes in the array of LONGs passed to GpiPlayMetaFile. Omitted
// elements default to zero. Per-page selection is outside this single-page
// importer and reserved fields must remain zero.
const (
    pmfLoadType      = 1
    pmfLCIDs         = 3
    pmfReset         = 4
    pmfSuppress      = 5
    pmfColorTables   = 6
    pmfRealizable    = 7
    pmfDefaults      = 8
    pmfDeleteObjects = 9
    pmfPerPage       = 12

    metDefault        = 0 // Default value of every option.
    metNoChange       = 1 // LT_NOMODIFY, LC_NOLOAD, RES_NORESET, SUP_NOSUPPRESS and peers.
    metOriginalView   = 4 // LT_ORIGINALVIEW
    metLoadObjects    = 3 // LC_LOADDISC
    metReset          = 2 // RES_RESET
    metSuppress       = 2 // SUP_SUPPRESS
    metReplaceColors  = 3 // CTAB_REPLACE
    metReplacePalette = 4 // CTAB_REPLACEPALETTE
    metRealize        = 3 // CREA_DOREALIZE, last legacy 16-bit option.
    metLoadDefaults   = 3 // DDEF_LOADDISC
    metDeleteObjects  = 2 // DOBJ_DELETE
)

// metOptions stores all supported options. No address is retained after
// reading the guest array, which can overlap the description buffer.
type metOptions [pmfPerPage + 1]int

// readMetOptions validates the signed counts, reserved pointer and option
// values. The return code is a PM error or zero for a valid parameter list.
func (m *Machine) readMetOptions(p params, opts *metOptions) int {
    count, array := int(int32(p[2])), p[3]

    //IBM's GPI guide omits the descriptive record with a zero and NULL
    if count < 0 || count > len(opts) || int32(p[5]) < 0 || p[5] == 0 && p[6] != nullPointer {
        return pmerrInvLengthOrCount
    }

    if p[4] != nullPointer {
        return pmerrInvPlayOption
    }

    if p[5] != 0 && p[6] == nullPointer || count > 0 && !m.guestBuffer(array, count * dwordBytes, readAccess) {
        return pmerrParameterRange
    }

    var data [len(metOptions{}) * dwordBytes]byte

    if count != 0 && memRead(m.handle, uint64(array), &data[0], uintptr(count * dwordBytes)) != ucSuccess {
        return pmerrParameterRange
    }

    for i := range count {
        value := int(le.Uint32(data[i * dwordBytes:]))
        opts[i] = value

        if value == metDefault {
            continue
        }

        switch i {
            case pmfLoadType:
                if value == metNoChange || value == metOriginalView {
                    continue
                }

            case pmfLCIDs:
                if value == metNoChange || value == metLoadObjects {
                    continue
                }

            case pmfReset:
                if value == metNoChange || value == metReset {
                    continue
                }

            case pmfSuppress:
                if value == metNoChange || value == metSuppress {
                    continue
                }

            case pmfColorTables:
                if value == metNoChange || value == metReplaceColors || value == metReplacePalette {
                    continue
                }

            case pmfRealizable:
                if value >= metNoChange && value <= metRealize {
                    continue
                }

            case pmfDefaults:
                if value == metNoChange || value == metLoadDefaults {
                    continue
                }

            case pmfDeleteObjects:
                if value == metNoChange || value == metDeleteObjects {
                    continue
                }
        }

        return pmerrInvPlayOption
    }

    return 0
}

// gpiPlayMetaFile plays a validated one-page PM graphic. Decode the entire
// picture, check segment collisions and copy the description before changing
// the drawing state. No output can escape from a malformed trailing order.
func (m *Machine) gpiPlayMetaFile(p params) int {
    h, file := p[0], m.services.metafiles[p[1]]
    s := m.checkedSpace(h)

    if s == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if file == nil {
        return m.pmFailure(pmerrInvHMF)
    }

    if s.segments.open != nil {
        return m.pmFailure(pmerrInSegment)
    }

    var opts metOptions

    if code := m.readMetOptions(p, &opts); code != 0 {
        return m.pmFailure(code)
    }

    reset, suppress := opts[pmfReset] == metReset, opts[pmfSuppress] == metSuppress

    if reset && m.metafileOutput(h) != nil {
        return m.pmFailure(pmerrIncompatibleMet)
    }

    pic, ok := readMetPicture(file)

    if !ok {
        return m.pmFailure(pmerrInvMetafile)
    }

    out := metOrders{
        h:      h,
        model:  identityTransform,
        fonts:  make(map[int]pmfont.Face),
        direct: pic.colors.format == directRGB,
    }

    target := s

    if reset {
        deviceSize := m.sizes[m.drawingWindow(h)]

        if deviceSize[0] <= 0 || deviceSize[1] <= 0 {
            deviceSize = pair{deviceCaps[capWidth], deviceCaps[capHeight]}
        }

        target = defaultSpace(s.device, pic.size)
        target.options = s.options
        target.defaultView = pic.view

        target.setPage(pic.size, deviceSize, pic.units, longFormat)
    }

    if !suppress {
        if code := m.prepareMetOrders(target, &out, pic, opts); code != 0 {
            return m.pmFailure(code)
        }
    }

    if p[6] != nullPointer {
        n := min(int(int32(p[5])) - 1, len(pic.description))
        description := make([]byte, n + 1)

        copy(description, pic.description[:n])

        if !m.guestBuffer(p[6], len(description), writeAccess) ||
            memWrite(m.handle, uint64(p[6]), &description[0], uintptr(len(description))) != ucSuccess {
            return m.pmFailure(pmerrParameterRange)
        }
    }

    if reset {
        m.resetSpace(h, s, resetAll)

        *s = *target
    }

    if !suppress {
        m.installMetResources(h, s, pic, opts)

        if s.segments.mode & retainOnly != 0 {
            s.segments.picture = append(s.segments.picture, out.segments...)
            m.pictureBudget.orders += out.budget.orders
            m.pictureBudget.textBytes += out.budget.textBytes
        }

        if s.segments.mode & drawImmediate != 0 {
            for _, segment := range out.segments {
                if segment.enabled(segmentVisible) && segment.enabled(segmentChained) {
                    m.replaySegment(h, segment)
                }
            }
        }
    }

    return pmTrue
}

// prepareMetOrders resolves the viewing transform and logical fonts without
// changing the caller's resources. Under RES_RESET the new PS uses DM_DRAW.
func (m *Machine) prepareMetOrders(s *graphicsSpace, out *metOrders, pic *metPicture, opts metOptions) int {
    reset := opts[pmfReset] == metReset

    if !reset {
        if opts[pmfLoadType] == metOriginalView && pic.view != s.defaultView {
            inverse, ok := s.defaultView.inverse()

            if !ok {
                return pmerrIncompatibleMet
            }

            out.model = pic.view.then(inverse)
        }

        for key, face := range m.fonts {
            if key[0] == out.h {
                out.fonts[key[1]] = face
            }
        }
    }

    if opts[pmfLCIDs] == metLoadObjects {
        maps.Copy(out.fonts, pic.fonts)
    }

    if opts[pmfDefaults] == metLoadDefaults {
        out.cell = pic.cell
    }

    out.projection = out.model.then(s.defaultView).then(s.deviceTransform())
    out.recording = m.metafileOutput(out.h) != nil

    if !out.segmentsFrom(pic.stream) {
        return pmerrInvMetafile
    }

    if reset || s.segments.mode & retainOnly == 0 {
        return 0
    }

    ids := make(map[int]bool, len(s.segments.picture))

    for _, segment := range s.segments.picture {
        ids[segment.id] = true
    }

    for _, segment := range out.segments {
        if segment.id != unnamedSegment && ids[segment.id] {
            return pmerrDuplicateSegment
        }

        ids[segment.id] = true
    }

    if out.budget.orders > maxPictureOrders - m.pictureBudget.orders ||
        out.budget.textBytes > maxPictureText - m.pictureBudget.textBytes {
        return pmerrHeapExhausted
    }

    return 0
}

// installMetResources applies only the options that replace PS resources.
// Stored text already owns a resolved face when DOBJ_DELETE is requested.
func (m *Machine) installMetResources(h int, s *graphicsSpace, pic *metPicture, opts metOptions) {
    if opts[pmfLCIDs] == metLoadObjects {
        for id, face := range pic.fonts {
            key := pair{h, id}

            delete(s.bitmapIDs, id)

            if opts[pmfDeleteObjects] == metDeleteObjects {
                delete(m.fonts, key)
            } else {
                m.fonts[key] = face
            }
        }
    }

    if opts[pmfColorTables] == metReplacePalette &&
        pic.colors.format != directRGB && m.palettes[s.palette] != nil {
        m.palettes[s.palette] = pic.colors.entries
    } else if opts[pmfColorTables] == metReplaceColors || opts[pmfColorTables] == metReplacePalette {
        s.palette = nullHandle
        s.colors = pic.colors
        m.values[pair{h, psColorFormat}] = pic.colors.format
    }
}
