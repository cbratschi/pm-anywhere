package pm

import "bytes"

// ScreenFonts extracts the four WarpSans bitmap resources from an OS/2
// DSPRES.DLL. A resource-only LX has no program stack and may use zero object
// bases. Decode only its referenced pages, without loading code or fixups.
// The result order is regular 96/120 dpi and bold 96/120 dpi.
func ScreenFonts(data []byte) (fonts [4][]byte, err error) {
    defer fault(&err)

    check(len(data) >= 64 && len(data) <= maxFile, "invalid display resource size")

    start := 0

    if bytes.HasPrefix(data, []byte("MZ")) {
        start = int(le.Uint32(data[60:]))
    }

    check(start <= len(data) - 132, "truncated LX header")

    h := data[start:]
    u := func(at int) int { return int(le.Uint32(h[at:])) }

    check(
        u(lxSignature) == lxLittleEndian &&
            u(lxPageSize) == page &&
            u(lxPageShift) <= 16,
        "unsupported display resource format",
    )
    check(
        u(lxPageCount) <= maxLXPages &&
            u(lxObjectCount) <= maxLXObjects &&
            u(lxResourceCount) <= maxLXResources,
        "invalid LX tables",
    )

    entries := reader{h, u(lxResourceTable)}

    for range u(lxResourceCount) {
        kind, id, n, obj, off := entries.u16(), entries.u16(), entries.u32(), entries.u16(), entries.u32()

        if kind != 1000 || id < 300 || id > 303 {
            continue
        }

        check(
            fonts[id - 300] == nil && obj > 0 && obj <= u(lxObjectCount) && n > 0 && n <= 65536,
            "invalid screen font resource %d",
            id,
        )

        pos := u(lxObjectTable) + (obj - 1) * lxObjectBytes
        first, count := u(pos + 12), u(pos + 16)

        check(
            first >= 1 &&
                count <= u(lxPageCount) &&
                first - 1 + count <= u(lxPageCount) &&
                off + n <= min(u(pos), count * page),
            "invalid screen font object",
        )

        // The first and last pages may contain unrelated data. Return a
        // private copy of exactly the resource selected by the table.
        buf := make([]byte, (off % page + n + page - 1) & -page)

        for i := 0; i < len(buf); i += page {
            rec := reader{h, u(lxPageTable) + lxPageEntryBytes * (first - 1 + off / page + i / page)}
            offset := u(lxDataPages) + (rec.u32() << u(lxPageShift))
            length, encoding := rec.u16(), rec.u16()

            check(offset + length <= len(data), "short font page")
            expand(buf[i:i + page], data[offset:offset + length], encoding)
        }

        fonts[id - 300] = bytes.Clone(buf[off % page : off % page + n])
    }

    for i, f := range fonts {
        check(f != nil, "missing WarpSans resource %d", 300 + i)
    }

    return fonts, nil
}
