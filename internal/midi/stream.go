// Package midi translates Standard MIDI Files to timed MMPM/2 byte streams
// and renders the virtual sequencer without host MIDI devices or sound banks.
package midi

import (
    "bytes"
    "cmp"
    "encoding/binary"
    "slices"
    "time"
)

// Standard MIDI File chunks store lengths and division in network order.
const (
    headerTag       = "MThd"
    trackTag        = "MTrk"
    chunkPrefix     = len(headerTag) + 4 // Tag followed by a big-endian ULONG.
    headerBody      = 6                  // Format, track count and ticks per quarter note.
    headerSize      = chunkPrefix + headerBody
    singleTrack     = 1 // Format zero carries exactly one SMF track.
    formatSingle    = 0
    formatParallel  = 1
    smpteDivision   = 0x8000    // SMPTE time codes use a different clock.
    maxTracks       = 256       // Bound per-file track processing.
    maxEvents       = 128 << 10 // Limit retained score data in the virtual sequencer.
    maxDuration     = time.Hour // Reject unbounded silent spans in a single sequence.
    defaultTempo    = 500_000   // Standard 120 BPM, in microseconds per quarter note.
    defaultClocks   = 96        // OS/2 audio driver's nominal CPQN.
    microsPerSecond = int64(time.Second / time.Microsecond)
    clocksPerSecond = defaultClocks * microsPerSecond / defaultTempo
)

// MIDI statuses and control fields are independent of host integer widths.
const (
    octetBits       = 8 // Full bytes in the three-byte Set Tempo payload.
    metaPrefixBytes = 2 // Meta-event marker followed by its type.
    noStatus        = 0 // No MIDI running status, or a timing-only event.
    dataBits        = 7
    dataMask        = 1 << dataBits - 1
    statusBit       = 0x80
    statusMask      = 0xf0
    channelMask     = 0x0f
    noteOff         = 0x80
    noteOn          = 0x90
    control         = 0xb0
    program         = 0xc0
    pressure        = 0xd0
    bend            = 0xe0
    exclusive       = 0xf0
    endExclusive    = 0xf7
    timingClock     = 0xf8
    metaEvent       = 0xff
    endTrack        = 0x2f
    setTempo        = 0x51
    tempoBytes      = 3 // A 24-bit count of microseconds per quarter note.
    maxDeltaBytes   = 4 // Standard MIDI variable-length quantity.
)

// IBM's MMPM/2 timing-compression messages use the three-byte manufacturer
// ID 00 00 3A. Short counts below seven are reserved control operations.
const (
    ibmID         = "\x00\x00\x3a"
    longDelay     = 1
    minShortDelay = 7
    maxDelay      = 1 << (2 * dataBits) - 1
)

// sequenceEvent carries a channel message, a tempo change or an end marker.
// Its timestamp is measured in source ticks until translation, then in PCM
// frames when decoded from a playlist.
type sequenceEvent struct {
    at                 int64
    tempo              int
    status, key, value byte
}

// cursor consumes bounded slices without trusting lengths in guest files.
type cursor []byte

// take returns the next n bytes or nil without advancing on failure.
func (c *cursor) take(n int) []byte {
    if n < 0 || len(*c) < n {
        return nil
    }

    data := (*c)[:n]
    *c = (*c)[n:]

    return data
}

// variable reads a MIDI delta or payload size. A continuation bit on the
// last allowed byte is an error, even if more input is present.
func (c *cursor) variable() (int, bool) {
    value := 0

    for range maxDeltaBytes {
        part := c.take(1)

        if part == nil {
            break
        }

        value = value << dataBits | int(part[0] & dataMask)

        if part[0] & statusBit == 0 {
            return value, true
        }
    }

    return 0, false
}

// channel reads one channel-voice message including optional running status.
func (c *cursor) channel(running *byte, event *sequenceEvent) bool {
    const (
        oneDatum = 1 // Program change or channel aftertouch.
        twoData  = 2 // Other channel voice messages.
    )

    if len(*c) == 0 {
        return false
    }

    if (*c)[0] & statusBit != 0 {
        *running = c.take(1)[0]
    }

    if *running < statusBit || *running >= exclusive {
        return false
    }

    event.status = *running
    size := twoData

    if kind := event.status & statusMask; kind == program || kind == pressure {
        size = oneDatum
    }

    data := c.take(size)

    if data == nil || data[0] > dataMask || size == twoData && data[1] > dataMask {
        return false
    }

    event.key = data[0]

    if size == twoData {
        event.value = data[1]
    }

    return true
}

// parseTrack accumulates absolute times within one MTrk. Skip metadata and
// manufacturer data unrelated to playback. Never send SysEx to a host device.
func parseTrack(track cursor, events *[]sequenceEvent) bool {
    var running byte
    var ticks int64

    for len(track) != 0 {
        delta, ok := track.variable()

        if !ok || len(track) == 0 || len(*events) >= maxEvents {
            return false
        }

        ticks += int64(delta)
        event := sequenceEvent{at: ticks}

        switch track[0] {
            case metaEvent:
                prefix := track.take(metaPrefixBytes)
                length, ok := track.variable()

                if prefix == nil || !ok {
                    return false
                }

                payload := track.take(length)

                if payload == nil {
                    return false
                }

                switch prefix[1] {
                    case endTrack:
                        *events = append(*events, event)

                        return length == 0

                    case setTempo:
                        if len(payload) != tempoBytes {
                            return false
                        }

                        for _, octet := range payload {
                            event.tempo = event.tempo << octetBits | int(octet)
                        }

                        if event.tempo == 0 {
                            return false
                        }

                    default:
                        continue
                }

            case exclusive, endExclusive:
                track.take(1)

                length, ok := track.variable()

                if !ok || track.take(length) == nil {
                    return false
                }

                running = noStatus

                continue

            default:
                if !track.channel(&running, &event) {
                    return false
                }
        }

        *events = append(*events, event)
    }

    return false
}

// appendDelay encodes elapsed clock ticks using IBM timing compression.
// Uncompressed F8 clocks cover delays shorter than the shortest SysEx.
func appendDelay(out []byte, clocks int64) []byte {
    for clocks >= minShortDelay {
        span := min(clocks, maxDelay)
        out = append(out, exclusive)
        out = append(out, ibmID...)

        if span <= dataMask {
            out = append(out, byte(span))
        } else {
            out = append(out, longDelay, byte(span & dataMask), byte(span >> dataBits))
        }

        out = append(out, endExclusive)
        clocks -= span
    }

    for range clocks {
        out = append(out, timingClock)
    }

    return out
}

// Translate merges synchronous SMF tracks in stable time order. Applying
// tempo changes before rounding the absolute clock avoids accumulated drift.
// It returns false for malformed files, unsupported time bases or oversized
// sequences. Output contains only timed channel messages, with no SMF header.
func Translate(raw []byte) ([]byte, bool) {
    const word = 2 // Bytes in each big-endian SMF header field.

    if len(raw) < headerSize || string(raw[:len(headerTag)]) != headerTag ||
        binary.BigEndian.Uint32(raw[len(headerTag):]) != headerBody {
        return nil, false
    }

    header := raw[chunkPrefix:]
    format := binary.BigEndian.Uint16(header)
    tracks := binary.BigEndian.Uint16(header[word:])
    division := int64(binary.BigEndian.Uint16(header[2 * word:]))

    if format > formatParallel || tracks == 0 || tracks > maxTracks ||
        format == formatSingle && tracks != singleTrack || division == 0 || division & smpteDivision != 0 {
        return nil, false
    }

    chunks := cursor(raw[headerSize:])

    var events []sequenceEvent

    for range tracks {
        prefix := chunks.take(chunkPrefix)

        if prefix == nil || string(prefix[:len(trackTag)]) != trackTag {
            return nil, false
        }

        length := binary.BigEndian.Uint32(prefix[len(trackTag):])

        if !parseTrack(chunks.take(int(length)), &events) {
            return nil, false
        }
    }

    slices.SortStableFunc(events, func(a, b sequenceEvent) int {
        return cmp.Compare(a.at, b.at)
    })

    var out []byte
    var last, elapsed, clocks int64

    tempo := int64(defaultTempo)
    scale := division * microsPerSecond

    for _, event := range events {
        elapsed += (event.at - last) * tempo
        last = event.at

        if elapsed > int64(maxDuration / time.Microsecond) * division {
            return nil, false
        }

        next := (elapsed * clocksPerSecond + scale / 2) / scale
        out = appendDelay(out, next - clocks)
        clocks = next

        if event.tempo != 0 {
            tempo = int64(event.tempo)
        } else if event.status != noStatus {
            out = append(out, event.status, event.key)

            if kind := event.status & statusMask; kind != program && kind != pressure {
                out = append(out, event.value)
            }
        }
    }

    return out, true
}

// delay decodes the body of one complete MMPM/2 timing message. Unsupported
// manufacturer commands are ignored, as on a device without those patches.
func delay(body []byte) int64 {
    const (
        shortLength = len(ibmID) + 1  // Manufacturer and short count.
        longLength  = shortLength + 2 // Two seven-bit digits after the command.
    )

    if !bytes.HasPrefix(body, []byte(ibmID)) || len(body) < shortLength {
        return 0
    }

    opcode := body[len(ibmID)]

    if len(body) == shortLength && opcode >= minShortDelay && opcode <= dataMask {
        return int64(opcode)
    }

    if len(body) == longLength && opcode == longDelay &&
        body[shortLength] <= dataMask && body[shortLength + 1] <= dataMask {
        return int64(body[shortLength]) | int64(body[shortLength + 1]) << dataBits
    }

    return 0
}
