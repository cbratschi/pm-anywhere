package pm

import (
    "bytes"
    "fmt"
)

// expand decodes a single 4 KiB LX page. EXEPACK:2 backreferences can overlap.
func expand(dst, src []byte, kind int) {
    switch kind {
        case 0:
            check(len(src) <= page, "long LX page")
            copy(dst, src)

        case 1:
            // An iterated page is a sequence of (repeat count, byte count,
            // literal bytes) records. The remaining page bytes are zero-filled.
            r := reader{src, 0}
            written := 0

            for r.p < len(src) {
                copies := r.u16()

                if copies == 0 {
                    break
                }

                n := r.u16()

                check(n > 0 && copies <= (len(dst) - written) / n, "invalid LX iterated page")

                pattern := r.take(n)

                for range copies {
                    written += copy(dst[written:], pattern)
                }
            }

        case 3:
            return

        case 5:
            in := reader{src, 0}
            out := dst[:0]

            for in.p < len(src) && len(out) < page {
                tag := in.u8()

                if tag == 0 {
                    n := in.u8()

                    if n == 0 {
                        return
                    }

                    check(len(out) + n <= page, "run overflow")

                    out = append(out, bytes.Repeat(in.take(1), n)...)

                    continue
                }

                n, count, dist := tag >> 2, 0, 0

                switch tag & 3 {
                    case 1:
                        n, count, dist = n & 3, 3 + ((tag >> 4) & 7), tag >> 7 | in.u8() << 1

                    case 2:
                        n, count, dist = 0, 3 + (n & 3), tag >> 4 | in.u8() << 4

                    case 3:
                        b := in.u8()
                        n, count, dist = n & 15, tag >> 6 | (b & 15) << 2, b >> 4 | in.u8() << 4
                }

                check(len(out) + n + count <= page, "LX page overflow")

                out = append(out, in.take(n)...)

                if count > 0 {
                    check(dist > 0 && dist <= len(out), "invalid LX backreference")
                }

                for range count {
                    out = append(out, out[len(out) - dist])
                }
            }

        default:
            panic(fmt.Errorf("unsupported LX page kind %d", kind))
    }
}
