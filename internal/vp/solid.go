package vp

import (
    "encoding/binary"
    "fmt"
    "hash/crc32"
    "math/bits"
)

// solidStream decodes the solid RAR 1.5 streams in the pinned VP installer.
// It is private to that installation path. The caller checks the entire ZIP
// before this reader sees any data. No filenames are resolved on the host.
// The compression format follows section 6 of the RAR 1.3 specification:
// https://github.com/bitplane/rar-research/blob/master/doc/RAR13_FORMAT_SPECIFICATION.md
type solidStream struct {
    history                      []byte
    literal, high, flags         ranking
    near                         [256]int
    recent                       [4]int // Newest match distance first.
    distance, length             int
    literalMean, highMean        int
    nearMean, farMean, smallMean int
    literalWeight, matchWeight   int
    threshold                    int  // Distance at which a match gains another byte.
    narrow                       bool // Use the four-bit short match prefix.
    consecutive                  int  // Literal count used to enter flag-free mode.
}

// ranking orders bytes by frequency. The next promotion for a given score
// swaps the chosen byte with the first byte that has the same score.
type ranking struct {
    symbols [256]byte
    score   [256]int
    first   [256]int
}

// normalize assigns eight descending frequency bands without changing byte order.
func (r *ranking) normalize() {
    clear(r.first[:])

    for i := range r.score {
        r.score[i] = 7 - i / 32
        r.first[r.score[i]] = i / 32 * 32
    }
}

// promote returns the byte at index and updates its rank, rescaling at limit.
func (r *ranking) promote(index, limit int) int {
    if r.score[index] >= limit {
        r.normalize()
    }

    score := r.score[index]
    head := r.first[score]
    value := r.symbols[index]
    r.symbols[index], r.symbols[head] = r.symbols[head], value

    r.first[score]++
    r.score[head]++

    return int(value)
}

// memberBits holds the per-file bit cursor and mode flags. The dictionary
// and byte rankings persist across members of a solid stream.
type memberBits struct {
    data             []byte
    bit              int
    flags, remaining int
    repeats          int
    plain            bool
}

// peek reads the next 16 bits in network order with two padding bytes at EOF.
func (b *memberBits) peek() int {
    p := b.bit / 8

    if p >= len(b.data) - 2 {
        return 0
    }

    window := int(b.data[p]) << 16 | int(b.data[p + 1]) << 8 | int(b.data[p + 2])

    return window >> (8 - b.bit % 8) & 65535
}

// take consumes the next width bits and returns their unsigned value.
func (b *memberBits) take(width int) int {
    value := b.peek() >> (16 - width)
    b.bit += width

    return value
}

// codebook describes canonical prefix codes by the number of symbols of each
// width. The last group fills the remaining space up to the maximum width.
type codebook struct {
    width  int
    counts []int
}

// The two match length codes and the five placement codes use different
// distributions but share the same most-significant-bit-first encoding.
var (
    lengthA = codebook{2, []int{2, 1, 2, 2, 4, 5, 4, 4, 8, 0}}
    lengthB = codebook{3, []int{5, 2, 2, 4, 5, 4, 4, 8, 2}}
    rank0   = codebook{4, []int{8, 8, 8, 9, 0, 0, 0, 0}}
    rank1   = codebook{5, []int{4, 40, 16, 16, 4, 0, 47}}
    rank2   = codebook{5, []int{2, 5, 46, 64, 116}}
    rank3   = codebook{6, []int{2, 14, 202, 33}}
    rank4   = codebook{8, []int{255}}
)

// number returns one canonical symbol from the selected codebook.
func (b *memberBits) number(table codebook) int {
    value, width, base := b.peek() & 0xfff0, table.width, 0

    for _, count := range table.counts {
        span := count << (16 - width)

        if value < span {
            break
        }

        value -= span
        base += count

        width++
    }

    b.bit += width

    return base + (value >> (16 - width))
}

// placement chooses a prefix distribution using the recent average rank.
func (b *memberBits) placement(mean int) int {
    switch {
        case mean >= 0x7600:
            return b.number(rank4)

        case mean >= 0x5e00:
            return b.number(rank3)

        case mean >= 0x3600:
            return b.number(rank2)

        case mean >= 0xe00:
            return b.number(rank1)

        default:
            return b.number(rank0)
    }
}

// flag consumes one mode bit, refilling the flag register as needed.
func (s *solidStream) flag(b *memberBits) bool {
    if b.remaining == 0 {
        b.flags = s.flags.promote(b.number(rank2) & 255, 255)
        b.remaining = 8
    }

    b.remaining--

    return b.flags & (1 << b.remaining) != 0
}

// adjustWeight updates the relative likelihood of literal and match tokens.
func adjustWeight(weight, other *int) {
    *weight += 16

    if *weight >= 256 {
        *weight = 144
        *other /= 2
    }
}

// emit appends a literal or processes an escape within a literal run.
func (s *solidStream) emit(b *memberBits) {
    prefix := b.peek()
    at := b.placement(s.literalMean) & 255

    if b.plain {
        if at == 0 && prefix < 4096 {
            if b.take(1) == 1 {
                s.consecutive = 0
                b.plain = false

                return
            }

            n := 3 + b.take(1)
            distance := b.number(rank2) * 32 + b.take(5)

            s.copyMatch(distance, n)

            return
        }

        at = (at + 255) & 255
    } else {
        b.plain = s.consecutive >= 16 && b.remaining == 0

        s.consecutive++
    }

    s.literalMean += at
    s.literalMean -= s.literalMean >> 8

    adjustWeight(&s.literalWeight, &s.matchWeight)

    s.history = append(s.history, byte(s.literal.promote(at, 161)))
}

// copyMatch expands a possibly overlapping reference to an earlier byte.
func (s *solidStream) copyMatch(distance, n int) {
    if distance <= 0 || distance > len(s.history) {
        s.history = append(s.history, make([]byte, n)...)

        return
    }

    for range n {
        s.history = append(s.history, s.history[len(s.history) - distance])
    }
}

// remember adds a distance to the repeat list and copies the new match.
func (s *solidStream) remember(distance, n int) {
    copy(s.recent[1:], s.recent[:])

    s.recent[0] = distance
    s.distance, s.length = distance, n

    s.copyMatch(distance, n)
}

// shortCode recognizes the two short-length alphabets and their shared escapes.
func (s *solidStream) shortCode(b *memberBits) int {
    prefix := b.peek() >> 8
    sizes := [15]int{1, 3, 4, 4, 5, 6, 7, 8, 8, 4, 4, 5, 6, 6, 4}
    values := [15]int{0, 160, 208, 224, 240, 248, 252, 254, 255, 192, 128, 144, 152, 156, 176}
    toggle := 1

    if s.nearMean >= 37 {
        sizes = [15]int{2, 3, 3, 3, 4, 4, 5, 6, 6, 4, 4, 5, 6, 6, 4}
        values = [15]int{0, 64, 96, 160, 208, 224, 240, 248, 252, 192, 128, 144, 152, 156, 176}
        toggle = 3
    }

    if s.narrow {
        sizes[toggle]++
    }

    for code, width := range sizes {
        if (prefix ^ values[code]) >> (8 - width) == 0 {
            b.bit += width

            return code
        }
    }

    b.bit += 8

    return 9
}

// shortMatch decodes a nearby copy, a repeat or a length alphabet change.
func (s *solidStream) shortMatch(b *memberBits) {
    s.consecutive = 0

    if b.repeats == 2 {
        if b.take(1) == 1 {
            s.copyMatch(s.distance, s.length)

            return
        }

        b.repeats = 0
    }

    code := s.shortCode(b)

    if code == 9 {
        b.repeats++

        s.copyMatch(s.distance, s.length)

        return
    }

    b.repeats = 0

    switch {
        case code == 14:
            s.length = b.number(lengthB) + 5
            s.distance = 32768 + b.take(15)

            s.copyMatch(s.distance, s.length)

        case code >= 10:
            distance := s.recent[code - 10]
            n := 2 + b.number(lengthA)

            if n == 257 && code == 10 {
                s.narrow = !s.narrow

                return
            }

            if distance > 256 {
                n++
            }

            if distance >= s.threshold {
                n++
            }

            s.remember(distance, n)

        default:
            s.nearMean += code
            s.nearMean -= s.nearMean >> 4

            at := b.number(rank2) & 255
            distance := s.near[at]

            if at > 0 {
                s.near[at - 1], s.near[at] = distance, s.near[at - 1]
            }

            s.remember(distance + 1, code + 2)
    }
}

// longMatch decodes a length and a split distance with seven literal low bits.
func (s *solidStream) longMatch(b *memberBits) {
    s.consecutive = 0

    adjustWeight(&s.matchWeight, &s.literalWeight)

    oldMean, oldSmall := s.farMean, s.smallMean
    n := 0

    switch {
        case oldMean >= 122:
            n = b.number(lengthB)

        case oldMean >= 64:
            n = b.number(lengthA)

        case b.peek() < 256:
            n = b.take(16)

        default:
            n = bits.LeadingZeros16(uint16(b.peek()))
            b.bit += n + 1
    }

    s.farMean += n
    s.farMean -= s.farMean >> 5

    table := rank0

    if s.highMean >= 0x2900 {
        table = rank2
    } else if s.highMean >= 0x700 {
        table = rank1
    }

    at := b.number(table)
    s.highMean += at
    s.highMean -= s.highMean >> 8
    distance := s.high.promote(at & 255, 255) * 128 + b.take(7)

    if n == 0 && distance <= s.threshold {
        s.smallMean++

        s.smallMean -= s.smallMean >> 8
    } else if n != 1 && n != 4 && s.smallMean > 0 {
        s.smallMean--
    }

    n += 3

    if distance >= s.threshold {
        n++
    }

    if distance <= 256 {
        n += 8
    }

    s.threshold = 0x2001

    if oldSmall > 176 || s.literalMean >= 0x2a00 && oldMean < 64 {
        s.threshold = 0x7f00
    }

    s.remember(distance, n)
}

// member advances the shared dictionary through one file and checks its CRC.
func (s *solidStream) member(packed []byte, size int, checksum uint32) ([]byte, error) {
    b := memberBits{data: append(packed[:len(packed):len(packed)], 0, 0)}
    start := len(s.history)
    end := start + size

    for len(s.history) < end && b.bit < len(packed) * 8 {
        if b.plain {
            s.emit(&b)

            continue
        }

        first := s.flag(&b)

        switch {
            case !first && !s.flag(&b):
                s.shortMatch(&b)

            case first == (s.matchWeight > s.literalWeight):
                s.longMatch(&b)

            default:
                s.emit(&b)
        }
    }

    data := s.history[start:]

    if len(data) != size || crc32.ChecksumIEEE(data) != checksum {
        return nil, fmt.Errorf("RAR data mismatch after %d of %d bytes", len(data), size)
    }

    return data, nil
}

// readSolid selects known basenames from one verified VP component. Earlier
// files must be decoded too because later files refer back to their contents.
func readSolid(data []byte, wanted map[string]bool, files map[string][]byte) error {
    s := solidStream{
        literalMean:   0x3500,
        literalWeight: 128,
        matchWeight:   128,
        threshold:     0x2001,
    }

    for i := range s.near {
        s.literal.symbols[i] = byte(i)
        s.high.symbols[i] = byte(i)
        s.near[i] = i
        s.flags.symbols[i] = byte(-i)
    }

    s.high.normalize()

    if len(data) < 20 || string(data[:7]) != "Rar!\x1a\x07\x00" {
        return fmt.Errorf("invalid VP component")
    }

    order := binary.LittleEndian
    data = data[20:]

    for len(data) >= 32 {
        header := int(order.Uint16(data[5:]))
        size := int(order.Uint32(data[7:]))
        expanded := int(order.Uint32(data[11:]))
        nameEnd := 32 + int(order.Uint16(data[26:]))

        if data[2] != 116 || data[24] != 15 || data[25] != 53 ||
            header < nameEnd || header > len(data) || size < 0 || size > len(data) - header ||
            expanded < 0 || expanded > 4 << 20 - len(s.history) {
            return fmt.Errorf("invalid VP file header")
        }

        name := string(data[32:nameEnd])
        contents, err := s.member(data[header:header + size], expanded, order.Uint32(data[16:]))

        if err != nil {
            return fmt.Errorf("%s: %w", name, err)
        }

        if wanted[name] {
            files[name] = append([]byte(nil), contents...)

            delete(wanted, name)

            if len(wanted) == 0 {
                return nil
            }
        }

        data = data[header + size:]
    }

    return fmt.Errorf("missing VP files: %v", wanted)
}
